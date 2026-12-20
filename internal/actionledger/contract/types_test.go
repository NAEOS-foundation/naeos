// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package contract

import (
	"errors"
	"testing"
)

func validEvent(eventType EventType) Event {
	return Event{
		ID: "evt-1", ActionID: "act-1", TenantID: "tenant-1",
		Principal: Principal{Issuer: "https://issuer.example", Subject: "user-1"},
		Sequence:  1, SchemaVersion: SchemaVersionV2, Type: eventType,
		ActorKind: ActorPrincipal, ActorRef: "actor-1",
		IntentDigest: IntentDigest{Algorithm: "sha256", CanonicalizationVersion: "v1", Value: "digest-1"},
	}
}

func TestPrincipalIsIssuerQualified(t *testing.T) {
	a := Principal{Issuer: "issuer-a", Subject: "same"}
	b := Principal{Issuer: "issuer-b", Subject: "same"}
	if a.SameIdentity(b) {
		t.Fatal("same subject under different issuers must not be identical")
	}
	if !a.SameIdentity(Principal{Issuer: "issuer-a", Subject: "same"}) {
		t.Fatal("identical issuer/subject pair should match")
	}
	if err := (Principal{Subject: "missing-issuer"}).Validate(); !IsCode(err, CodeUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
}

func TestIdempotencyScopeValidation(t *testing.T) {
	scope := IdempotencyScope{
		TenantID: "t", Principal: Principal{Issuer: "i", Subject: "s"}, Key: "k",
	}
	if err := scope.Validate(); err != nil {
		t.Fatal(err)
	}
	scope.Principal.Issuer = ""
	if err := scope.Validate(); !IsCode(err, CodeUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
}

func TestIntentDigestRequiresVersionedValue(t *testing.T) {
	digest := IntentDigest{Algorithm: "sha256", Value: "abc"}
	if err := digest.Validate(); !IsCode(err, CodeIntegrityFailure) {
		t.Fatalf("expected integrity failure, got %v", err)
	}
}

func TestEventRejectsUnknownTypeAndSchema(t *testing.T) {
	event := validEvent(EventType("UNRECOGNIZED"))
	if err := event.Validate(); !IsCode(err, CodeIntegrityFailure) {
		t.Fatalf("expected integrity failure, got %v", err)
	}
	event = validEvent(EventActionProposed)
	event.SchemaVersion = 1
	if err := event.Validate(); !IsCode(err, CodeIntegrityFailure) {
		t.Fatalf("expected integrity failure, got %v", err)
	}
}

func TestEventRequiredBindings(t *testing.T) {
	tests := []struct {
		name  string
		event Event
		want  ErrorCode
	}{
		{"proposal digest", func() Event { e := validEvent(EventActionProposed); e.IntentDigest = IntentDigest{}; return e }(), CodeIntegrityFailure},
		{"reservation fence", validEvent(EventAttemptReserved), CodeIntegrityFailure},
		{"operator identity", validEvent(EventOperatorResolutionRecorded), CodeUnauthorized},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.event.Validate(); !IsCode(err, test.want) {
				t.Fatalf("expected %s, got %v", test.want, err)
			}
		})
	}
}

func TestRetryRequiresAuthoritativeNonExecutionAndDistinctAttempt(t *testing.T) {
	retry := RetryAuthorization{
		ActionID:                          "action-1",
		TenantID:                          "tenant-1",
		Principal:                         Principal{Issuer: "https://issuer.example", Subject: "user-1"},
		IntentDigest:                      IntentDigest{Algorithm: "sha256", CanonicalizationVersion: "v1", Value: "digest-1"},
		AdapterContractVersion:            "adapter-v1",
		PriorOutcome:                      OutcomeDefiniteNotExecuted,
		PreviousAttemptID:                 "attempt-1",
		AuthoritativeNonExecutionEvidence: "evidence-1",
		FreshDecision:                     "decision-2",
		NewAttemptID:                      "attempt-2",
	}
	if err := retry.Validate(); err != nil {
		t.Fatal(err)
	}
	retry.PriorOutcome = OutcomeUnknown
	if err := retry.Validate(); !IsCode(err, CodeUnknownOutcome) {
		t.Fatalf("UNKNOWN must not authorize retry: %v", err)
	}
	retry.PriorOutcome = OutcomeDefiniteNotExecuted
	retry.NewAttemptID = retry.PreviousAttemptID
	if err := retry.Validate(); !IsCode(err, CodeUnknownOutcome) {
		t.Fatalf("retry must use a distinct attempt ID: %v", err)
	}
}

