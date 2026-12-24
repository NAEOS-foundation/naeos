// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package contract

import (
	"context"
	"errors"
	"testing"
)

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

func validV3EvidenceBinding(a OutcomeAssertion, rid ReconciliationID, outcome AttemptOutcome) *VerifiedReconciliationEvidenceBinding {
	return &VerifiedReconciliationEvidenceBinding{
		SchemaVersion:          SchemaVersionV3,
		ActionID:               a.ActionID,
		AttemptID:              a.AttemptID,
		TenantID:               a.TenantID,
		Principal:              a.Principal,
		IntentDigest:           a.IntentDigest,
		ProviderRef:            a.ProviderRef,
		AdapterContractVersion: a.AdapterContractVersion,
		ReconciliationID:       rid,
		Outcome:                outcome,
		ObservationRef:         "reconciliation-observation-1",
		EvidenceRef:            "resolved-evidence",
		EvidenceDigest:         "sha256:abc123",
		VerifierRef:            "trusted-evidence-verifier",
		VerifierKeyID:          "trusted-verifier-key-1",
		VerificationRef:        "verification-decision-1",
		AttestationSignature:   "valid-test-signature",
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

func TestLifecycleV3RequiresAcceptedOutcomeRecord(t *testing.T) {
	a := validV3Assertion(OutcomeSucceeded)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("lifecycle without an accepted outcome record was accepted")
	}
}

func TestLifecycleV3RejectsReconciliationBeforeUnknownOutcomeRecorded(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("reconciliation started before UNKNOWN outcome was recorded")
	}
}

func TestLifecycleV3RejectsSecondDispatchAfterUnknownOutcomeRecorded(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: OutcomeUnknown, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventDispatchCommitted, Assertion: a},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("second dispatch accepted after UNKNOWN outcome was recorded")
	}
}

func TestLifecycleV3ReconciliationRequiresUnknown(t *testing.T) {
	a := validV3Assertion(OutcomeSucceeded)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("reconciliation started for definite outcome")
	}
}

func TestLifecycleV3AcceptsUnknownInconclusiveAndPreservesUnknown(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 4, Kind: V3EventReconciliationInconclusive, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeUnknown},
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
	binding := validV3EvidenceBinding(a, "recon-1", OutcomeSucceeded)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 4, Kind: V3EventReconciliationResolved, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeSucceeded, EvidenceRef: binding.EvidenceRef, EvidenceBinding: binding},
		{Sequence: 5, Kind: V3EventOperatorDisposition, Assertion: a, ReconciliationID: "recon-1", ActorKind: ActorOperator, AuthorityDecisionRef: "decision", RationaleRef: "reason", EvidenceRef: "reviewed"},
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
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: changed, ReconciliationID: "recon-1"},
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

func TestLifecycleV3RequiresVerifierAttestation(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 4, Kind: V3EventReconciliationResolved, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeSucceeded, EvidenceRef: "resolved-evidence"},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("resolution without verifier attestation accepted")
	}
}

