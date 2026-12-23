// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package contract

import "testing"

func lifecycleBase() []Event {
	proposal := validEvent(EventActionProposed)
	proposal.Sequence = 1
	proposal.ID = "proposal"

	authorization := validEvent(EventActionAuthorized)
	authorization.Sequence = 2
	authorization.ID = "authorization"
	authorization.DecisionRef = "decision"

	reservation := validEvent(EventAttemptReserved)
	reservation.Sequence = 3
	reservation.ID = "reservation"
	reservation.AttemptID = "attempt-1"
	reservation.ExpectedAggregateVersion = 3
	reservation.FencingGeneration = 4
	reservation.AdapterContractVersion = "adapter-v1"
	reservation.ProviderRef = "provider-1"

	revalidation := validEvent(EventFinalAuthorizationRevalidated)
	revalidation.Sequence = 4
	revalidation.ID = "revalidation"
	revalidation.AttemptID = "attempt-1"
	revalidation.ExpectedAggregateVersion = 4
	revalidation.FencingGeneration = 4
	revalidation.AdapterContractVersion = "adapter-v1"
	revalidation.ProviderRef = "provider-1"
	revalidation.DecisionRef = "fresh-decision"

	dispatch := validEvent(EventDispatchBoundaryCommitted)
	dispatch.Sequence = 5
	dispatch.ID = "dispatch"
	dispatch.AttemptID = "attempt-1"
	dispatch.ExpectedAggregateVersion = 5
	dispatch.FencingGeneration = 4
	dispatch.AdapterContractVersion = "adapter-v1"
	dispatch.ProviderRef = "provider-1"

	return []Event{proposal, authorization, reservation, revalidation, dispatch}
}

func appendLifecycleEvent(events []Event, event Event) []Event {
	event.Sequence = uint64(len(events) + 1)
	event.ID = EventID("event-" + string(rune('a'+len(events))))
	if event.ExpectedAggregateVersion != 0 {
		event.ExpectedAggregateVersion = event.Sequence
	}
	return append(events, event)
}

func TestValidateLifecycleRejectsImmutableScopeDrift(t *testing.T) {
	mutations := []struct {
		name   string
		mutate func(*Event)
	}{
		{"tenant", func(e *Event) { e.TenantID = "tenant-other" }},
		{"principal issuer", func(e *Event) { e.Principal.Issuer = "https://other-issuer.example" }},
		{"principal subject", func(e *Event) { e.Principal.Subject = "other-user" }},
		{"intent digest", func(e *Event) { e.IntentDigest.Value = "different-digest" }},
		{"digest algorithm", func(e *Event) { e.IntentDigest.Algorithm = "sha512" }},
		{"canonicalization version", func(e *Event) { e.IntentDigest.CanonicalizationVersion = "v2" }},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			events := lifecycleBase()
			mutation.mutate(&events[1])
			if err := ValidateLifecycle(events, "act-1"); !IsCode(err, CodeIntegrityFailure) {
				t.Fatalf("expected immutable scope drift to fail with integrity error, got %v", err)
			}
		})
	}
}

func TestValidateLifecycleRequiresDispatchBeforeOutcome(t *testing.T) {
	events := lifecycleBase()
	observed := validEvent(EventAttemptOutcomeObserved)
	observed.AttemptID = "attempt-1"
	observed.ObservationRef = "provider-observation"
	events = appendLifecycleEvent(events[:2], observed)
	if err := ValidateLifecycle(events, "act-1"); err == nil {
		t.Fatal("outcome observed before dispatch must be rejected")
	}
}

func TestValidateLifecycleRejectsDuplicateAndPrematureOutcomes(t *testing.T) {
	observed := validEvent(EventAttemptOutcomeObserved)
	observed.AttemptID = "attempt-1"
	observed.ObservationRef = "observation-1"

	events := appendLifecycleEvent(lifecycleBase(), observed)
	duplicate := observed
	duplicate.ObservationRef = "observation-2"
	events = appendLifecycleEvent(events, duplicate)
	if err := ValidateLifecycle(events, "act-1"); err == nil {
		t.Fatal("duplicate outcome observation must be rejected")
	}

	accepted := validEvent(EventAttemptOutcomeAccepted)
	accepted.AttemptID = "attempt-1"
	accepted.EvidenceRef = "accepted-evidence"
	if err := ValidateLifecycle(appendLifecycleEvent(lifecycleBase(), accepted), "act-1"); err == nil {
		t.Fatal("outcome acceptance without observation must be rejected")
	}
}

