// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// EDCEventSource is the read-only boundary used by the Evidence Debt Compiler.
// Production implementations should delegate to LedgerRepository.LoadVerified.
type EDCEventSource interface {
	LoadVerified(context.Context) ([]LedgerEvent, error)
}

type EDCObligationStatus string

const (
	EDCStatusSatisfied      EDCObligationStatus = "SATISFIED"
	EDCStatusFailed         EDCObligationStatus = "FAILED"
	EDCStatusMissing        EDCObligationStatus = "MISSING"
	EDCStatusStale          EDCObligationStatus = "STALE"
	EDCStatusUnattributable EDCObligationStatus = "UNATTRIBUTABLE"
	EDCStatusConflicting    EDCObligationStatus = "CONFLICTING"
	EDCStatusUnknown        EDCObligationStatus = "UNKNOWN"
)

type EDCReadiness string

const (
	EDCReady         EDCReadiness = "READY"
	EDCNotReady      EDCReadiness = "NOT_READY"
	EDCIndeterminate EDCReadiness = "INDETERMINATE"
	EDCReadyWithWarn EDCReadiness = "READY_WITH_WARNINGS"
)

// EDCObligation describes one required event-level evidence obligation.
// Outcome metadata is optional. When configured, an explicit success value is
// required; missing or unrecognized values never satisfy the obligation.
type EDCObligation struct {
	ID                      string
	EventType               string
	Required                bool
	MaxAge                  time.Duration
	OutcomeMetadataKey      string
	SuccessMetadataValue    string
	FailureMetadataValue    string
	IndeterminateEventType  string
	RequireExecutionBinding bool
	RequirePolicyBinding    bool
}

// EDCObligationSet is a versioned, execution-scoped set of evidence duties.
type EDCObligationSet struct {
	ID            string
	Version       string
	DecisionID    string
	ExecutionID   string
	ArtifactHash  string
	PolicyID      string
	PolicyVersion string
	Obligations   []EDCObligation
}

// EDCObligationResult records a deterministic evaluation of one obligation.
type EDCObligationResult struct {
	ObligationID   string
	Status         EDCObligationStatus
	SourceEventIDs []string
	Reason         string
}

// EDCCompilation is a read-only assessment; it is not an authorization decision.
type EDCCompilation struct {
	ObligationSetID        string
	ObligationSetVersion   string
	DecisionID             string
	ExecutionID            string
	ArtifactHash           string
	Readiness              EDCReadiness
	Results                []EDCObligationResult
	SnapshotIntegrityValid bool
	SourceError            string
	CompiledAt             time.Time
}

// CompileEvidence evaluates an obligation set against an authoritative,
// verified ledger snapshot. It performs no writes and makes no authorization
// or runtime decisions. The caller supplies now to keep freshness checks
// deterministic and testable.
func CompileEvidence(ctx context.Context, source EDCEventSource, set EDCObligationSet, now time.Time) (EDCCompilation, error) {
	result := EDCCompilation{
		ObligationSetID:      set.ID,
		ObligationSetVersion: set.Version,
		DecisionID:           set.DecisionID,
		ExecutionID:          set.ExecutionID,
		ArtifactHash:         set.ArtifactHash,
		Readiness:            EDCIndeterminate,
		CompiledAt:           now.UTC(),
	}
	if source == nil {
		return result, fmt.Errorf("EDC evidence source is required")
	}
	if set.ID == "" || set.Version == "" || set.DecisionID == "" || set.ExecutionID == "" || len(set.Obligations) == 0 {
		return result, fmt.Errorf("obligation set id, version, decision id, execution id, and obligations are required")
	}
	seen := make(map[string]struct{}, len(set.Obligations))
	for _, obligation := range set.Obligations {
		if obligation.ID == "" || obligation.EventType == "" {
			return result, fmt.Errorf("every obligation requires an id and event type")
		}
		if _, exists := seen[obligation.ID]; exists {
			return result, fmt.Errorf("duplicate obligation id %q", obligation.ID)
		}
		seen[obligation.ID] = struct{}{}
	}

	events, err := source.LoadVerified(ctx)
	if err != nil {
		result.SourceError = err.Error()
		for _, obligation := range set.Obligations {
			result.Results = append(result.Results, EDCObligationResult{
				ObligationID: obligation.ID,
				Status:       EDCStatusUnknown,
				Reason:       "authoritative evidence source unavailable",
			})
		}
		return result, nil
	}
	if err := verifyEDCLedgerSnapshot(events); err != nil {
		result.SourceError = err.Error()
		for _, obligation := range set.Obligations {
			result.Results = append(result.Results, EDCObligationResult{
				ObligationID: obligation.ID,
				Status:       EDCStatusUnknown,
				Reason:       "source ledger integrity could not be established",
			})
		}
		return result, nil
	}
	result.SnapshotIntegrityValid = true

	for _, obligation := range set.Obligations {
		result.Results = append(result.Results, evaluateEDCObligation(events, set, obligation, now.UTC()))
	}
	sort.Slice(result.Results, func(i, j int) bool {
		return result.Results[i].ObligationID < result.Results[j].ObligationID
	})
	result.Readiness = deriveEDCReadiness(set.Obligations, result.Results)
	return result, nil
}

