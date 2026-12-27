// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
package semantic

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

type domainVote struct {
	state      ObservationState
	observedAt time.Time
	conflict   bool
}

// Reduce validates operation binding and freshness, then derives a conservative
// semantic state. It never treats dispatch or attempt evidence as proof of effect.
func Reduce(op OperationEnvelope, observations []Observation, policy Policy, now time.Time) Result {
	result := Result{State: StateIndeterminate, PolicyVersion: policy.Version}
	if err := validateInputs(op, policy); err != nil {
		result.Reason = err.Error()
		return result
	}
	if now.IsZero() {
		result.Reason = "verification clock is required"
		return result
	}
	if !op.ExpiresAt.After(now) {
		result.Reason = "operation envelope expired"
		return result
	}

	domains := map[string]domainVote{}
	var invalidBinding, stale bool
	for _, obs := range observations {
		if !obs.Authoritative {
			continue
		}
		if !validBinding(op, obs) {
			invalidBinding = true
			continue
		}
		if obs.TrustDomain == "" || obs.Provider == "" || obs.NativeTransaction == "" || !validDigest(obs.EvidenceDigest) {
			invalidBinding = true
			continue
		}
		if obs.ObservedAt.IsZero() || obs.ValidUntil.IsZero() ||
			obs.ObservedAt.After(now.Add(policy.MaxClockSkew)) ||
			!obs.ValidUntil.After(now) || obs.ValidUntil.Before(obs.ObservedAt) {
			stale = true
			continue
		}
		if obs.ObservedAt.Before(op.CreatedAt.Add(-policy.MaxClockSkew)) {
			stale = true
			continue
		}
		if !knownObservationState(obs.State) {
			invalidBinding = true
			continue
		}

		previous, exists := domains[obs.TrustDomain]
		if !exists {
			domains[obs.TrustDomain] = domainVote{state: obs.State, observedAt: obs.ObservedAt}
			continue
		}
		if isTerminal(previous.state) && isTerminal(obs.State) && previous.state != obs.State {
			previous.conflict = true
			domains[obs.TrustDomain] = previous
			continue
		}
		if obs.ObservedAt.Equal(previous.observedAt) && previous.state != obs.State {
			previous.conflict = true
			domains[obs.TrustDomain] = previous
			continue
		}
		// Non-terminal lifecycle progression is resolved by observation time.
		// A trust domain still contributes only one vote to the final result.
		if obs.ObservedAt.After(previous.observedAt) {
			domains[obs.TrustDomain] = domainVote{state: obs.State, observedAt: obs.ObservedAt}
		}
	}

	if invalidBinding {
		result.State = StateConflicting
		result.Reason = "authoritative evidence is not bound to the operation envelope"
		return result
	}
	if stale {
		result.Reason = "authoritative evidence is stale, future-dated, or outside the operation window"
		return result
	}

	var effectDomains, noEffectDomains, dispatchedDomains, attemptedDomains []string
	for domain, vote := range domains {
		if vote.conflict {
			result.State = StateConflicting
			result.Reason = "one trust domain supplied contradictory terminal observations"
			return result
		}
		switch vote.state {
		case ObservationEffect:
			effectDomains = append(effectDomains, domain)
		case ObservationNoEffect:
			noEffectDomains = append(noEffectDomains, domain)
		case ObservationDispatched:
			dispatchedDomains = append(dispatchedDomains, domain)
		case ObservationAttempted:
			attemptedDomains = append(attemptedDomains, domain)
		}
	}
	if len(effectDomains) > 0 && len(noEffectDomains) > 0 {
		result.State = StateConflicting
		result.Reason = "authoritative sources disagree about the external effect"
		return result
	}
	if len(effectDomains) >= policy.RequiredEffectDomains {
		result.State = StateEffectConfirmed
		result.TrustDomains = sorted(effectDomains)
		result.Reason = "effect-specific authoritative evidence threshold satisfied"
		return result
	}
	if len(noEffectDomains) >= policy.RequiredNoEffectDomains {
		result.State = StateNoEffectConfirmed
		result.TrustDomains = sorted(noEffectDomains)
		result.Reason = "authoritative no-effect evidence threshold satisfied"
		return result
	}
	if len(attemptedDomains) > 0 {
		result.State = StateAttempted
		result.TrustDomains = sorted(attemptedDomains)
		result.Reason = "attempt observed; external effect not established"
		return result
	}
	if len(dispatchedDomains) > 0 {
		result.State = StateDispatched
		result.TrustDomains = sorted(dispatchedDomains)
		result.Reason = "dispatch observed; execution effect not established"
		return result
	}
	result.Reason = "insufficient independent authoritative evidence"
	return result
}

func isTerminal(state ObservationState) bool {
	return state == ObservationEffect || state == ObservationNoEffect
}

func validateInputs(op OperationEnvelope, policy Policy) error {
	if op.SchemaVersion == "" || op.OperationID == "" || op.PrincipalID == "" ||
		op.Action == "" || op.TargetProvider == "" || op.TargetResource == "" ||
		op.RequestedEffect == "" || op.ExecutionID == "" || !validDigest(op.ParameterDigest) {
		return fmt.Errorf("operation envelope is incomplete")
	}
	if op.CreatedAt.IsZero() || op.ExpiresAt.IsZero() || !op.ExpiresAt.After(op.CreatedAt) {
		return fmt.Errorf("operation envelope time window is invalid")
	}
	if strings.TrimSpace(policy.Version) == "" || policy.RequiredEffectDomains < 1 ||
		policy.RequiredNoEffectDomains < 1 || policy.MaxClockSkew < 0 {
		return fmt.Errorf("verification policy is invalid")
	}
	return nil
}

func validBinding(op OperationEnvelope, obs Observation) bool {
	return obs.OperationID == op.OperationID &&
		obs.ExecutionID == op.ExecutionID &&
		obs.TargetProvider == op.TargetProvider &&
		obs.TargetResource == op.TargetResource &&
		obs.Action == op.Action &&
		obs.ParameterDigest == op.ParameterDigest
}

func knownObservationState(s ObservationState) bool {
	return s == ObservationDispatched || s == ObservationAttempted ||
		s == ObservationEffect || s == ObservationNoEffect
}

func validDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size
}

func sorted(values []string) []string {
	sort.Strings(values)
	return values
}
