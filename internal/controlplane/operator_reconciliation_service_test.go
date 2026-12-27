// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type operatorEntitlementReaderStub struct {
	entitlement OperatorEntitlement
	err         error
	calls       int
}

func (s *operatorEntitlementReaderStub) GetOperatorEntitlement(_ context.Context, id string) (OperatorEntitlement, error) {
	s.calls++
	if s.err != nil {
		return OperatorEntitlement{}, s.err
	}
	if id != s.entitlement.ID {
		return OperatorEntitlement{}, ErrRepositoryNotFound
	}
	return s.entitlement, nil
}

type reconciliationIntentWriterStub struct {
	sequence int64
	err      error
	intent   ReconciliationIntent
	calls    int
	order    *[]string
}

func (s *reconciliationIntentWriterStub) AppendReconciliationIntent(_ context.Context, intent ReconciliationIntent) (int64, error) {
	s.calls++
	s.intent = intent
	if s.order != nil {
		*s.order = append(*s.order, "pre-audit")
	}
	return s.sequence, s.err
}

type authorizedExecutionReconcilerStub struct {
	event    LedgerEvent
	sequence int64
	err      error
	intent   ReconciliationIntent
	calls    int
	order    *[]string
}

func (s *authorizedExecutionReconcilerStub) ReconcileExecutionWithIntent(
	_ context.Context,
	intent ReconciliationIntent,
	_ ExecutionOutcome,
	_ string,
	_ time.Time,
) (LedgerEvent, int64, error) {
	s.calls++
	s.intent = intent
	if s.order != nil {
		*s.order = append(*s.order, "final-revalidation-and-reconcile")
	}
	return s.event, s.sequence, s.err
}

func validOperatorReconciliationRequest() OperatorReconciliationRequest {
	return OperatorReconciliationRequest{
		Principal:      f09Principal(),
		EntitlementID:  "entitlement-1",
		DecisionID:     "decision-1",
		Binding:        f09Binding(),
		Outcome:        ExecutionOutcomeCommitted,
		Rationale:      "Authoritative evidence confirms the provider outcome.",
		EvidenceRef:    "evidence://immutable/record-1",
		EvidenceSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		CorrelationID:  "correlation-1",
		CausationID:    "cause-1",
	}
}

func TestOperatorReconciliationServiceCommitsPreAuditBeforeFinalBoundary(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	order := []string{}
	entitlements := &operatorEntitlementReaderStub{entitlement: f09Entitlement(now)}
	intents := &reconciliationIntentWriterStub{sequence: 17, order: &order}
	reconciler := &authorizedExecutionReconcilerStub{
		event:    LedgerEvent{ID: "reconciled-1", EventType: "EXECUTION_RECONCILED"},
		sequence: 18,
		order:    &order,
	}
	service := &OperatorReconciliationService{
		Entitlements: entitlements, Intents: intents, Reconciler: reconciler,
		Now:          func() time.Time { return now },
	}

	event, sequence, err := service.Reconcile(context.Background(), validOperatorReconciliationRequest())
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if event.ID != "reconciled-1" || sequence != 18 {
		t.Fatalf("Reconcile() = (%+v, %d), want committed reconciliation", event, sequence)
	}
	if !reflect.DeepEqual(order, []string{"pre-audit", "final-revalidation-and-reconcile"}) {
		t.Fatalf("operation order = %v; pre-audit must commit before final boundary", order)
	}
	if intents.calls != 1 || reconciler.calls != 1 {
		t.Fatalf("calls: pre-audit=%d final=%d; want exactly one each", intents.calls, reconciler.calls)
	}
	if intents.intent.ID == "" || intents.intent.EntitlementVersion != f09Entitlement(now).Version {
		t.Fatalf("pre-audit intent missing generated ID or entitlement version: %+v", intents.intent)
	}
	if !reflect.DeepEqual(intents.intent, reconciler.intent) {
		t.Fatal("final boundary did not receive the exact durable pre-audit intent")
	}
}

func TestOperatorReconciliationServiceDoesNotReachMutationWhenPreAuditFails(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	auditFailure := errors.New("audit store unavailable")
	intents := &reconciliationIntentWriterStub{err: auditFailure}
	reconciler := &authorizedExecutionReconcilerStub{
		event: LedgerEvent{ID: "must-not-exist", EventType: "EXECUTION_RECONCILED"}, sequence: 1,
	}
	service := &OperatorReconciliationService{
		Entitlements: &operatorEntitlementReaderStub{entitlement: f09Entitlement(now)},
		Intents:      intents, Reconciler: reconciler, Now:          func() time.Time { return now },
	}

	_, _, err := service.Reconcile(context.Background(), validOperatorReconciliationRequest())
	if !errors.Is(err, auditFailure) {
		t.Fatalf("Reconcile() error = %v; want audit failure", err)
	}
	if reconciler.calls != 0 {
		t.Fatalf("final mutation boundary called %d times after pre-audit failure", reconciler.calls)
	}
}

