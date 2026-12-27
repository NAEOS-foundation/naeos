// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

type reconciliationTestIdentity struct {
	principal api.CanonicalPrincipal
	err       error
}

func (i reconciliationTestIdentity) ValidateAndResolvePrincipal(context.Context, string) (api.CanonicalPrincipal, error) {
	return i.principal, i.err
}

type reconciliationTestEvidenceVerifier struct {
	ref string
	err error
}

func (v reconciliationTestEvidenceVerifier) VerifyExecutionEvidence(context.Context, string, ExecutionOutcome, string) (string, error) {
	return v.ref, v.err
}

type reconciliationTestRepository struct {
	calls       int
	executionID string
	outcome     ExecutionOutcome
	evidenceRef string
	reconciler  string
	err         error
}

func (r *reconciliationTestRepository) ReconcileExecution(_ context.Context, executionID string, outcome ExecutionOutcome, evidenceRef, reconciler string, _ time.Time) (LedgerEvent, int64, error) {
	r.calls++
	r.executionID, r.outcome, r.evidenceRef, r.reconciler = executionID, outcome, evidenceRef, reconciler
	return LedgerEvent{ID: "event-reconciled", ExecutionID: executionID, EventType: "EXECUTION_RECONCILED"}, 42, r.err
}

func TestProductionHandlerDoesNotExposeExecutionReconciliation(t *testing.T) {
	repository := &reconciliationTestRepository{}
	runtime := &ProductionRuntime{
		identity:         reconciliationTestIdentity{principal: newProductionTestHumanPrincipal(t, "naeos:execution:reconcile")},
		reconciler:       repository,
		evidenceVerifier: reconciliationTestEvidenceVerifier{ref: "evidence://verified/1"},
	}

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/control-plane/executions/exec-1/reconcile",
		strings.NewReader(`{"outcome":"COMMITTED","evidence_ref":"evidence://submitted/1"}`),
	)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()

	runtime.ProductionHandler().ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s; want %d", response.Code, response.Body.String(), http.StatusNotFound)
	}
	if repository.calls != 0 {
		t.Fatalf("repository calls=%d; production router must not expose reconciliation", repository.calls)
	}
}