func TestValidateLifecycleRequiresReconciliationEvidenceBeforeResolution(t *testing.T) {
	observed := validEvent(EventAttemptOutcomeObserved)
	observed.AttemptID = "attempt-1"
	observed.ObservationRef = "attempt-observation"
	events := appendLifecycleEvent(lifecycleBase(), observed)

	started := validEvent(EventReconciliationStarted)
	started.AttemptID = "attempt-1"
	started.ReconciliationID = "recon-1"
	started.DecisionRef = "reconciliation-authority"
	started.AdapterContractVersion = "adapter-v1"
	started.ProviderRef = "provider-1"
	started.ExpectedAggregateVersion = 7
	started.FencingGeneration = 4
	events = appendLifecycleEvent(events, started)

	resolved := validEvent(EventReconciliationResolved)
	resolved.AttemptID = "attempt-1"
	resolved.ReconciliationID = "recon-1"
	resolved.DecisionRef = "reconciliation-authority"
	resolved.AdapterContractVersion = "adapter-v1"
	resolved.ProviderRef = "provider-1"
	resolved.ExpectedAggregateVersion = 8
	resolved.FencingGeneration = 4
	resolved.EvidenceRef = "evidence"
	if err := ValidateLifecycle(appendLifecycleEvent(events, resolved), "act-1"); err == nil {
		t.Fatal("resolution without recorded and validated observation must be rejected")
	}
}

func TestValidateLifecycleRejectsReconciliationOrderAndDuplicateTerminal(t *testing.T) {
	observed := validEvent(EventAttemptOutcomeObserved)
	observed.AttemptID = "attempt-1"
	observed.ObservationRef = "attempt-observation"
	events := appendLifecycleEvent(lifecycleBase(), observed)

	started := validEvent(EventReconciliationStarted)
	started.AttemptID = "attempt-1"
	started.ReconciliationID = "recon-1"
	started.DecisionRef = "authority"
	started.AdapterContractVersion = "adapter-v1"
	started.ProviderRef = "provider-1"
	started.ExpectedAggregateVersion = 7
	started.FencingGeneration = 4
	events = appendLifecycleEvent(events, started)

	observation := validEvent(EventReconciliationObservationRecorded)
	observation.AttemptID = "attempt-1"
	observation.ReconciliationID = "recon-1"
	observation.DecisionRef = "authority"
	observation.AdapterContractVersion = "adapter-v1"
	observation.ProviderRef = "provider-1"
	observation.ExpectedAggregateVersion = 8
	observation.FencingGeneration = 4
	observation.ObservationRef = "recon-observation"
	events = appendLifecycleEvent(events, observation)

	validated := validEvent(EventReconciliationEvidenceValidated)
	validated.AttemptID = "attempt-1"
	validated.ReconciliationID = "recon-1"
	validated.DecisionRef = "authority"
	validated.AdapterContractVersion = "adapter-v1"
	validated.ProviderRef = "provider-1"
	validated.ExpectedAggregateVersion = 9
	validated.FencingGeneration = 4
	validated.ObservationRef = "recon-observation"
	validated.EvidenceRef = "validated-evidence"
	events = appendLifecycleEvent(events, validated)

	resolved := validEvent(EventReconciliationResolved)
	resolved.AttemptID = "attempt-1"
	resolved.ReconciliationID = "recon-1"
	resolved.DecisionRef = "authority"
	resolved.AdapterContractVersion = "adapter-v1"
	resolved.ProviderRef = "provider-1"
	resolved.ExpectedAggregateVersion = 10
	resolved.FencingGeneration = 4
	resolved.EvidenceRef = "validated-evidence"
	events = appendLifecycleEvent(events, resolved)
	if err := ValidateLifecycle(events, "act-1"); err != nil {
		t.Fatalf("valid reconciliation lifecycle rejected: %v", err)
	}

	events = appendLifecycleEvent(events, resolved)
	if err := ValidateLifecycle(events, "act-1"); err == nil {
		t.Fatal("duplicate terminal resolution must be rejected")
	}
}

