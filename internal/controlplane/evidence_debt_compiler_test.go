// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"errors"
	"testing"
	"time"
)

type edcTestSource struct {
	events []LedgerEvent
	err    error
}

func (s edcTestSource) LoadVerified(context.Context) ([]LedgerEvent, error) {
	return append([]LedgerEvent(nil), s.events...), s.err
}

func edcTestLedger(now time.Time, eventSpecs ...LedgerEvent) []LedgerEvent {
	ledger := NewLedger()
	for _, event := range eventSpecs {
		event.Timestamp = now
		ledger.Append(event)
	}
	return ledger.Events()
}

func edcBaseSet() EDCObligationSet {
	return EDCObligationSet{
		ID: "obligations-v1", Version: "1", DecisionID: "DEC-EDC",
		ExecutionID: "EXEC-EDC", ArtifactHash: "sha256:artifact",
		PolicyID: "POLICY-1", PolicyVersion: "1",
	}
}

func edcEvent(eventType string) LedgerEvent {
	return LedgerEvent{
		RequestID: "REQ-EDC", DecisionID: "DEC-EDC", ExecutionID: "EXEC-EDC",
		AgentID: "agent-1", Capability: "repository.write",
		ArtifactHash: "sha256:artifact", EventType: eventType, Decision: DecisionAllow,
		Metadata: map[string]string{},
	}
}

func TestCompileEvidenceCompleteBaseline(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	decision := edcEvent("AUTHORIZATION_DECISION")
	decision.ExecutionID = ""
	decision.Metadata = map[string]string{"policy_id": "POLICY-1", "policy_version": "1"}
	events := edcTestLedger(now, decision, edcEvent("EXECUTION_ALLOWED"), edcEvent("SIDE_EFFECT_OBSERVED"))
	set := edcBaseSet()
	set.Obligations = []EDCObligation{
		{ID: "decision", EventType: "AUTHORIZATION_DECISION", Required: true},
		{ID: "execution", EventType: "EXECUTION_ALLOWED", Required: true, RequireExecutionBinding: true},
		{ID: "observation", EventType: "SIDE_EFFECT_OBSERVED", Required: true, RequireExecutionBinding: true},
	}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if !got.SnapshotIntegrityValid || got.Readiness != EDCReady {
		t.Fatalf("expected verified READY, got %+v", got)
	}
	for _, result := range got.Results {
		if result.Status != EDCStatusSatisfied {
			t.Fatalf("obligation %s: expected SATISFIED, got %+v", result.ObligationID, result)
		}
	}
}

func TestCompileEvidenceMissingRequiredCheck(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	events := edcTestLedger(now, edcEvent("EXECUTION_ALLOWED"))
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "observation", EventType: "SIDE_EFFECT_OBSERVED", Required: true, RequireExecutionBinding: true}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusMissing || got.Readiness != EDCNotReady {
		t.Fatalf("expected MISSING/NOT_READY, got %+v", got)
	}
}

func TestCompileEvidenceFailedCheck(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	event := edcEvent("EDC_CHECK")
	event.Metadata["result"] = "FAILED"
	events := edcTestLedger(now, event)
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "test-check", EventType: "EDC_CHECK", Required: true, RequireExecutionBinding: true, OutcomeMetadataKey: "result", SuccessMetadataValue: "PASSED", FailureMetadataValue: "FAILED"}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusFailed || got.Readiness != EDCNotReady {
		t.Fatalf("expected FAILED/NOT_READY, got %+v", got)
	}
}

func TestCompileEvidenceRequiresPolicyBinding(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	event := edcEvent("AUTHORIZATION_DECISION")
	event.ExecutionID = ""
	event.Metadata = map[string]string{}
	events := edcTestLedger(now, event)
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "decision", EventType: "AUTHORIZATION_DECISION", Required: true, RequirePolicyBinding: true}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusUnknown || got.Readiness != EDCIndeterminate {
		t.Fatalf("missing policy metadata must be UNKNOWN/INDETERMINATE, got %+v", got)
	}
}

func TestCompileEvidenceRejectsConflictingPolicyBinding(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	event := edcEvent("AUTHORIZATION_DECISION")
	event.ExecutionID = ""
	event.Metadata = map[string]string{"policy_id": "POLICY-OTHER", "policy_version": "1"}
	events := edcTestLedger(now, event)
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "decision", EventType: "AUTHORIZATION_DECISION", Required: true, RequirePolicyBinding: true}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusConflicting || got.Readiness != EDCNotReady {
		t.Fatalf("conflicting policy metadata must be CONFLICTING/NOT_READY, got %+v", got)
	}
}

