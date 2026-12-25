// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package membership defines the shared, backend-neutral membership authority
// contract. It resolves membership facts only; it does not grant capabilities.
package membership

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
	"github.com/NAEOS-foundation/naeos/internal/identity"
)

const DefaultMaxSnapshotAge = 60 * time.Second

var (
	ErrInvalidPrincipal = errors.New("membership: invalid canonical principal")
	ErrInvalidScope     = errors.New("membership: invalid tenant scope")
	ErrInvalidSnapshot  = errors.New("membership: invalid snapshot")
	ErrSnapshotExpired  = errors.New("membership: snapshot expired")
	ErrMembershipDenied = errors.New("membership: membership is not active")
)

// Scope is selected by trusted server-side routing/policy, never from
// request-body tenant fields. Organization is mandatory; workspace is separate.
type Scope struct {
	OrganizationID string
	WorkspaceID    string
}

func (s Scope) Validate() error {
	if s.OrganizationID == "" || s.OrganizationID != strings.TrimSpace(s.OrganizationID) ||
		s.WorkspaceID != strings.TrimSpace(s.WorkspaceID) {
		return ErrInvalidScope
	}
	return nil
}

type SnapshotStatus string

const (
	StatusActive   SnapshotStatus = "active"
	StatusInactive SnapshotStatus = "inactive"
	StatusRevoked  SnapshotStatus = "revoked"
)

// Snapshot is an authority-sourced membership fact, not an authorization
// decision. Revision must increase monotonically for a membership identity.
type Snapshot struct {
	Issuer          string
	Subject         string
	PrincipalKind   identity.PrincipalKind
	ProfileID       string
	ProfileVersion  uint64
	OrganizationID  string
	WorkspaceID     string
	MembershipID    string
	Revision        uint64
	Status          SnapshotStatus
	AuthoritySource string
	ResolvedAt      time.Time
	ValidUntil      time.Time
}

type principalBinding struct {
	issuer         string
	subject        string
	kind           identity.PrincipalKind
	profileID      string
	profileVersion uint64
}

// Validate binds a snapshot to an opaque, cryptographically verified principal
// and a server-selected tenant scope. It never evaluates capabilities.
func (s Snapshot) Validate(principal api.CanonicalPrincipal, scope Scope, now time.Time, maxAge time.Duration) error {
	if !principal.Valid() {
		return ErrInvalidPrincipal
	}
	return s.validateBinding(principalBinding{
		issuer:         principal.Issuer(),
		subject:        principal.SubjectID(),
		kind:           principal.Kind(),
		profileID:      principal.ProfileID(),
		profileVersion: principal.ProfileVersion(),
	}, scope, now, maxAge)
}

func (s Snapshot) validateBinding(principal principalBinding, scope Scope, now time.Time, maxAge time.Duration) error {
	if principal.issuer == "" || principal.subject == "" || principal.kind == "" ||
		principal.profileID == "" || principal.profileVersion == 0 {
		return ErrInvalidPrincipal
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if maxAge <= 0 {
		return ErrInvalidSnapshot
	}
	if s.Issuer != principal.issuer || s.Subject != principal.subject ||
		s.PrincipalKind != principal.kind || s.ProfileID != principal.profileID ||
		s.ProfileVersion != principal.profileVersion {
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

// Resolver returns membership facts for an already verified principal and a
// server-selected scope. Implementations must fail closed on uncertain authority.
type Resolver interface {
	Resolve(context.Context, api.CanonicalPrincipal, Scope) (Snapshot, error)
}
