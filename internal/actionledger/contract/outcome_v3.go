// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package contract

import "context"

// SchemaVersionV3 introduces explicit, immutable attempt outcome assertions.
// It is additive: the v1 reducer and v2 Event contract are unchanged.
const SchemaVersionV3 uint32 = 3

// OutcomeAssertion is a verifier-bound statement about one dispatched attempt.
// Validate checks structure and binding completeness only; trusted verifier
// code must authenticate the evidence and prove that it supports the outcome.
type OutcomeAssertion struct {
	SchemaVersion          uint32
	ActionID               ActionID
	AttemptID              AttemptID
	TenantID               TenantID
	Principal              Principal
	IntentDigest           IntentDigest
	ProviderRef            string
	AdapterContractVersion AdapterContractVersion
	Outcome                AttemptOutcome
	ObservationRef         ObservationRef
	EvidenceRef            EvidenceRef
}

func (a OutcomeAssertion) Validate() error {
	if a.SchemaVersion != SchemaVersionV3 {
		return NewError(CodeIntegrityFailure, "unsupported outcome assertion schema version", nil)
	}
	if a.ActionID == "" || a.AttemptID == "" || a.TenantID == "" ||
		a.ProviderRef == "" || a.AdapterContractVersion == "" ||
		a.ObservationRef == "" || a.EvidenceRef == "" {
		return NewError(CodeIntegrityFailure, "outcome assertion requires complete action, attempt, tenant, provider, adapter, observation, and evidence bindings", nil)
	}
	if err := a.Principal.Validate(); err != nil {
		return err
	}
	if err := a.IntentDigest.Validate(); err != nil {
		return err
	}
	switch a.Outcome {
	case OutcomeSucceeded, OutcomeDefiniteNotExecuted, OutcomeDefiniteFailure, OutcomeUnknown:
		return nil
	default:
		return NewError(CodeIntegrityFailure, "unsupported attempt outcome classification", nil)
	}
}

// VerifiedReconciliationEvidenceBinding is a typed attestation envelope
// emitted by the trusted reconciliation evidence-verification boundary.
// It binds evidence to the exact action/attempt descriptor and outcome.
//
// This is not a cryptographic proof. The caller must authenticate VerifierRef
// and VerificationRef and ensure only the trusted verifier issues this value.
type VerifiedReconciliationEvidenceBinding struct {
	SchemaVersion          uint32
	ActionID               ActionID
	AttemptID              AttemptID
	TenantID               TenantID
	Principal              Principal
	IntentDigest           IntentDigest
	ProviderRef            string
	AdapterContractVersion AdapterContractVersion
	ReconciliationID       ReconciliationID
	Outcome                AttemptOutcome
	ObservationRef         ObservationRef
	EvidenceRef            EvidenceRef
	EvidenceDigest         string
	VerifierRef            string
	VerifierKeyID          string
	VerificationRef        DecisionRef
	AttestationSignature   string
}

func (b VerifiedReconciliationEvidenceBinding) ValidateFor(assertion OutcomeAssertion, reconciliationID ReconciliationID, outcome AttemptOutcome, evidenceRef EvidenceRef) error {
	if b.SchemaVersion != SchemaVersionV3 ||
		b.ActionID != assertion.ActionID || b.AttemptID != assertion.AttemptID ||
		b.TenantID != assertion.TenantID || !b.Principal.SameIdentity(assertion.Principal) ||
		b.IntentDigest != assertion.IntentDigest || b.ProviderRef != assertion.ProviderRef ||
		b.AdapterContractVersion != assertion.AdapterContractVersion ||
		b.ReconciliationID != reconciliationID || b.Outcome != outcome ||
		b.EvidenceRef == "" || b.EvidenceRef != evidenceRef ||
		b.ObservationRef == "" || b.EvidenceDigest == "" ||
		b.VerifierRef == "" || b.VerifierKeyID == "" || b.VerificationRef == "" || b.AttestationSignature == "" {
		return NewError(CodeIntegrityFailure, "verified reconciliation evidence is missing or does not bind the exact attempt, descriptor, reconciliation, outcome, and verifier decision", nil)
	}
	if err := b.Principal.Validate(); err != nil {
		return err
	}
	if err := b.IntentDigest.Validate(); err != nil {
		return err
	}
	if outcome != OutcomeSucceeded && outcome != OutcomeDefiniteNotExecuted && outcome != OutcomeDefiniteFailure {
		return NewError(CodeIntegrityFailure, "verified reconciliation evidence requires a definite supported outcome", nil)
	}
	return nil
}