func verifyEDCLedgerSnapshot(events []LedgerEvent) error {
	var previous string
	for i, event := range events {
		if event.ID == "" || event.Timestamp.IsZero() || event.EventHash == "" {
			return fmt.Errorf("invalid source ledger event at index %d", i)
		}
		if event.PreviousHash != previous {
			return fmt.Errorf("source ledger predecessor mismatch at event %s", event.ID)
		}
		if event.EventHash != hashLedgerEvent(event) {
			return fmt.Errorf("source ledger event hash mismatch at event %s", event.ID)
		}
		previous = event.EventHash
	}
	return nil
}

func evaluateEDCObligation(events []LedgerEvent, set EDCObligationSet, obligation EDCObligation, now time.Time) EDCObligationResult {
	matchingType := make([]LedgerEvent, 0)
	for _, event := range events {
		if event.EventType == obligation.EventType && event.DecisionID == set.DecisionID {
			matchingType = append(matchingType, event)
		}
	}
	if len(matchingType) == 0 {
		if obligation.IndeterminateEventType != "" {
			for _, event := range events {
				if event.EventType == obligation.IndeterminateEventType &&
					(event.ExecutionID == set.ExecutionID || event.DecisionID == set.DecisionID) {
					return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusUnknown,
						SourceEventIDs: []string{event.ID}, Reason: "execution has an intermediate or ambiguous outcome"}
				}
			}
		}
		return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusMissing,
			Reason: "authoritative source was checked and the required event is absent"}
	}

	exact := make([]LedgerEvent, 0)
	for _, event := range matchingType {
		if event.ExecutionID != set.ExecutionID && (obligation.RequireExecutionBinding || event.ExecutionID != "") {
			continue
		}
		if set.ArtifactHash != "" && event.ArtifactHash != set.ArtifactHash {
			return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusConflicting,
				SourceEventIDs: []string{event.ID}, Reason: "event artifact hash differs from obligation-set artifact"}
		}
		if obligation.RequirePolicyBinding {
			policyID := event.Metadata["policy_id"]
			if set.PolicyID == "" || policyID == "" {
				return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusUnknown,
					SourceEventIDs: []string{event.ID}, Reason: "required policy identity is absent"}
			}
			if policyID != set.PolicyID {
				return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusConflicting,
					SourceEventIDs: []string{event.ID}, Reason: "event policy id differs from obligation-set policy"}
			}
			if set.PolicyVersion != "" {
				policyVersion := event.Metadata["policy_version"]
				if policyVersion == "" {
					return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusUnknown,
						SourceEventIDs: []string{event.ID}, Reason: "required policy version is absent"}
				}
				if policyVersion != set.PolicyVersion {
					return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusConflicting,
						SourceEventIDs: []string{event.ID}, Reason: "event policy version differs from obligation-set policy"}
				}
			}
		}
		if set.PolicyID != "" && event.Metadata["policy_id"] != "" && event.Metadata["policy_id"] != set.PolicyID {
			return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusConflicting,
				SourceEventIDs: []string{event.ID}, Reason: "event policy id differs from obligation-set policy"}
		}
		if set.PolicyVersion != "" && event.Metadata["policy_version"] != "" && event.Metadata["policy_version"] != set.PolicyVersion {
			return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusConflicting,
				SourceEventIDs: []string{event.ID}, Reason: "event policy version differs from obligation-set policy"}
		}
		exact = append(exact, event)
	}
	if len(exact) == 0 {
		ids := make([]string, 0, len(matchingType))
		for _, event := range matchingType {
			ids = append(ids, event.ID)
		}
		return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusUnattributable,
			SourceEventIDs: ids, Reason: "required event exists for the decision but is not bound to the target execution"}
	}

	ids := make([]string, 0, len(exact))
	for _, event := range exact {
		ids = append(ids, event.ID)
	}
	for _, event := range exact {
		if obligation.MaxAge > 0 && (event.Timestamp.After(now) || now.Sub(event.Timestamp) > obligation.MaxAge) {
			return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusStale,
				SourceEventIDs: ids, Reason: "evidence is outside the configured freshness window"}
		}
		if obligation.OutcomeMetadataKey != "" {
			outcome := event.Metadata[obligation.OutcomeMetadataKey]
			if obligation.FailureMetadataValue != "" && outcome == obligation.FailureMetadataValue {
				return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusFailed,
					SourceEventIDs: ids, Reason: "event carries the configured failed-check outcome"}
			}
			if obligation.SuccessMetadataValue == "" || outcome != obligation.SuccessMetadataValue {
				return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusUnknown,
					SourceEventIDs: ids, Reason: "check outcome is absent or not recognized"}
			}
		}
	}
	return EDCObligationResult{ObligationID: obligation.ID, Status: EDCStatusSatisfied,
		SourceEventIDs: ids, Reason: "required event is present, execution-bound, consistent, and fresh"}
}

func deriveEDCReadiness(obligations []EDCObligation, results []EDCObligationResult) EDCReadiness {
	required := make(map[string]bool, len(obligations))
	for _, obligation := range obligations {
		required[obligation.ID] = obligation.Required
	}
	hasFailure, hasUnknown, hasWarning := false, false, false
	for _, result := range results {
		if !required[result.ObligationID] {
			if result.Status != EDCStatusSatisfied {
				hasWarning = true
			}
			continue
		}
		switch result.Status {
		case EDCStatusSatisfied:
		case EDCStatusUnknown:
			hasUnknown = true
		default:
			hasFailure = true
		}
	}
	if hasUnknown {
		return EDCIndeterminate
	}
	if hasFailure {
		return EDCNotReady
	}
	if hasWarning {
		return EDCReadyWithWarn
	}
	return EDCReady
}
