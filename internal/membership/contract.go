// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package membership defines the shared, backend-neutral membership authority
// contract. It resolves membership facts only; it does not grant capabilities.
package membership

import (
	"context"
	"errors"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
	"github.com/NAEOS-foundation/naeos/internal/identity"
)

const DefaultMaxSnapshotAge = 60 * time.Second

var (
	ErrInvalidPrincipal = errors.New("membership: invalid canonical principal")
	ErrInvalidScope = errors.New("membership: invalid tenant scope")
	ErrInvalidSnapshot = errors.New("membership: invalid snapshot")
	ErrSnapshotExpired = errors.New("membership: snapshot expired")
	ErrMembershipDenied = errors.New("membership: membership is not active")
)

// Scope is selected by trusted server-side routing/policy, never by request-body
// tenant fields. Organization is mandatory; workspace is independently scoped.
type Scope struct {
	OrganizationID string
	WorkspaceID string
}

func (s Scope) Validate() error {
	if s.OrganizationID == "" || s.OrganizationID != trim(s.OrganizationID) ||
		s.WorkspaceID != trim(s.WorkspaceID) {
		return ErrInvalidScope
	}
	return nil
}

// SnapshotStatus is an authoritative membership fact, not an authorization
// decision. Only active membership can be used as input to policy evaluation.
type SnapshotStatus string

const (
	StatusActive SnapshotStatus = "active"
	StatusInactive SnapshotStatus = "inactive"
	StatusRevoked SnapshotStatus = "revoked"
)

// Snapshot is a point-in-time, authority-sourced membership fact. Revision is
// monotonic within the authority's membership identity and scope.
type Snapshot struct {
	Issuer string
	Subject string
	PrincipalKind identity.PrincipalKind
	ProfileID string
	ProfileVersion uint64
	OrganizationID string
	WorkspaceID string
	MembershipID string
	Revision uint64
	Status SnapshotStatus
	AuthoritySource string
	ResolvedAt time.Time
	ValidUntil time.Time
}

// Validate binds the snapshot to the verified principal and requested scope.
// The caller must obtain a new snapshot after expiry or any uncertain
// invalidation state. This method does not evaluate capabilities.
func (s Snapshot) Validate(principal api.CanonicalPrincipal, scope Scope, now time.Time, maxAge time.Duration) error {
	if !principal.Valid() {
		return ErrInvalidPrincipal
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if maxAge <= 0 {
		return ErrInvalidSnapshot
	}
	if s.Issuer != principal.Issuer() || s.Subject != principal.SubjectID() ||
		s.PrincipalKind != principal.Kind() || s.ProfileID != principal.ProfileID() ||
		s.ProfileVersion != principal.ProfileVersion() {
		return ErrInvalidPrincipal
	}
	if s.OrganizationID != scope.OrganizationID || s.WorkspaceID != scope.WorkspaceID {
		return ErrInvalidScope
	}
	if s.MembershipID == "" || s.AuthoritySource == "" || s.Revision == 0 ||
		(s.Status != StatusActive && s.Status != StatusInactive && s.Status != StatusRevoked) ||
		s.ResolvedAt.IsZero() || s.ValidUntil.IsZero() || s.ValidUntil.Before(s.ResolvedAt) {
		return ErrInvalidSnapshot
	}
	if now.Before(s.ResolvedAt) {
		return ErrInvalidSnapshot
	}
	if s.Status != StatusActive {
		return ErrMembershipDenied
	}
	if now.Sub(s.ResolvedAt) > maxAge || !now.Before(s.ValidUntil) {
		return ErrSnapshotExpired
	}
	return nil
}

// Resolver returns authority-sourced membership facts for an already verified
// canonical principal and a server-selected tenant scope. Implementations must
// fail closed when the authority cannot establish current membership.
type Resolver interface {
	Resolve(context.Context, api.CanonicalPrincipal, Scope) (Snapshot, error)
}

func trim(value string) string {
	start := 0
	for start < len(value) && (value[start] == ' ' || value[start] == '\t' || value[start] == '\n' || value[start] == '\r') {
		start++
	}
	end := len(value)
	for end > start && (value[end-1] == ' ' || value[end-1] == '\t' || value[end-1] == '\n' || value[end-1] == '\r') {
		end--
	}
	return value[start:end]
}