func TestOperatorReconciliationServiceLeavesPreAuditWhenFinalBoundaryRejects(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	finalFailure := ErrRepositoryConflict
	intents := &reconciliationIntentWriterStub{sequence: 17}
	reconciler := &authorizedExecutionReconcilerStub{err: finalFailure}
	service := &OperatorReconciliationService{
		Entitlements: &operatorEntitlementReaderStub{entitlement: f09Entitlement(now)},
		Intents:      intents, Reconciler: reconciler, Now:          func() time.Time { return now },
	}

	_, _, err := service.Reconcile(context.Background(), validOperatorReconciliationRequest())
	if !errors.Is(err, finalFailure) {
		t.Fatalf("Reconcile() error = %v; want final-boundary rejection", err)
	}
	if intents.calls != 1 || reconciler.calls != 1 {
		t.Fatalf("calls: pre-audit=%d final=%d; want durable pre-audit and one final attempt", intents.calls, reconciler.calls)
	}
}

func TestOperatorReconciliationServiceFailsClosedBeforePreAudit(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	tests := map[string]func(*OperatorReconciliationRequest, *OperatorEntitlementReaderStub){
		"wrong principal": func(request *OperatorReconciliationRequest, _ *OperatorEntitlementReaderStub) {
			request.Principal.SubjectID = "different-human"
		},
		"wrong attempt": func(request *OperatorReconciliationRequest, _ *OperatorEntitlementReaderStub) {
			request.Binding.AttemptID = "different-attempt"
		},
		"unsupported outcome": func(request *OperatorReconciliationRequest, _ *OperatorEntitlementReaderStub) {
			request.Outcome = ExecutionOutcome("UNKNOWN")
		},
		"expired entitlement": func(_ *OperatorReconciliationRequest, reader *OperatorEntitlementReaderStub) {
			reader.entitlement.ExpiresAt = now
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			request := validOperatorReconciliationRequest()
			reader := &operatorEntitlementReaderStub{entitlement: f09Entitlement(now)}
			mutate(&request, reader)
			intents := &reconciliationIntentWriterStub{sequence: 1}
			reconciler := &authorizedExecutionReconcilerStub{event: LedgerEvent{ID: "x", EventType: "EXECUTION_RECONCILED"}, sequence: 1}
			service := &OperatorReconciliationService{
				Entitlements: reader, Intents: intents, Reconciler: reconciler,
				Now:          func() time.Time { return now },
			}
			if _, _, err := service.Reconcile(context.Background(), request); err == nil {
				t.Fatal("expected fail-closed rejection")
			}
			if intents.calls != 0 || reconciler.calls != 0 {
				t.Fatalf("invalid request reached persistence: pre-audit=%d final=%d", intents.calls, reconciler.calls)
			}
		})
	}
}

func TestOperatorReconciliationServiceRejectsInvalidStoreResults(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		auditSequence int64
		finalSequence int64
		finalEvent    LedgerEvent
	}{
		{name: "zero pre-audit sequence", auditSequence: 0, finalSequence: 1, finalEvent: LedgerEvent{ID: "x", EventType: "EXECUTION_RECONCILED"}},
		{name: "zero final sequence", auditSequence: 1, finalSequence: 0, finalEvent: LedgerEvent{ID: "x", EventType: "EXECUTION_RECONCILED"}},
		{name: "wrong final event type", auditSequence: 1, finalSequence: 2, finalEvent: LedgerEvent{ID: "x", EventType: "EXECUTION_UNKNOWN"}},
		{name: "missing final event ID", auditSequence: 1, finalSequence: 2, finalEvent: LedgerEvent{EventType: "EXECUTION_RECONCILED"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &OperatorReconciliationService{
				Entitlements: &operatorEntitlementReaderStub{entitlement: f09Entitlement(now)},
				Intents:      &reconciliationIntentWriterStub{sequence: test.auditSequence},
				Reconciler:   &authorizedExecutionReconcilerStub{event: test.finalEvent, sequence: test.finalSequence},
				Now:          func() time.Time { return now },
			}
			if _, _, err := service.Reconcile(context.Background(), validOperatorReconciliationRequest()); !errors.Is(err, ErrRepositoryIntegrity) {
				t.Fatalf("Reconcile() error = %v; want ErrRepositoryIntegrity", err)
			}
		})
	}
}