func FuzzValidateLifecycleNeverPanics(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5})
	f.Add([]byte{6, 7, 8, 9})
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 128 {
			input = input[:128]
		}
		events := lifecycleBase()[:0]
		for i, value := range input {
			eventTypes := []EventType{
				EventActionProposed, EventActionAuthorized, EventActionDenied,
				EventAttemptReserved, EventFinalAuthorizationRevalidated,
				EventDispatchBoundaryCommitted, EventAttemptOutcomeObserved,
				EventAttemptOutcomeAccepted, EventReconciliationStarted,
				EventReconciliationObservationRecorded, EventReconciliationEvidenceValidated,
				EventReconciliationInconclusive, EventReconciliationResolved,
				EventOperatorResolutionRecorded,
			}
			event := validEvent(eventTypes[int(value)%len(eventTypes)])
			event.ID = EventID("fuzz-" + string(rune(i+1)))
			event.Sequence = uint64(i + 1)
			event.AttemptID = "attempt-1"
			event.ReconciliationID = "recon-1"
			event.DecisionRef = "decision"
			event.EvidenceRef = "evidence"
			event.ObservationRef = "observation"
			event.ReasonRef = "reason"
			event.AdapterContractVersion = "adapter-v1"
			event.ProviderRef = "provider-1"
			event.ExpectedAggregateVersion = uint64(i + 1)
			event.FencingGeneration = 4
			events = append(events, event)
		}
		_ = ValidateLifecycle(events, "act-1")
	})
}

func TestValidateLifecycleRejectsSecondAttemptWithoutRetryEvent(t *testing.T) {
	events := lifecycleBase()
	second := validEvent(EventAttemptReserved)
	second.ID = "second-attempt-reservation"
	second.Sequence = 6
	second.AttemptID = "attempt-2"
	second.ExpectedAggregateVersion = 6
	second.FencingGeneration = 5
	second.AdapterContractVersion = "adapter-v1"
	second.ProviderRef = "provider-1"
	if err := ValidateLifecycle(append(events, second), "act-1"); err == nil {
		t.Fatal("second attempt must fail closed until a distinct retry event is ratified")
	}
}

func reconciliationLifecycle(t *testing.T) []Event {
	t.Helper()
	events := lifecycleBase()
	observed := validEvent(EventAttemptOutcomeObserved)
	observed.AttemptID = "attempt-1"
	observed.ObservationRef = "attempt-observation"
	events = appendLifecycleEvent(events, observed)

	started := validEvent(EventReconciliationStarted)
	started.AttemptID = "attempt-1"
	started.ReconciliationID = "recon-1"
	started.DecisionRef = "reconciliation-authority"
	started.AdapterContractVersion = "adapter-v1"
	started.ProviderRef = "provider-1"
	started.ExpectedAggregateVersion = 1
	started.FencingGeneration = 4
	events = appendLifecycleEvent(events, started)

	observation := validEvent(EventReconciliationObservationRecorded)
	observation.AttemptID = "attempt-1"
	observation.ReconciliationID = "recon-1"
	observation.DecisionRef = "reconciliation-authority"
	observation.AdapterContractVersion = "adapter-v1"
	observation.ProviderRef = "provider-1"
	observation.ExpectedAggregateVersion = 1
	observation.FencingGeneration = 4
	observation.ObservationRef = "recon-observation"
	events = appendLifecycleEvent(events, observation)

	validated := validEvent(EventReconciliationEvidenceValidated)
	validated.AttemptID = "attempt-1"
	validated.ReconciliationID = "recon-1"
	validated.DecisionRef = "reconciliation-authority"
	validated.AdapterContractVersion = "adapter-v1"
	validated.ProviderRef = "provider-1"
	validated.ExpectedAggregateVersion = 1
	validated.FencingGeneration = 4
	validated.ObservationRef = "recon-observation"
	validated.EvidenceRef = "validated-evidence"
	events = appendLifecycleEvent(events, validated)

	resolved := validEvent(EventReconciliationResolved)
	resolved.AttemptID = "attempt-1"
	resolved.ReconciliationID = "recon-1"
	resolved.DecisionRef = "reconciliation-authority"
	resolved.AdapterContractVersion = "adapter-v1"
	resolved.ProviderRef = "provider-1"
	resolved.ExpectedAggregateVersion = 1
	resolved.FencingGeneration = 4
	resolved.EvidenceRef = "validated-evidence"
	events = appendLifecycleEvent(events, resolved)
	return events
}