func TestDispatchOrderRequiresReservationAndRevalidation(t *testing.T) {
	reserved := validEvent(EventAttemptReserved)
	reserved.AttemptID = "attempt-1"
	reserved.FencingGeneration = 7
	reserved.ExpectedAggregateVersion = 1
	reserved.AdapterContractVersion = "adapter-v1"
	reserved.ProviderRef = "provider-1"

	revalidated := validEvent(EventFinalAuthorizationRevalidated)
	revalidated.ID = "evt-2"
	revalidated.Sequence = 2
	revalidated.AttemptID = "attempt-1"
	revalidated.DecisionRef = "decision-1"
	revalidated.FencingGeneration = 7
	revalidated.ExpectedAggregateVersion = 2
	revalidated.AdapterContractVersion = "adapter-v1"
	revalidated.ProviderRef = "provider-1"

	boundary := validEvent(EventDispatchBoundaryCommitted)
	boundary.ID = "evt-3"
	boundary.Sequence = 3
	boundary.AttemptID = "attempt-1"
	boundary.FencingGeneration = 7
	boundary.ExpectedAggregateVersion = 3
	boundary.AdapterContractVersion = "adapter-v1"
	boundary.ProviderRef = "provider-1"

	if err := ValidateDispatchOrder([]Event{reserved, revalidated, boundary}, "act-1", "attempt-1", 7); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDispatchOrder([]Event{revalidated, reserved, boundary}, "act-1", "attempt-1", 7); err == nil {
		t.Fatal("expected reordered event stream to be rejected")
	}
	if err := ValidateDispatchOrder([]Event{reserved, boundary}, "act-1", "attempt-1", 7); err == nil {
		t.Fatal("expected incomplete event stream to be rejected")
	}
}

func TestDispatchOrderRejectsDuplicateIDsSequenceGapsAndScopeDrift(t *testing.T) {
	reserved := validEvent(EventAttemptReserved)
	reserved.AttemptID = "attempt-1"
	reserved.FencingGeneration = 7
	reserved.ExpectedAggregateVersion = 1

	revalidated := validEvent(EventFinalAuthorizationRevalidated)
	revalidated.ID = "evt-2"
	revalidated.Sequence = 2
	revalidated.AttemptID = "attempt-1"
	revalidated.DecisionRef = "decision-1"
	revalidated.FencingGeneration = 7
	revalidated.ExpectedAggregateVersion = 2

	boundary := validEvent(EventDispatchBoundaryCommitted)
	boundary.ID = "evt-3"
	boundary.Sequence = 3
	boundary.AttemptID = "attempt-1"
	boundary.FencingGeneration = 7
	boundary.ExpectedAggregateVersion = 3

	tests := []struct {
		name   string
		events []Event
	}{
		{"duplicate event ID", []Event{reserved, revalidated, func() Event { e := boundary; e.ID = reserved.ID; return e }()}},
		{"sequence gap", []Event{reserved, func() Event { e := revalidated; e.Sequence = 3; return e }(), boundary}},
		{"tenant drift", []Event{reserved, func() Event { e := revalidated; e.TenantID = "tenant-other"; return e }(), boundary}},
		{"principal drift", []Event{reserved, func() Event { e := revalidated; e.Principal.Subject = "other"; return e }(), boundary}},
		{"intent drift", []Event{reserved, func() Event { e := revalidated; e.IntentDigest.Value = "other"; return e }(), boundary}},
		{"duplicate reservation", []Event{reserved, func() Event { e := reserved; e.ID = "evt-2"; e.Sequence = 2; e.ExpectedAggregateVersion = 2; return e }(), boundary}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateDispatchOrder(tt.events, "act-1", "attempt-1", 7); err == nil {
				t.Fatal("expected invalid stream to be rejected")
			}
		})
	}
}

func TestDispatchOrderRejectsAdapterOrProviderDrift(t *testing.T) {
	reserved := validEvent(EventAttemptReserved)
	reserved.AttemptID = "attempt-1"
	reserved.FencingGeneration = 7
	reserved.ExpectedAggregateVersion = 1
	reserved.AdapterContractVersion = "adapter-v1"
	reserved.ProviderRef = "provider-1"

	revalidated := validEvent(EventFinalAuthorizationRevalidated)
	revalidated.ID = "evt-2"
	revalidated.Sequence = 2
	revalidated.AttemptID = "attempt-1"
	revalidated.DecisionRef = "decision-1"
	revalidated.FencingGeneration = 7
	revalidated.ExpectedAggregateVersion = 2
	revalidated.AdapterContractVersion = "adapter-v1"
	revalidated.ProviderRef = "provider-1"

	boundary := validEvent(EventDispatchBoundaryCommitted)
	boundary.ID = "evt-3"
	boundary.Sequence = 3
	boundary.AttemptID = "attempt-1"
	boundary.FencingGeneration = 7
	boundary.ExpectedAggregateVersion = 3
	boundary.AdapterContractVersion = "adapter-v1"
	boundary.ProviderRef = "provider-1"

	revalidated.ProviderRef = "provider-other"
	if err := ValidateDispatchOrder([]Event{reserved, revalidated, boundary}, "act-1", "attempt-1", 7); err == nil {
		t.Fatal("provider drift must be rejected")
	}
}