func TestLifecycleV3RejectsEvidenceBindingMismatch(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	tests := []struct {
		name   string
		mutate func(*VerifiedReconciliationEvidenceBinding)
	}{
		{"cross attempt", func(b *VerifiedReconciliationEvidenceBinding) { b.AttemptID = "attempt-2" }},
		{"cross action", func(b *VerifiedReconciliationEvidenceBinding) { b.ActionID = "action-2" }},
		{"cross tenant", func(b *VerifiedReconciliationEvidenceBinding) { b.TenantID = "tenant-2" }},
		{"principal mismatch", func(b *VerifiedReconciliationEvidenceBinding) { b.Principal.Subject = "other-subject" }},
		{"intent mismatch", func(b *VerifiedReconciliationEvidenceBinding) { b.IntentDigest.Value = "other-digest" }},
		{"provider mismatch", func(b *VerifiedReconciliationEvidenceBinding) { b.ProviderRef = "provider-2" }},
		{"adapter mismatch", func(b *VerifiedReconciliationEvidenceBinding) { b.AdapterContractVersion = "adapter-v2" }},
		{"reconciliation mismatch", func(b *VerifiedReconciliationEvidenceBinding) { b.ReconciliationID = "recon-2" }},
		{"evidence ref mismatch", func(b *VerifiedReconciliationEvidenceBinding) { b.EvidenceRef = "other-evidence" }},
		{"missing evidence digest", func(b *VerifiedReconciliationEvidenceBinding) { b.EvidenceDigest = "" }},
		{"missing verifier", func(b *VerifiedReconciliationEvidenceBinding) { b.VerifierRef = "" }},
		{"missing verifier key", func(b *VerifiedReconciliationEvidenceBinding) { b.VerifierKeyID = "" }},
		{"missing signature", func(b *VerifiedReconciliationEvidenceBinding) { b.AttestationSignature = "" }},
		{"missing verification decision", func(b *VerifiedReconciliationEvidenceBinding) { b.VerificationRef = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := validV3EvidenceBinding(a, "recon-1", OutcomeSucceeded)
			tt.mutate(b)
			events := []V3LifecycleEvent{
				{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
				{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
				{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
				{Sequence: 4, Kind: V3EventReconciliationResolved, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeSucceeded, EvidenceRef: "resolved-evidence", EvidenceBinding: b},
			}
			if err := ValidateLifecycleV3(events, a); err == nil {
				t.Fatal("mismatched evidence binding accepted")
			}
		})
	}
}

func TestLifecycleV3RejectsResolutionOutcomeMismatch(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	b := validV3EvidenceBinding(a, "recon-1", OutcomeDefiniteFailure)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 4, Kind: V3EventReconciliationResolved, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeSucceeded, EvidenceRef: b.EvidenceRef, EvidenceBinding: b},
	}
	if err := ValidateLifecycleV3(events, a); err == nil {
		t.Fatal("evidence for a different outcome accepted")
	}
}

type evidenceAttestationVerifierFunc func(context.Context, VerifiedReconciliationEvidenceBinding) error

func (f evidenceAttestationVerifierFunc) VerifyReconciliationEvidenceAttestation(ctx context.Context, binding VerifiedReconciliationEvidenceBinding) error {
	return f(ctx, binding)
}

func TestLifecycleV3WithEvidenceVerifierRejectsMissingVerifier(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
	}
	if err := ValidateLifecycleV3WithEvidenceVerifier(context.Background(), events, a, nil); err == nil {
		t.Fatal("trusted evidence verifier absence accepted")
	}
}

func TestLifecycleV3WithEvidenceVerifierRejectsInvalidSignature(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	b := validV3EvidenceBinding(a, "recon-1", OutcomeSucceeded)
	b.AttestationSignature = "forged-signature"
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 4, Kind: V3EventReconciliationResolved, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeSucceeded, EvidenceRef: b.EvidenceRef, EvidenceBinding: b},
	}
	verifier := evidenceAttestationVerifierFunc(func(_ context.Context, binding VerifiedReconciliationEvidenceBinding) error {
		if binding.AttestationSignature != "valid-test-signature" {
			return errors.New("signature verification failed")
		}
		return nil
	})
	if err := ValidateLifecycleV3WithEvidenceVerifier(context.Background(), events, a, verifier); err == nil {
		t.Fatal("invalid verifier attestation signature accepted")
	}
}

func TestLifecycleV3WithEvidenceVerifierAcceptsVerifiedAttestation(t *testing.T) {
	a := validV3Assertion(OutcomeUnknown)
	b := validV3EvidenceBinding(a, "recon-1", OutcomeSucceeded)
	events := []V3LifecycleEvent{
		{Sequence: 1, Kind: V3EventDispatchCommitted, Assertion: a},
		{Sequence: 2, Kind: V3EventOutcomeAccepted, Assertion: a, Outcome: a.Outcome, EvidenceRef: a.EvidenceRef},
		{Sequence: 3, Kind: V3EventReconciliationStarted, Assertion: a, ReconciliationID: "recon-1"},
		{Sequence: 4, Kind: V3EventReconciliationResolved, Assertion: a, ReconciliationID: "recon-1", Outcome: OutcomeSucceeded, EvidenceRef: b.EvidenceRef, EvidenceBinding: b},
	}
	verifier := evidenceAttestationVerifierFunc(func(_ context.Context, binding VerifiedReconciliationEvidenceBinding) error {
		if binding.AttestationSignature != "valid-test-signature" || binding.VerifierKeyID == "" {
			return errors.New("invalid attestation")
		}
		return nil
	})
	if err := ValidateLifecycleV3WithEvidenceVerifier(context.Background(), events, a, verifier); err != nil {
		t.Fatalf("valid verifier attestation rejected: %v", err)
	}
}
