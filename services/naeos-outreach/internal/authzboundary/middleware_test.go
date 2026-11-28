// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package authzboundary

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NAEOS-foundation/naeos/services/naeos-outreach/internal/authorization"
	"github.com/NAEOS-foundation/naeos/services/naeos-outreach/internal/identitycontract"
)

type resolverStub struct {
	membership authorization.Membership
	err error
	calls int
	principal identitycontract.Principal
	orgID string
	workspaceID string
}

func (s *resolverStub) ResolveMembership(_ context.Context, principal identitycontract.Principal, orgID, workspaceID string) (authorization.Membership, error) {
	s.calls++
	s.principal = principal
	s.orgID = orgID
	s.workspaceID = workspaceID
	return s.membership, s.err
}

func testEngine(t *testing.T) authorization.Engine {
	t.Helper()
	registry, err := authorization.NewRegistry([]authorization.Capability{{Name: "outreach.read", Scope: authorization.ScopeOrganization}})
	if err != nil {
		t.Fatal(err)
	}
	return authorization.NewEngine(registry)
}

func testPrincipalContext() context.Context {
	return WithPrincipal(context.Background(), identitycontract.Principal{Issuer: "https://issuer.example", Subject: "user-123"})
}

func testMembership() authorization.Membership {
	return authorization.Membership{Active: true, OrganizationID: "org-1", GrantedCapabilities: []string{"outreach.read"}}
}

func TestRequireAuthorizationAllowsAndPassesDecisionContext(t *testing.T) {
	resolver := &resolverStub{membership: testMembership()}
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		result, ok := DecisionFromContext(r.Context())
		if !ok || result.Decision != authorization.DecisionAllow || result.Reason != authorization.ReasonAllowed {
			t.Errorf("expected allow decision context, got %+v (present=%v)", result, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: "org-1", Capability: "outreach.read"}, next)
	req := httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !called || resolver.calls != 1 {
		t.Fatalf("status=%d called=%v resolver_calls=%d", rec.Code, called, resolver.calls)
	}
}

func TestRequireAuthorizationMissingPrincipalDoesNotCallResolverOrHandler(t *testing.T) {
	resolver := &resolverStub{membership: testMembership()}
	called := false
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: "org-1", Capability: "outreach.read"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil))
	if rec.Code != http.StatusUnauthorized || called || resolver.calls != 0 {
		t.Fatalf("status=%d called=%v resolver_calls=%d", rec.Code, called, resolver.calls)
	}
}

func TestRequireAuthorizationResolverFailureDeniesAndSkipsHandler(t *testing.T) {
	resolver := &resolverStub{err: errors.New("resolver unavailable")}
	called := false
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: "org-1", Capability: "outreach.read"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext()))
	if rec.Code != http.StatusForbidden || called || resolver.calls != 1 {
		t.Fatalf("status=%d called=%v resolver_calls=%d", rec.Code, called, resolver.calls)
	}
}

func TestRequireAuthorizationExplicitDenyOverridesGrant(t *testing.T) {
	membership := testMembership()
	membership.DeniedCapabilities = []string{"outreach.read"}
	resolver := &resolverStub{membership: membership}
	called := false
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: "org-1", Capability: "outreach.read"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext()))
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("status=%d called=%v", rec.Code, called)
	}
}

func TestRequireAuthorizationTenantMismatchSkipsHandler(t *testing.T) {
	membership := testMembership()
	membership.OrganizationID = "org-other"
	resolver := &resolverStub{membership: membership}
	called := false
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: "org-1", Capability: "outreach.read"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext()))
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("status=%d called=%v", rec.Code, called)
	}
}

func TestRequireAuthorizationInvalidPolicyFailsClosed(t *testing.T) {
	resolver := &resolverStub{membership: testMembership()}
	called := false
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{Capability: "outreach.read"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext()))
	if rec.Code != http.StatusForbidden || called || resolver.calls != 0 {
		t.Fatalf("status=%d called=%v resolver_calls=%d", rec.Code, called, resolver.calls)
	}
}

func TestRequireAuthorizationWhitespacePolicyFailsBeforeResolver(t *testing.T) {
	resolver := &resolverStub{membership: testMembership()}
	called := false
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: " org-1 ", Capability: "outreach.read"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext()))
	if rec.Code != http.StatusForbidden || called || resolver.calls != 0 {
		t.Fatalf("status=%d called=%v resolver_calls=%d", rec.Code, called, resolver.calls)
	}
}

func TestRequireAuthorizationNilHandlerFailsClosed(t *testing.T) {
	resolver := &resolverStub{membership: testMembership()}
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: "org-1", Capability: "outreach.read"}, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext()))
	if rec.Code != http.StatusForbidden || resolver.calls != 0 {
		t.Fatalf("status=%d resolver_calls=%d", rec.Code, resolver.calls)
	}
}

func TestRequireAuthorizationPassesTrustedPrincipalAndServerScopeToResolver(t *testing.T) {
	resolver := &resolverStub{membership: testMembership()}
	handler := RequireAuthorization(testEngine(t), resolver, RoutePolicy{OrganizationID: "org-1", WorkspaceID: "ws-7", Capability: "outreach.read"}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(testPrincipalContext()))
	if rec.Code != http.StatusForbidden {
		// The capability registry used by this test is organization-scoped; a workspace
		// context intentionally fails scope validation. We still verify resolver inputs.
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected scope mismatch denial, status=%d", rec.Code)
		}
	}
	if resolver.calls != 1 || resolver.orgID != "org-1" || resolver.workspaceID != "ws-7" || resolver.principal.Issuer != "https://issuer.example" || resolver.principal.Subject != "user-123" {
		t.Fatalf("resolver received unexpected identity/context: %+v", resolver)
	}
}
