// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package contract

import "testing"

func validV3Assertion(outcome AttemptOutcome) OutcomeAssertion {
	return OutcomeAssertion{
		SchemaVersion:          SchemaVersionV3,
		ActionID:               "action-1",
		AttemptID:              "attempt-1",
		TenantID:               "tenant-1",
		Principal:              Principal{Issuer: "https://issuer.example", Subject: "subject-1"},
		IntentDigest:           IntentDigest{Algorithm: "sha256", CanonicalizationVersion: "v1", Value: "digest"},
		ProviderRef:            "provider-1",
		AdapterContractVersion: "adapter-v1",
		Outcome:                outcome,
		ObservationRef:         "observation-1",
		EvidenceRef:            "evidence-1",
	}
}

func TestOutcomeAssertionV3RequiresCompleteBindings(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	if err := a.Validate(); err != nil {
		t.Fatalf("valid assertion rejected: %v", err)
	}
	a.ProviderRef = ""
	if err := a.Validate(); err == nil {
		t.Fatal("missing provider binding accepted")
	}
}

func TestOutcomeAssertionV3RejectsUnknownClassificationValue(t *testing.T) {
	a := validV3Assertion(AttemptOutcome("MAYBE"))
	if err := a.Validate(); err == nil {
		t.Fatal("unsupported outcome accepted")
	}
}

func TestLifecycleV3AllowsReconciliationAfterAcceptedUnknown(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: OutcomeUnknown, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 4, Kind: V3EventReconciliationInconclusive, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeUnknown},
	}
	if err := ValidateLifecycleV3(events, a); err != nil {
		t.Fatalf("accepted UNKNOWN must remain reconcilable: %v", err)
	}
}

func TestLifecycleV3ReconciliationRequiresUnknown(t *testing.T) {
	a := validV3Assertion(OutcomeSucceeded)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("reconciliation started for definite outcome")
	}
}

func TestLifecycleV3AcceptsUnknownInconclusiveAndPreservesUnknown(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 3, Kind: V3EventReconciliationInconclusive, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeUnknown},
	}
	if err := ValidateLifecycleV3(events, a); err != nil {
		t.Fatalf("valid inconclusive lifecycle rejected: %v", err)
	}
	if a.Outcome != OutcomeUnknown {
		t.Fatal("inconclusive reconciliation mutated provider assertion")
	}
}

func TestLifecycleV3RejectsSecondTerminalResolution(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 3, Kind: V3EventReconciliationResolved, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeSucceeded, EvidenceRef: "resolved-evidence"},
		{Sequence: 4, Kind: V3EventOperatorDisposition, Assertion: a, ReconciliationID: "recon-1", ActorKind: ActorOperator, AuthorityDecisionRef: "decision", RationaleRef: "reason", EvidenceRef: "reviewed"},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("competing terminal resolution accepted")
	}
}

func TestLifecycleV3RejectsAssertionBindingDrift(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	changed := a
	changed.ProviderRef = "provider-2"
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventReconciliationStarted, Assertion: changed, ReconciliationID: "recon-1"},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("provider binding drift accepted")
	}
}

func TestLifecycleV3RejectsSequenceGap(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{{Sequence: 2, Kind: V3EventDispatchCommitted, Assertion: a}}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("sequence gap accepted")
	}
}