func TestValidateLifecycleBindsReconciliationScope(t *testing.T) {
	mutations := []struct {
		name   string
		index  int
		mutate func(*Event)
	}{
		{"provider", 7, func(e *Event) { e.ProviderRef = "provider-other" }},
		{"adapter", 8, func(e *Event) { e.AdapterContractVersion = "adapter-other" }},
		{"fencing generation", 9, func(e *Event) { e.FencingGeneration++ }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			events := reconciliationLifecycle(t)
			tc.mutate(&events[tc.index])
			if err := ValidateLifecycle(events, "act-1"); err == nil {
				t.Fatal("reconciliation scope drift must be rejected")
			}
		})
	}
}

func TestValidateLifecycleRequiresExactValidatedEvidenceReference(t *testing.T) {
	events := reconciliationLifecycle(t)
	events[len(events)-1].EvidenceRef = "different-evidence"
	if err := ValidateLifecycle(events, "act-1"); err == nil {
		t.Fatal("resolution must reference the exact evidence reference that was validated")
	}
}

func TestValidateLifecycleRejectsReconciliationAfterTerminalAttemptResolution(t *testing.T) {
	events := reconciliationLifecycle(t)
	started := validEvent(EventReconciliationStarted)
	started.AttemptID = "attempt-1"
	started.ReconciliationID = "recon-2"
	started.DecisionRef = "new-authority"
	started.AdapterContractVersion = "adapter-v1"
	started.ProviderRef = "provider-1"
	started.ExpectedAggregateVersion = 1
	started.FencingGeneration = 4
	events = appendLifecycleEvent(events, started)
	if err := ValidateLifecycle(events, "act-1"); err == nil {
		t.Fatal("a terminally resolved attempt must not accept a new reconciliation")
	}
}

func TestValidateLifecycleRejectsAggregateVersionMismatch(t *testing.T) {
	mutations := []struct {
		name  string
		index int
	}{
		{"reservation", 2},
		{"reconciliation start", 6},
		{"reconciliation observation", 7},
		{"evidence validation", 8},
		{"resolution", 9},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			events := reconciliationLifecycle(t)
			events[tc.index].ExpectedAggregateVersion++
			if err := ValidateLifecycle(events, "act-1"); err == nil {
				t.Fatal("aggregate version mismatch must be rejected")
			}
		})
	}
}


