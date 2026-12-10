// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
package semantic

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

func fixture() (OperationEnvelope, Policy, time.Time) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	digest := sha256.Sum256([]byte("deployment-parameters"))
	hexDigest := hex.EncodeToString(digest[:])
	op := OperationEnvelope{
		SchemaVersion: "1.0", OperationID: "op-001", PrincipalID: "agent-001",
		Action: "deployment.activate", TargetProvider: "railway",
		TargetResource: "service/naeos-research", RequestedEffect: "version-active",
		ParameterDigest: hexDigest, ExecutionID: "exec-001",
		CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(10 * time.Minute),
	}
	policy := Policy{Version: "research-v0", RequiredEffectDomains: 2,
		RequiredNoEffectDomains: 2, MaxClockSkew: 30 * time.Second}
	return op, policy, now
}

func observation(op OperationEnvelope, domain string, state ObservationState, now time.Time) Observation {
	digest := sha256.Sum256([]byte("evidence-" + domain))
	return Observation{
		Provider: domain, TrustDomain: domain, OperationID: op.OperationID,
		ExecutionID: op.ExecutionID, TargetProvider: op.TargetProvider,
		TargetResource: op.TargetResource, Action: op.Action,
		ParameterDigest: op.ParameterDigest, NativeTransaction: "txn-" + domain,
		State: state, Authoritative: true, ObservedAt: now.Add(-time.Second),
		ValidUntil: now.Add(time.Minute), EvidenceDigest: hex.EncodeToString(digest[:]),
	}
}

func TestEffectRequiresIndependentTrustDomains(t *testing.T) {
	op, policy, now := fixture()
	one := observation(op, "provider-a", ObservationEffect, now)
	got := Reduce(op, []Observation{one}, policy, now)
	if got.State != StateIndeterminate {
		t.Fatalf("one trust domain must not confirm effect: got %s", got.State)
	}
	two := observation(op, "resource-domain-b", ObservationEffect, now)
	got = Reduce(op, []Observation{one, two}, policy, now)
	if got.State != StateEffectConfirmed {
		t.Fatalf("two independent trust domains should confirm effect: got %s (%s)", got.State, got.Reason)
	}
}

func TestDispatchAndAttemptNeverConfirmEffect(t *testing.T) {
	op, policy, now := fixture()
	for _, state := range []ObservationState{ObservationDispatched, ObservationAttempted} {
		got := Reduce(op, []Observation{observation(op, "provider-a", state, now)}, policy, now)
		if got.State == StateEffectConfirmed {
			t.Fatalf("%s must not confirm effect", state)
		}
	}
}

func TestContradictoryAuthoritativeSourcesConflict(t *testing.T) {
	op, policy, now := fixture()
	a := observation(op, "provider-a", ObservationEffect, now)
	b := observation(op, "resource-b", ObservationNoEffect, now)
	got := Reduce(op, []Observation{a, b}, policy, now)
	if got.State != StateConflicting {
		t.Fatalf("expected conflict, got %s", got.State)
	}
}

func TestWrongTargetCannotConfirmEffect(t *testing.T) {
	op, policy, now := fixture()
	a := observation(op, "provider-a", ObservationEffect, now)
	b := observation(op, "resource-b", ObservationEffect, now)
	b.TargetResource = "service/other"
	got := Reduce(op, []Observation{a, b}, policy, now)
	if got.State != StateConflicting {
		t.Fatalf("wrong target must be conflicting, got %s", got.State)
	}
}

func TestExpiredEvidenceIsIndeterminate(t *testing.T) {
	op, policy, now := fixture()
	a := observation(op, "provider-a", ObservationEffect, now)
	b := observation(op, "resource-b", ObservationEffect, now)
	a.ValidUntil = now
	got := Reduce(op, []Observation{a, b}, policy, now)
	if got.State != StateIndeterminate {
		t.Fatalf("expired evidence must not confirm effect, got %s", got.State)
	}
}

func TestDuplicateTrustDomainDoesNotCountTwice(t *testing.T) {
	op, policy, now := fixture()
	a := observation(op, "same-domain", ObservationEffect, now)
	b := observation(op, "same-domain", ObservationEffect, now)
	b.NativeTransaction = "txn-duplicate"
	got := Reduce(op, []Observation{a, b}, policy, now)
	if got.State != StateIndeterminate {
		t.Fatalf("duplicate trust domain must not satisfy quorum, got %s", got.State)
	}
}

func TestProviderOutageOrNoEvidenceIsIndeterminate(t *testing.T) {
	op, policy, now := fixture()
	got := Reduce(op, nil, policy, now)
	if got.State != StateIndeterminate {
		t.Fatalf("no evidence must be indeterminate, got %s", got.State)
	}
}

func TestSameDomainLifecycleProgressionUsesLatestObservation(t *testing.T) {
	op, policy, now := fixture()
	dispatched := observation(op, "provider-a", ObservationDispatched, now.Add(-20*time.Second))
	attempted := observation(op, "provider-a", ObservationAttempted, now.Add(-10*time.Second))
	got := Reduce(op, []Observation{dispatched, attempted}, policy, now)
	if got.State != StateAttempted {
		t.Fatalf("later attempt should supersede earlier dispatch within one domain, got %s", got.State)
	}
}

func TestSameDomainContradictoryTerminalStatesConflict(t *testing.T) {
	op, policy, now := fixture()
	effect := observation(op, "provider-a", ObservationEffect, now.Add(-10*time.Second))
	noEffect := observation(op, "provider-a", ObservationNoEffect, now)
	got := Reduce(op, []Observation{effect, noEffect}, policy, now)
	if got.State != StateConflicting {
		t.Fatalf("contradictory terminal states in one trust domain must conflict, got %s", got.State)
	}
}
