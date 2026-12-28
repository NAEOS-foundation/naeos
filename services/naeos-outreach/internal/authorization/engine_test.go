// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package authorization

import (
	"testing"

	"github.com/NAEOS-foundation/naeos/services/naeos-outreach/internal/identitycontract"
)

func testEngine(t *testing.T) Engine {
	t.Helper()
	registry, err := NewRegistry([]Capability{
		{Name: "outreach.prospect.read", Scope: ScopeOrganization},
		{Name: "outreach.campaign.draft", Scope: ScopeWorkspace},
	})
	if err != nil {
		t.Fatal(err)
	}
	return NewEngine(registry)
}

func validRequest() Request {
	return Request{
		Principal:      identitycontract.Principal{Issuer: "https://id.example", Subject: "user-1"},
		OrganizationID: "org-1",
		Capability:     "outreach.prospect.read",
		Membership: Membership{
			Active:              true,
			OrganizationID:      "org-1",
			GrantedCapabilities: []string{"outreach.prospect.read"},
		},
	}
}

func TestEvaluateAllowValidOrganizationCapability(t *testing.T) {
	got := testEngine(t).Evaluate(validRequest())
	if got.Decision != DecisionAllow || got.Reason != ReasonAllowed {
		t.Fatalf("Evaluate() = %+v, want allow", got)
	}
}

func TestEvaluateDenyCases(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Request)
		want   Reason
	}{
		{"missing issuer", func(r *Request) { r.Principal.Issuer = "" }, ReasonInvalidPrincipal},
		{"missing subject", func(r *Request) { r.Principal.Subject = "" }, ReasonInvalidPrincipal},
		{"inactive membership", func(r *Request) { r.Membership.Active = false }, ReasonInactiveMembership},
		{"tenant mismatch", func(r *Request) { r.OrganizationID = "org-other" }, ReasonTenantMismatch},
		{"unknown capability", func(r *Request) { r.Capability = "outreach.unknown" }, ReasonUnknownCapability},
		{"not granted", func(r *Request) { r.Membership.GrantedCapabilities = nil }, ReasonCapabilityNotGrant},
		{"explicit deny overrides grant", func(r *Request) { r.Membership.DeniedCapabilities = []string{"outreach.prospect.read"} }, ReasonExplicitDeny},
		{"organization cap on workspace request", func(r *Request) { r.WorkspaceID = "ws-1" }, ReasonScopeMismatch},
		{"workspace cap at org scope", func(r *Request) { r.Capability = "outreach.campaign.draft" }, ReasonScopeMismatch},
		{"workspace membership cannot access org scope", func(r *Request) { r.Membership.WorkspaceID = "ws-1" }, ReasonTenantMismatch},
		{"workspace membership cannot access other workspace", func(r *Request) {
			r.WorkspaceID = "ws-2"
			r.Membership.WorkspaceID = "ws-1"
		}, ReasonTenantMismatch},
		{"blank org", func(r *Request) { r.OrganizationID = " " }, ReasonInvalidContext},
		{"blank capability", func(r *Request) { r.Capability = " " }, ReasonInvalidContext},
		{"capability whitespace", func(r *Request) { r.Capability = " outreach.prospect.read" }, ReasonInvalidContext},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validRequest()
			tc.mutate(&req)
			got := testEngine(t).Evaluate(req)
			if got.Decision != DecisionDeny || got.Reason != tc.want {
				t.Fatalf("Evaluate() = %+v, want deny reason %q", got, tc.want)
			}
		})
	}
}

func TestEvaluateWorkspaceMembershipAndGrant(t *testing.T) {
	req := validRequest()
	req.WorkspaceID = "ws-1"
	req.Capability = "outreach.campaign.draft"
	req.Membership.WorkspaceID = "ws-1"
	req.Membership.GrantedCapabilities = []string{"outreach.campaign.draft"}
	got := testEngine(t).Evaluate(req)
	if got.Decision != DecisionAllow {
		t.Fatalf("Evaluate() = %+v, want allow", got)
	}
}

func TestRegistryRejectsInvalidAndDuplicateCapabilities(t *testing.T) {
	cases := [][]Capability{
		{{Name: " ", Scope: ScopeOrganization}},
		{{Name: "cap", Scope: "invalid"}},
		{{Name: "cap", Scope: ScopeOrganization}, {Name: "cap", Scope: ScopeWorkspace}},
	}
	for i, caps := range cases {
		if _, err := NewRegistry(caps); err == nil {
			t.Fatalf("case %d: expected registry error", i)
		}
	}
}

func TestRegistryRejectsNameWhitespace(t *testing.T) {
	if _, err := NewRegistry([]Capability{{Name: " cap", Scope: ScopeOrganization}}); err == nil {
		t.Fatal("expected whitespace validation error")
	}
}