func TestReconciliationEventsRequireCompleteBinding(t *testing.T) {
	event := validEvent(EventReconciliationObservationRecorded)
	event.AttemptID = "attempt-1"
	event.ReconciliationID = "recon-1"
	event.ObservationRef = "observation-1"
	event.DecisionRef = "authority-decision-1"
	event.AdapterContractVersion = "adapter-v1"
	event.ProviderRef = "provider-1"
	event.ExpectedAggregateVersion = 4
	event.FencingGeneration = 9
	if err := event.Validate(); err != nil {
		t.Fatalf("complete reconciliation event rejected: %v", err)
	}

	event.ProviderRef = ""
	if err := event.Validate(); !IsCode(err, CodeIntegrityFailure) {
		t.Fatalf("missing provider binding must fail: %v", err)
	}
}

func TestOperatorResolutionRequiresOperatorAndAuthorityBinding(t *testing.T) {
	event := validEvent(EventOperatorResolutionRecorded)
	event.ActorKind = ActorOperator
	event.ReconciliationID = "recon-1"
	event.AttemptID = "attempt-1"
	event.DecisionRef = "operator-authority-decision"
	event.ReasonRef = "reason-1"
	event.EvidenceRef = "reviewed-evidence-1"
	event.AdapterContractVersion = "adapter-v1"
	event.ProviderRef = "provider-1"
	event.ExpectedAggregateVersion = 5
	event.FencingGeneration = 10
	if err := event.Validate(); err != nil {
		t.Fatalf("complete operator resolution event rejected: %v", err)
	}

	event.DecisionRef = ""
	if err := event.Validate(); !IsCode(err, CodeUnauthorized) {
		t.Fatalf("missing operator authority decision must fail closed: %v", err)
	}
}

func TestReconciliationCommandRequiresFullBindingAndObservation(t *testing.T) {
	binding := ReconciliationBinding{
		ReconciliationID: "recon-1", ActionID: "action-1", AttemptID: "attempt-1",
		TenantID: "tenant-1", Principal: Principal{Issuer: "issuer", Subject: "subject"},
		IntentDigest:           IntentDigest{Algorithm: "sha256", CanonicalizationVersion: "v1", Value: "digest"},
		AdapterContractVersion: "adapter-v1", ProviderRef: "provider-1",
		ExpectedAggregateVersion: 8, FencingGeneration: 12,
		ActorKind: ActorOperator, ActorRef: "operator-1", AuthorityDecision: "authority-1",
	}
	command := ReconciliationObservationCommand{Binding: binding, ObservationRef: "observation-1"}
	if err := command.Validate(); err != nil {
		t.Fatalf("valid observation command rejected: %v", err)
	}
	command.Binding.ExpectedAggregateVersion = 0
	if err := command.Validate(); !IsCode(err, CodeIntegrityFailure) {
		t.Fatalf("missing expected version must fail: %v", err)
	}
}

func TestTypedErrorWrapping(t *testing.T) {
	base := NewError(CodeUnavailable, "store unavailable", nil)
	wrapped := NewError(CodeConflict, "append failed", base)
	if !IsCode(wrapped, CodeConflict) {
		t.Fatal("outer code lost")
	}
	var contractError *ContractError
	if !errors.As(wrapped, &contractError) || contractError.Code != CodeConflict {
		t.Fatalf("errors.As failed: %v", wrapped)
	}
	if !IsCode(errors.Unwrap(wrapped), CodeUnavailable) {
		t.Fatal("wrapped cause classification lost")
	}
}

func FuzzEventValidationNeverPanics(f *testing.F) {
	f.Add("ACTION_PROPOSED", uint32(2), uint64(1))
	f.Add("UNKNOWN", uint32(99), uint64(0))
	f.Fuzz(func(t *testing.T, eventType string, schema uint32, sequence uint64) {
		event := validEvent(EventType(eventType))
		event.SchemaVersion = schema
		event.Sequence = sequence
		_ = event.Validate()
	})
}