func TestValidateLifecycleEnforcesMutuallyExclusiveOutcomeAndReconciliation(t *testing.T) {
	observed := validEvent(EventAttemptOutcomeObserved)
	observed.AttemptID = "attempt-1"
	observed.ObservationRef = "attempt-observation"
	base := appendLifecycleEvent(lifecycleBase(), observed)

	t.Run("reconciliation after accepted outcome", func(t *testing.T) {
		events := append([]Event(nil), base...)
		accepted := validEvent(EventAttemptOutcomeAccepted)
		accepted.AttemptID = "attempt-1"
		accepted.EvidenceRef = "accepted-evidence"
		events = appendLifecycleEvent(events, accepted)
		started := validEvent(EventReconciliationStarted)
		started.AttemptID = "attempt-1"
		started.ReconciliationID = "recon-1"
		started.DecisionRef = "authority"
		started.AdapterContractVersion = "adapter-v1"
		started.ProviderRef = "provider-1"
		started.ExpectedAggregateVersion = 1
		started.FencingGeneration = 4
		events = appendLifecycleEvent(events, started)
		if err := ValidateLifecycle(events, "act-1"); err == nil {
			t.Fatal("reconciliation after accepted outcome must be rejected")
		}
	})

	t.Run("acceptance after reconciliation starts", func(t *testing.T) {
		events := append([]Event(nil), base...)
		started := validEvent(EventReconciliationStarted)
		started.AttemptID = "attempt-1"
		started.ReconciliationID = "recon-1"
		started.DecisionRef = "authority"
		started.AdapterContractVersion = "adapter-v1"
		started.ProviderRef = "provider-1"
		started.ExpectedAggregateVersion = 1
		started.FencingGeneration = 4
		events = appendLifecycleEvent(events, started)
		accepted := validEvent(EventAttemptOutcomeAccepted)
		accepted.AttemptID = "attempt-1"
		accepted.EvidenceRef = "accepted-evidence"
		events = appendLifecycleEvent(events, accepted)
		if err := ValidateLifecycle(events, "act-1"); err == nil {
			t.Fatal("outcome acceptance after reconciliation starts must be rejected")
		}
	})

	t.Run("second reconciliation ID for same attempt", func(t *testing.T) {
		events := append([]Event(nil), base...)
		started := validEvent(EventReconciliationStarted)
		started.AttemptID = "attempt-1"
		started.ReconciliationID = "recon-1"
		started.DecisionRef = "authority"
		started.AdapterContractVersion = "adapter-v1"
		started.ProviderRef = "provider-1"
		started.ExpectedAggregateVersion = 1
		started.FencingGeneration = 4
		events = appendLifecycleEvent(events, started)
		second := started
		second.ReconciliationID = "recon-2"
		second.DecisionRef = "authority-2"
		events = appendLifecycleEvent(events, second)
		if err := ValidateLifecycle(events, "act-1"); err == nil {
			t.Fatal("a second reconciliation ID for one attempt must be rejected")
		}
	})
}

func TestValidateLifecycleAllowsInconclusiveReconciliationToContinue(t *testing.T) {
	events := reconciliationLifecycle(t)[:7]
	inconclusive := validEvent(EventReconciliationInconclusive)
	inconclusive.AttemptID = "attempt-1"
	inconclusive.ReconciliationID = "recon-1"
	inconclusive.DecisionRef = "reconciliation-authority"
	inconclusive.AdapterContractVersion = "adapter-v1"
	inconclusive.ProviderRef = "provider-1"
	inconclusive.ExpectedAggregateVersion = 1
	inconclusive.FencingGeneration = 4
	inconclusive.ReasonRef = "not-yet-conclusive"
	events = appendLifecycleEvent(events, inconclusive)

	observation := validEvent(EventReconciliationObservationRecorded)
	observation.AttemptID = "attempt-1"
	observation.ReconciliationID = "recon-1"
	observation.DecisionRef = "reconciliation-authority"
	observation.AdapterContractVersion = "adapter-v1"
	observation.ProviderRef = "provider-1"
	observation.ExpectedAggregateVersion = 1
	observation.FencingGeneration = 4
	observation.ObservationRef = "recon-observation-after-inconclusive"
	events = appendLifecycleEvent(events, observation)
	if err := ValidateLifecycle(events, "act-1"); err != nil {
		t.Fatalf("inconclusive reconciliation must remain open for further evidence: %v", err)
	}
}


func TestValidateLifecycleRejectsInconclusiveAfterEvidenceValidation(t *testing.T) {
	events := reconciliationLifecycle(t)[:9]
	inconclusive := validEvent(EventReconciliationInconclusive)
	inconclusive.AttemptID = "attempt-1"
	inconclusive.ReconciliationID = "recon-1"
	inconclusive.DecisionRef = "reconciliation-authority"
	inconclusive.AdapterContractVersion = "adapter-v1"
	inconclusive.ProviderRef = "provider-1"
	inconclusive.ExpectedAggregateVersion = 1
	inconclusive.FencingGeneration = 4
	inconclusive.ReasonRef = "late-inconclusive"
	events = appendLifecycleEvent(events, inconclusive)
	if err := ValidateLifecycle(events, "act-1"); err == nil {
		t.Fatal("inconclusive event after evidence validation must be rejected")
	}
}
