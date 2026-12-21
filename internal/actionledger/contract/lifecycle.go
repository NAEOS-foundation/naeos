// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package contract

// ValidateLifecycle validates the ordered v2 lifecycle for one action. It
// checks structural transitions only; it does not authenticate evidence,
// authorize actors, prove durable integrity, or enforce distributed fencing.
func ValidateLifecycle(events []Event, action ActionID) error {
	if action == "" {
		return NewError(CodeConflict, "action ID is required", nil)
	}

	type attemptState struct {
		reserved, revalidated, dispatched bool
		outcomeObserved, outcomeAccepted  bool
		adapter                           AdapterContractVersion
		provider                          string
		fence                             uint64
	}
	type reconciliationState struct {
		attempt                                                AttemptID
		started, evidenceValidated, resolved, operatorResolved bool
		observations                                           map[ObservationRef]struct{}
	}
	attempts := make(map[AttemptID]*attemptState)
	reconciliations := make(map[ReconciliationID]*reconciliationState)
	seenEvents := make(map[EventID]struct{}, len(events))

	var expected uint64 = 1
	var proposed, authorized, denied bool
	var scopeEstablished bool
	var tenant TenantID
	var principal Principal
	var intent IntentDigest
	for _, event := range events {
		if err := event.Validate(); err != nil {
			return NewError(CodeIntegrityFailure, "invalid event in lifecycle stream", err)
		}
		if event.ActionID != action {
			return NewError(CodeIntegrityFailure, "lifecycle stream contains a different action", nil)
		}
		if !scopeEstablished {
			tenant, principal, intent = event.TenantID, event.Principal, event.IntentDigest
			scopeEstablished = true
		} else if event.TenantID != tenant || !event.Principal.SameIdentity(principal) || event.IntentDigest != intent {
			return NewError(CodeIntegrityFailure, "lifecycle stream changes tenant, principal, or immutable intent binding", nil)
		}
		if _, exists := seenEvents[event.ID]; exists {
			return NewError(CodeIntegrityFailure, "duplicate event ID in lifecycle stream", nil)
		}
		seenEvents[event.ID] = struct{}{}
		if event.Sequence != expected {
			return NewError(CodeIntegrityFailure, "lifecycle sequence is not contiguous and ordered", nil)
		}
		expected++

		switch event.Type {
		case EventActionProposed:
			if proposed || authorized || denied || event.Sequence != 1 {
				return NewError(CodeIntegrityFailure, "action proposal must occur exactly once at sequence one", nil)
			}
			proposed = true
			continue
		case EventActionAuthorized:
			if !proposed || authorized || denied {
				return NewError(CodeUnauthorized, "authorization must follow one proposal and precede denial", nil)
			}
			authorized = true
			continue
		case EventActionDenied:
			if !proposed || authorized || denied {
				return NewError(CodeIntegrityFailure, "denial must be the sole terminal policy decision before dispatch", nil)
			}
			denied = true
			continue
		}

		if !proposed || denied {
			return NewError(CodeUnauthorized, "attempt or reconciliation event requires a proposed, non-denied action", nil)
		}
		if event.AttemptID == "" {
			return NewError(CodeIntegrityFailure, "attempt-scoped lifecycle event requires an attempt ID", nil)
		}
		state := attempts[event.AttemptID]
		if state == nil {
			if len(attempts) != 0 {
				return NewError(CodeConflict, "a second attempt requires a separately ratified retry event, which is not in this v2 event vocabulary", nil)
			}
			state = &attemptState{}
			attempts[event.AttemptID] = state
		}

		switch event.Type {
		case EventAttemptReserved:
			if !authorized || state.reserved || state.revalidated || state.dispatched {
				return NewError(CodeConflict, "attempt reservation requires authorization and must occur once", nil)
			}
			state.reserved = true
			state.adapter, state.provider, state.fence = event.AdapterContractVersion, event.ProviderRef, event.FencingGeneration

		case EventFinalAuthorizationRevalidated:
			if !state.reserved || state.revalidated || state.dispatched ||
				state.adapter != event.AdapterContractVersion || state.provider != event.ProviderRef ||
				state.fence != event.FencingGeneration {
				return NewError(CodeConflict, "final revalidation requires the matching reservation and fence", nil)
			}
			state.revalidated = true

		case EventDispatchBoundaryCommitted:
			if !state.reserved || !state.revalidated || state.dispatched ||
				state.adapter != event.AdapterContractVersion || state.provider != event.ProviderRef ||
				state.fence != event.FencingGeneration {
				return NewError(CodeConflict, "dispatch boundary requires one matching reservation and revalidation", nil)
			}
			state.dispatched = true

		case EventAttemptOutcomeObserved:
			if !state.dispatched || state.outcomeObserved || state.outcomeAccepted {
				return NewError(CodeConflict, "attempt outcome observation requires dispatch and may occur only once", nil)
			}
			state.outcomeObserved = true

		case EventAttemptOutcomeAccepted:
			if !state.outcomeObserved || state.outcomeAccepted {
				return NewError(CodeConflict, "attempt outcome acceptance requires one prior observation", nil)
			}
			state.outcomeAccepted = true

		case EventReconciliationStarted:
			if !state.outcomeObserved {
				return NewError(CodeConflict, "reconciliation requires a prior observed attempt outcome", nil)
			}
			recon := reconciliations[event.ReconciliationID]
			if recon != nil {
				return NewError(CodeConflict, "reconciliation ID may be started only once", nil)
			}
			reconciliations[event.ReconciliationID] = &reconciliationState{
				attempt: event.AttemptID, started: true,
				observations: make(map[ObservationRef]struct{}),
			}

		case EventReconciliationObservationRecorded:
			recon := reconciliations[event.ReconciliationID]
			if recon == nil || !recon.started || recon.attempt != event.AttemptID ||
				recon.evidenceValidated || recon.resolved || recon.operatorResolved {
				return NewError(CodeConflict, "reconciliation observation requires an active matching reconciliation", nil)
			}
			if _, exists := recon.observations[event.ObservationRef]; exists {
				return NewError(CodeIntegrityFailure, "duplicate reconciliation observation reference", nil)
			}
			recon.observations[event.ObservationRef] = struct{}{}

		case EventReconciliationEvidenceValidated:
			recon := reconciliations[event.ReconciliationID]
			if recon == nil || !recon.started || recon.attempt != event.AttemptID ||
				len(recon.observations) == 0 || recon.evidenceValidated ||
				recon.resolved || recon.operatorResolved {
				return NewError(CodeConflict, "validated evidence requires a prior observation in an active reconciliation", nil)
			}
			if _, exists := recon.observations[event.ObservationRef]; !exists {
				return NewError(CodeIntegrityFailure, "validated evidence must reference a recorded observation", nil)
			}
			recon.evidenceValidated = true

		case EventReconciliationInconclusive:
			recon := reconciliations[event.ReconciliationID]
			if recon == nil || !recon.started || recon.attempt != event.AttemptID ||
				recon.resolved || recon.operatorResolved {
				return NewError(CodeConflict, "inconclusive result requires an active matching reconciliation", nil)
			}

		case EventReconciliationResolved:
			recon := reconciliations[event.ReconciliationID]
			if recon == nil || !recon.started || recon.attempt != event.AttemptID ||
				!recon.evidenceValidated || recon.resolved || recon.operatorResolved {
				return NewError(CodeConflict, "resolution requires validated evidence and one active matching reconciliation", nil)
			}
			recon.resolved = true

		case EventOperatorResolutionRecorded:
			recon := reconciliations[event.ReconciliationID]
			if recon == nil || !recon.started || recon.attempt != event.AttemptID ||
				recon.resolved || recon.operatorResolved {
				return NewError(CodeConflict, "operator resolution requires one active matching reconciliation", nil)
			}
			recon.operatorResolved = true
		}
	}
	if !proposed {
		return NewError(CodeConflict, "lifecycle stream has no action proposal", nil)
	}
	return nil
}
