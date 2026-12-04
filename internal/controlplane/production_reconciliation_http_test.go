// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProductionReconciliationIsDisabledUntilPersistedOperatorAuthorizationExists(t *testing.T) {
	runtime := &ProductionRuntime{}
	request := httptest.NewRequest(http.MethodPost,
		"/api/control-plane/executions/exec-1/reconcile", nil)
	request.SetPathValue("executionID", "exec-1")
	response := httptest.NewRecorder()

	runtime.ProductionHandler().ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s; want %d while persisted operator authorization is unavailable",
			response.Code, response.Body.String(), http.StatusServiceUnavailable)
	}
}