func TestCompileEvidenceAmbiguousOutcome(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	events := edcTestLedger(now, edcEvent("EXECUTION_STARTED"))
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "terminal", EventType: "EXECUTION_COMPLETED", Required: true, IndeterminateEventType: "EXECUTION_STARTED"}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusUnknown || got.Readiness != EDCIndeterminate {
		t.Fatalf("expected UNKNOWN/INDETERMINATE, got %+v", got)
	}
}

func TestCompileEvidenceStaleEvidence(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	old := now.Add(-2 * time.Hour)
	ledger := NewLedger()
	event := edcEvent("SIDE_EFFECT_OBSERVED")
	event.Timestamp = old
	ledger.Append(event)
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "observation", EventType: "SIDE_EFFECT_OBSERVED", Required: true, RequireExecutionBinding: true, MaxAge: time.Hour}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: ledger.Events()}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusStale || got.Readiness != EDCNotReady {
		t.Fatalf("expected STALE/NOT_READY, got %+v", got)
	}
}

func TestCompileEvidenceRejectsUnattributableEffect(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	event := edcEvent("SIDE_EFFECT_OBSERVED")
	event.ExecutionID = "EXEC-OTHER"
	events := edcTestLedger(now, event)
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "observation", EventType: "SIDE_EFFECT_OBSERVED", Required: true, RequireExecutionBinding: true}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusUnattributable || got.Readiness != EDCNotReady {
		t.Fatalf("expected UNATTRIBUTABLE/NOT_READY, got %+v", got)
	}
}

func TestCompileEvidenceSourceFailureIsUnknown(t *testing.T) {
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "observation", EventType: "SIDE_EFFECT_OBSERVED", Required: true}}
	got, err := CompileEvidence(context.Background(), edcTestSource{err: errors.New("ledger offline")}, set, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusUnknown || got.Readiness != EDCIndeterminate || got.SnapshotIntegrityValid {
		t.Fatalf("source failure must be UNKNOWN/INDETERMINATE, got %+v", got)
	}
}

func TestCompileEvidenceRejectsTamperedLedgerSnapshot(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	events := edcTestLedger(now, edcEvent("SIDE_EFFECT_OBSERVED"))
	events[0].ArtifactHash = "sha256:tampered"
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "observation", EventType: "SIDE_EFFECT_OBSERVED", Required: true}}
	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusUnknown || got.Readiness != EDCIndeterminate {
		t.Fatalf("tampered source must be UNKNOWN/INDETERMINATE, got %+v", got)
	}
}


func TestCompileEvidenceIgnoresCrossExecutionEventWhenExactEvidenceExists(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	exact := edcEvent("SIDE_EFFECT_OBSERVED")
	other := edcEvent("SIDE_EFFECT_OBSERVED")
	other.ExecutionID = "EXEC-OTHER"
	events := edcTestLedger(now, other, exact)
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{ID: "observation", EventType: "SIDE_EFFECT_OBSERVED", Required: true, RequireExecutionBinding: true}}

	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusSatisfied || len(got.Results[0].SourceEventIDs) != 1 {
		t.Fatalf("cross-execution event must not contaminate exact evidence, got %+v", got.Results[0])
	}
}

func TestCompileEvidenceRejectsMixedDuplicateOutcomes(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	passed := edcEvent("EDC_CHECK")
	passed.Metadata["result"] = "PASSED"
	failed := edcEvent("EDC_CHECK")
	failed.Metadata["result"] = "FAILED"
	events := edcTestLedger(now, passed, failed)
	set := edcBaseSet()
	set.Obligations = []EDCObligation{{
		ID: "test-check", EventType: "EDC_CHECK", Required: true,
		RequireExecutionBinding: true, OutcomeMetadataKey: "result",
		SuccessMetadataValue: "PASSED", FailureMetadataValue: "FAILED",
	}}

	got, err := CompileEvidence(context.Background(), edcTestSource{events: events}, set, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Results[0].Status != EDCStatusFailed || got.Readiness != EDCNotReady {
		t.Fatalf("mixed duplicate outcomes must fail closed as FAILED/NOT_READY, got %+v", got)
	}
}