// ReconciliationEvidenceAttestationVerifier authenticates the verifier-issued
// envelope, verifies its signature/key identity, and verifies the referenced
// evidence bytes and digest against the bound attempt descriptor.
type ReconciliationEvidenceAttestationVerifier interface {
	VerifyReconciliationEvidenceAttestation(context.Context, VerifiedReconciliationEvidenceBinding) error
}

// ValidateLifecycleV3WithEvidenceVerifier is the trusted acceptance path.
// It first applies structural lifecycle validation, then authenticates every
// definite reconciliation evidence attestation. Callers must not treat the
// structural-only ValidateLifecycleV3 result as authoritative evidence proof.
func ValidateLifecycleV3WithEvidenceVerifier(
	ctx context.Context,
	events []V3LifecycleEvent,
	assertion OutcomeAssertion,
	verifier ReconciliationEvidenceAttestationVerifier,
) error {
	if verifier == nil {
		return NewError(CodeUnauthorized, "trusted reconciliation evidence attestation verifier is required", nil)
	}
	if err := ValidateLifecycleV3(events, assertion); err != nil {
		return err
	}
	for _, event := range events {
		if event.Kind != V3EventReconciliationResolved {
			continue
		}
		if event.EvidenceBinding == nil {
			return NewError(CodeIntegrityFailure, "reconciliation resolution has no evidence attestation", nil)
		}
		if err := verifier.VerifyReconciliationEvidenceAttestation(ctx, *event.EvidenceBinding); err != nil {
			return NewError(CodeIntegrityFailure, "reconciliation evidence attestation verification failed", err)
		}
	}
	return nil
}

// V3LifecycleEventKind identifies the state transition represented by a
// schema-v3 lifecycle event. Events are supplied in aggregate sequence order.
type V3LifecycleEventKind string

const (
	V3EventDispatchCommitted          V3LifecycleEventKind = "DISPATCH_COMMITTED"
	V3EventOutcomeAccepted            V3LifecycleEventKind = "OUTCOME_ACCEPTED"
	V3EventReconciliationStarted      V3LifecycleEventKind = "RECONCILIATION_STARTED"
	V3EventReconciliationResolved     V3LifecycleEventKind = "RECONCILIATION_RESOLVED"
	V3EventReconciliationInconclusive V3LifecycleEventKind = "RECONCILIATION_INCONCLUSIVE"
	V3EventOperatorDisposition        V3LifecycleEventKind = "OPERATOR_DISPOSITION"
)

// V3LifecycleEvent carries the immutable attempt binding for a transition.
// Outcome is used only by OutcomeAccepted and ReconciliationResolved.
type V3LifecycleEvent struct {
	Sequence             uint64
	Kind                 V3LifecycleEventKind
	Assertion            OutcomeAssertion
	ReconciliationID     ReconciliationID
	Outcome              AttemptOutcome
	EvidenceRef          EvidenceRef
	EvidenceBinding      *VerifiedReconciliationEvidenceBinding
	ActorKind            ActorKind
	AuthorityDecisionRef DecisionRef
	RationaleRef         string
}

