// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"net/http"
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

func TestProductionAuthorizationRequiresDecisionWriteScopeBeforeGateway(t *testing.T) {
	for _, scopes := range [][]string{nil, {"naeos:control-plane:decision:read"}, {"naeos:execution:reconcile"}} {
		runtime, req := productionAuthorizationHandlerFixture(t, &api.JWTClaims{Issuer: "https://issuer.example", Sub: "subject-123", Scopes: scopes}, nil)
		response := sendProductionAuthorizationRequest(runtime.ProductionHandler(), "valid", req)
		if response.Code != http.StatusForbidden {
			t.Fatalf("scopes %v: status = %d, want 403; body=%s", scopes, response.Code, response.Body.String())
		}
		ledger, ok := runtime.gateway.Ledger.(*repositoryGatewayTestLedger)
		if !ok {
			t.Fatalf("ledger type = %T; want repositoryGatewayTestLedger", runtime.gateway.Ledger)
		}
		events, err := ledger.LoadVerified(t.Context())
		if err != nil {
			t.Fatalf("LoadVerified: %v", err)
		}
		if len(events) != 0 {
			t.Fatalf("denied request wrote %d ledger events; want zero", len(events))
		}
	}
}

func TestProductionAuthorizationAcceptsDecisionWriteScopeInScopeString(t *testing.T) {
	runtime, req := productionAuthorizationHandlerFixture(t, &api.JWTClaims{
		Issuer: "https://issuer.example", Sub: "subject-123", Scope: "profile naeos:control-plane:decision:write",
	}, nil)
	response := sendProductionAuthorizationRequest(runtime.ProductionHandler(), "valid", req)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
}
