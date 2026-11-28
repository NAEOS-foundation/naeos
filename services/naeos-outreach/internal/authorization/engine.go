// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package authorization provides deterministic, side-effect-free authorization
// decisions. Its inputs (membership and grants) must be resolved by trusted
// server-side services; this package does not authenticate or execute actions.
package authorization

import (
	"errors"
	"strings"

	"github.com/NAEOS-foundation/naeos/services/naeos-outreach/internal/identitycontract"
)

type Scope string

const (
	ScopeOrganization Scope = "organization"
	ScopeWorkspace    Scope = "workspace"
)

type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionDeny  Decision = "deny"
)

type Reason string

const (
	ReasonAllowed            Reason = "allowed"
	ReasonInvalidPrincipal   Reason = "invalid_principal"
	ReasonInvalidContext     Reason = "invalid_context"
	ReasonInactiveMembership Reason = "inactive_membership"
	ReasonTenantMismatch     Reason = "tenant_mismatch"
	ReasonUnknownCapability  Reason = "unknown_capability"
	ReasonScopeMismatch      Reason = "scope_mismatch"
	ReasonCapabilityNotGrant Reason = "capability_not_granted"
	ReasonExplicitDeny       Reason = "explicit_deny"
)

type Capability struct {
	Name  string
	Scope Scope
}

// Registry is immutable-by-convention after construction.
type Registry struct {
	capabilities map[string]Capability
}

func NewRegistry(capabilities []Capability) (Registry, error) {
	entries := make(map[string]Capability, len(capabilities))
	for _, cap := range capabilities {
		if strings.TrimSpace(cap.Name) == "" || cap.Name != strings.TrimSpace(cap.Name) {
			return Registry{}, errors.New("capability name must be non-empty and exact")
		}
		if cap.Scope != ScopeOrganization && cap.Scope != ScopeWorkspace {
			return Registry{}, errors.New("capability scope is invalid")
		}
		if _, exists := entries[cap.Name]; exists {
			return Registry{}, errors.New("duplicate capability")
		}
		entries[cap.Name] = cap
	}
	return Registry{capabilities: entries}, nil
}

type Membership struct {
	Active              bool
	OrganizationID      string
	WorkspaceID         string // empty means organization-wide membership
	GrantedCapabilities []string
	DeniedCapabilities  []string // explicit denies override grants
}

type Request struct {
	Principal      identitycontract.Principal
	OrganizationID string
	WorkspaceID   string // empty for organization-scoped request
	Capability      string
	Membership     Membership // trusted server-resolved data
}

type Result struct {
	Decision Decision
	Reason   Reason
}

type Engine struct {
	registry Registry
}

func NewEngine(registry Registry) Engine {
	return Engine{registry: registry}
}

// Evaluate never panics and never authorizes malformed or untrusted context.
// It is a pure decision function; ALLOW does not imply execution permission
// beyond this request and must be revalidated at the execution boundary.
func (e Engine) Evaluate(req Request) Result {
	deny := func(reason Reason) Result { return Result{Decision: DecisionDeny, Reason: reason} }

	if err := req.Principal.Validate(); err != nil {
		return deny(ReasonInvalidPrincipal)
	}
	if strings.TrimSpace(req.OrganizationID) == "" || req.OrganizationID != strings.TrimSpace(req.OrganizationID) ||
		strings.TrimSpace(req.Capability) == "" || req.Capability != strings.TrimSpace(req.Capability) {
		return deny(ReasonInvalidContext)
	}
	if req.WorkspaceID != "" && strings.TrimSpace(req.WorkspaceID) != req.WorkspaceID {
		return deny(ReasonInvalidContext)
	}
	if !req.Membership.Active {
		return deny(ReasonInactiveMembership)
	}
	if req.Membership.OrganizationID == "" || req.Membership.OrganizationID != req.OrganizationID {
		return deny(ReasonTenantMismatch)
	}
	// Workspace-bound membership cannot act at organization scope or in another
	// workspace. Organization-wide membership may act within its organization.
	if req.Membership.WorkspaceID != "" {
		if req.WorkspaceID == "" || req.Membership.WorkspaceID != req.WorkspaceID {
			return deny(ReasonTenantMismatch)
		}
	}

	capability, ok := e.registry.capabilities[req.Capability]
	if !ok {
		return deny(ReasonUnknownCapability)
	}
	if capability.Scope == ScopeOrganization && req.WorkspaceID != "" {
		return deny(ReasonScopeMismatch)
	}
	if capability.Scope == ScopeWorkspace && req.WorkspaceID == "" {
		return deny(ReasonScopeMismatch)
	}
	if contains(req.Membership.DeniedCapabilities, req.Capability) {
		return deny(ReasonExplicitDeny)
	}
	if !contains(req.Membership.GrantedCapabilities, req.Capability) {
		return deny(ReasonCapabilityNotGrant)
	}
	return Result{Decision: DecisionAllow, Reason: ReasonAllowed}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