// ValidateLifecycleV3 validates one attempt's v3 outcome and reconciliation
// transitions. It is a pure structural check, not evidence verification,
// authentication, authorization, persistence, or distributed concurrency.
func ValidateLifecycleV3(events []V3LifecycleEvent, assertion OutcomeAssertion) error {
	if err := assertion.Validate(); err != nil {
		return err
	}
	if len(events) == 0 {
		return NewError(CodeConflict, "v3 lifecycle requires at least one event", nil)
	}

	var (
		expected                                      uint64 = 1
		dispatched, outcomeRecorded, outcomeAccepted  bool
		reconciliationStarted, reconciliationFinished bool
		operatorDisposition                           bool
		reconciliationID                              ReconciliationID
	)
	for _, event := range events {
		if event.Sequence != expected {
			return NewError(CodeIntegrityFailure, "v3 lifecycle sequence must be contiguous and ordered", nil)
		}
		expected++
		if event.Assertion != assertion {
			return NewError(CodeIntegrityFailure, "v3 lifecycle event changed immutable outcome assertion binding", nil)
		}
		switch event.Kind {
		case V3EventDispatchCommitted:
			if dispatched || outcomeRecorded || outcomeAccepted || reconciliationStarted {
				return NewError(CodeConflict, "dispatch boundary must occur exactly once before outcome transitions", nil)
			}
			dispatched = true
		case V3EventOutcomeAccepted:
			if !dispatched || outcomeRecorded || outcomeAccepted || reconciliationStarted {
				return NewError(CodeConflict, "outcome acceptance requires one prior dispatch and must precede reconciliation", nil)
			}
			if event.Outcome != assertion.Outcome || event.EvidenceRef != assertion.EvidenceRef {
				return NewError(CodeIntegrityFailure, "accepted outcome must exactly match the immutable verified assertion", nil)
			}
			outcomeRecorded = true
			outcomeAccepted = event.Outcome != OutcomeUnknown
		case V3EventReconciliationStarted:
			if !dispatched || !outcomeRecorded || outcomeAccepted || reconciliationStarted || assertion.Outcome != OutcomeUnknown || event.ReconciliationID == "" {
				return NewError(CodeConflict, "reconciliation requires a recorded UNKNOWN outcome after dispatch and one reconciliation ID", nil)
			}
			reconciliationStarted = true
			reconciliationID = event.ReconciliationID
		case V3EventReconciliationResolved:
			if !reconciliationStarted || reconciliationFinished || operatorDisposition ||
				event.ReconciliationID != reconciliationID || event.EvidenceBinding == nil {
				return NewError(CodeConflict, "evidence resolution requires one active reconciliation and a verifier-issued evidence binding", nil)
			}
			if err := event.EvidenceBinding.ValidateFor(assertion, reconciliationID, event.Outcome, event.EvidenceRef); err != nil {
				return err
			}
			reconciliationFinished = true
		case V3EventReconciliationInconclusive:
			if !reconciliationStarted || reconciliationFinished || operatorDisposition ||
				event.ReconciliationID != reconciliationID || event.Outcome != OutcomeUnknown {
				return NewError(CodeConflict, "inconclusive resolution requires one active reconciliation and preserves UNKNOWN", nil)
			}
			reconciliationFinished = true
		case V3EventOperatorDisposition:
			if !reconciliationStarted || reconciliationFinished || operatorDisposition ||
				event.ReconciliationID != reconciliationID || event.ActorKind != ActorOperator ||
				event.AuthorityDecisionRef == "" || event.RationaleRef == "" || event.EvidenceRef == "" {
				return NewError(CodeUnauthorized, "operator disposition requires a distinct authorized administrative record", nil)
			}
			// Deliberately does not change assertion.Outcome and cannot grant retry.
			operatorDisposition = true
			reconciliationFinished = true
		default:
			return NewError(CodeIntegrityFailure, "unknown schema-v3 lifecycle event kind", nil)
		}
	}
	if !dispatched {
		return NewError(CodeConflict, "v3 lifecycle has no dispatch boundary", nil)
	}
	if !outcomeRecorded {
		return NewError(CodeConflict, "v3 lifecycle has no accepted outcome record", nil)
	}
	return nil
}
