// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OperatorEntitlementReader resolves an entitlement from the authoritative
// persistence layer. The returned value is only an initial check; the final
// reconciliation repository must lock and revalidate it again at mutation time.
type OperatorEntitlementReader interface {
	GetOperatorEntitlement(context.Context, string) (OperatorEntitlement, error)
}

// ReconciliationIntentWriter must durably commit an immutable pre-audit intent
// before returning success. It must not update or replace an existing intent.
type ReconciliationIntentWriter interface {
	AppendReconciliationIntent(context.Context, ReconciliationIntent) (int64, error)
}

// AuthorizedExecutionReconciler is the final mutation boundary. Its
// implementation must, in one database transaction, re-read and lock the
// entitlement, verify its exact version/principal/tenant/action/attempt and
// active validity, verify the committed pre-audit intent, and only then append
// the reconciliation event. It must not call a provider or dispatch work.
type AuthorizedExecutionReconciler interface {
	ReconcileExecutionWithIntent(
		context.Context,
		ReconciliationIntent,
		ExecutionOutcome,
		string,
		time.Time,
	) (LedgerEvent, int64, error)
}

// OperatorReconciliationRequest contains a canonical principal already
// produced by the trusted identity adapter. It contains no raw bearer token,
// caller-supplied entitlement object, or provider credential.
type OperatorReconciliationRequest struct {
	Principal      CanonicalPrincipalKey
	EntitlementID  string
	DecisionID     string
	Binding        ReconciliationAuthorityBinding
	Outcome        ExecutionOutcome
	Rationale      string
	EvidenceRef    string
	EvidenceSHA256 string
	CorrelationID  string
	CausationID    string
}

// OperatorReconciliationService enforces the two-commit protocol:
// (1) durably append pre-audit intent; (2) atomically revalidate authority and
// append the reconciliation event. A failure in step (1) prevents step (2).
// A failure in step (2) leaves the pre-audit record intact and performs no
// provider side effect. This service is deliberately not wired to HTTP routes.
type OperatorReconciliationService struct {
	Entitlements OperatorEntitlementReader
	Intents      ReconciliationIntentWriter
	Reconciler   AuthorizedExecutionReconciler
	Now          func() time.Time
}

func (s *OperatorReconciliationService) Reconcile(
	ctx context.Context,
	request OperatorReconciliationRequest,
) (LedgerEvent, int64, error) {
	if ctx == nil {
		return LedgerEvent{}, 0, ErrRepositoryUnavailable
	}
	if err := ctx.Err(); err != nil {
		return LedgerEvent{}, 0, err
	}
	if s == nil || s.Entitlements == nil || s.Intents == nil || s.Reconciler == nil {
		return LedgerEvent{}, 0, ErrRepositoryUnavailable
	}
	if request.Outcome != ExecutionOutcomeCommitted && request.Outcome != ExecutionOutcomeNotCommitted {
		return LedgerEvent{}, 0, fmt.Errorf("%w: unsupported reconciliation outcome", ErrReconciliationIntentInvalid)
	}
	if strings.TrimSpace(request.EntitlementID) == "" {
		return LedgerEvent{}, 0, ErrOperatorAuthorityInvalid
	}
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now().UTC()
	}
	if now.IsZero() {
		return LedgerEvent{}, 0, ErrOperatorAuthorityInvalid
	}

	entitlement, err := s.Entitlements.GetOperatorEntitlement(ctx, request.EntitlementID)
	if err != nil {
		return LedgerEvent{}, 0, err
	}
	if entitlement.ID != request.EntitlementID {
		return LedgerEvent{}, 0, fmt.Errorf("%w: entitlement lookup returned a different identifier", ErrOperatorAuthorityInvalid)
	}
	if err := ValidateOperatorEntitlement(request.Principal, entitlement, request.Binding, now, entitlement.Version); err != nil {
		return LedgerEvent{}, 0, err
	}

	intent := ReconciliationIntent{
		ID:                 controlPlaneID("INTENT"),
		Principal:          request.Principal,
		EntitlementID:      entitlement.ID,
		EntitlementVersion: entitlement.Version,
		DecisionID:         request.DecisionID,
		Binding:            request.Binding,
		Rationale:          request.Rationale,
		EvidenceRef:        request.EvidenceRef,
		EvidenceSHA256:     request.EvidenceSHA256,
		CreatedAt:          now,
		CorrelationID:      request.CorrelationID,
		CausationID:        request.CausationID,
	}
	validationContext := ReconciliationIntentValidationContext{
		ServerCreatedAt:    now,
		Principal:          request.Principal,
		EntitlementID:      entitlement.ID,
		EntitlementVersion: entitlement.Version,
		DecisionID:         request.DecisionID,
		Binding:            request.Binding,
		EvidenceRef:        request.EvidenceRef,
		EvidenceSHA256:     request.EvidenceSHA256,
	}
	if err := ValidateReconciliationIntent(intent, validationContext); err != nil {
		return LedgerEvent{}, 0, err
	}

	// This call must return only after the immutable pre-audit record is durable.
	preAuditSequence, err := s.Intents.AppendReconciliationIntent(ctx, intent)
	if err != nil {
		return LedgerEvent{}, 0, err
	}
	if preAuditSequence < 1 {
		return LedgerEvent{}, 0, fmt.Errorf("%w: pre-audit writer returned an invalid sequence", ErrRepositoryIntegrity)
	}

	// No retries or redispatch are performed here. The repository owns the final
	// transaction, including entitlement revalidation and single-use reconciliation.
	event, sequence, err := s.Reconciler.ReconcileExecutionWithIntent(
		ctx, intent, request.Outcome, request.EvidenceRef, now,
	)
	if err != nil {
		return LedgerEvent{}, 0, err
	}
	if sequence < 1 || event.ID == "" || event.EventType != "EXECUTION_RECONCILED" {
		return LedgerEvent{}, 0, errors.Join(ErrRepositoryIntegrity, errors.New("final reconciliation returned invalid committed evidence"))
	}
	return cloneLedgerEvent(event), sequence, nil
}
