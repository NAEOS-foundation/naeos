// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package authzboundary adapts trusted identity and membership resolution to the
// deterministic authorization engine. It never executes an action itself.
package authzboundary

import (
	"context"
	"net/http"
	"strings"

	"github.com/NAEOS-foundation/naeos/services/naeos-outreach/internal/authorization"
	"github.com/NAEOS-foundation/naeos/services/naeos-outreach/internal/identitycontract"
)

type MembershipResolver interface {
	ResolveMembership(context.Context, identitycontract.Principal, string, string) (authorization.Membership, error)
}

type RoutePolicy struct {
	OrganizationID string
	WorkspaceID    string
	Capability     string
}

type decisionContextKey struct{}

func DecisionFromContext(ctx context.Context) (authorization.Result, bool) {
	result, ok := ctx.Value(decisionContextKey{}).(authorization.Result)
	return result, ok
}

// RequireAuthorization fails closed if identity, resolver, or authorization
// inputs cannot be established. RoutePolicy must be server-defined, not derived
// from untrusted caller-supplied authorization headers or role claims.
func RequireAuthorization(engine authorization.Engine, resolver MembershipResolver, policy RoutePolicy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok || principal.Validate() != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if resolver == nil || next == nil || strings.TrimSpace(policy.OrganizationID) == "" || policy.OrganizationID != strings.TrimSpace(policy.OrganizationID) || strings.TrimSpace(policy.Capability) == "" || policy.Capability != strings.TrimSpace(policy.Capability) || (policy.WorkspaceID != "" && policy.WorkspaceID != strings.TrimSpace(policy.WorkspaceID)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		membership, err := resolver.ResolveMembership(r.Context(), principal, policy.OrganizationID, policy.WorkspaceID)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		result := engine.Evaluate(authorization.Request{
			Principal:      principal,
			OrganizationID: policy.OrganizationID,
			WorkspaceID:    policy.WorkspaceID,
			Capability:     policy.Capability,
			Membership:     membership,
		})
		if result.Decision != authorization.DecisionAllow {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), decisionContextKey{}, result)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Principal is set only by the trusted identity adapter after credential
// verification. The middleware does not parse or trust caller-provided claims.
type principalContextKey struct{}

func WithPrincipal(ctx context.Context, principal identitycontract.Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (identitycontract.Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(identitycontract.Principal)
	if !ok || principal.Validate() != nil {
		return identitycontract.Principal{}, false
	}
	return principal, true
}
