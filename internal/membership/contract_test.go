// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package membership

import (
	"errors"
	"testing"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
	"github.com/NAEOS-foundation/naeos/internal/identity"
)

func testBinding() principalBinding {
	return principalBinding{issuer: "https://issuer.example", subject: "subject-1", kind: identity.PrincipalHuman, profileID: "human-v1", profileVersion: 1}
}

func testSnapshot(now time.Time) Snapshot {
	return Snapshot{
		Issuer: "https://issuer.example", Subject: "subject-1", PrincipalKind: identity.PrincipalHuman,
		ProfileID: "human-v1", ProfileVersion: 1, OrganizationID: "org-1",
		MembershipID: "membership-1", Revision: 1, Status: StatusActive,
		AuthoritySource: "test-authority", ResolvedAt: now.Add(-10 * time.Second),
		ValidUntil: now.Add(50 * time.Second),
	}
}

func TestScopeValidate(t *testing.T) {
	tests := []struct {
		name    string
		scope   Scope
		wantErr bool
	}{
		{name: "organization only", scope: Scope{OrganizationID: "org-1"}},
		{name: "organization and workspace", scope: Scope{OrganizationID: "org-1", WorkspaceID: "ws-1"}},
		{name: "missing organization", scope: Scope{}, wantErr: true},
		{name: "organization whitespace", scope: Scope{OrganizationID: " org-1"}, wantErr: true},
		{name: "workspace whitespace", scope: Scope{OrganizationID: "org-1", WorkspaceID: "ws-1 "}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.scope.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSnapshotValidateBinding(t *testing.T) {
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	scope := Scope{OrganizationID: "org-1"}
	tests := []struct {
		name   string
		mutate func(*Snapshot, *principalBinding, *Scope)
		maxAge time.Duration
		want   error
	}{
		{name: "valid", maxAge: DefaultMaxSnapshotAge},
		{name: "issuer mismatch", mutate: func(_ *Snapshot, p *principalBinding, _ *Scope) { p.issuer = "https://other.example" }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidPrincipal},
		{name: "subject mismatch", mutate: func(_ *Snapshot, p *principalBinding, _ *Scope) { p.subject = "other" }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidPrincipal},
		{name: "principal kind mismatch", mutate: func(_ *Snapshot, p *principalBinding, _ *Scope) { p.kind = identity.PrincipalService }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidPrincipal},
		{name: "profile mismatch", mutate: func(_ *Snapshot, p *principalBinding, _ *Scope) { p.profileVersion++ }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidPrincipal},
		{name: "tenant mismatch", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.OrganizationID = "org-2" }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidScope},
		{name: "workspace mismatch", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.WorkspaceID = "ws-1" }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidScope},
		{name: "organization membership considered for workspace", mutate: func(_ *Snapshot, _ *principalBinding, scope *Scope) { scope.WorkspaceID = "ws-1" }, maxAge: DefaultMaxSnapshotAge},
		{name: "different workspace membership", mutate: func(s *Snapshot, _ *principalBinding, scope *Scope) {
			s.WorkspaceID = "ws-2"
			scope.WorkspaceID = "ws-1"
		}, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidScope},
		{name: "revoked", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.Status = StatusRevoked }, maxAge: DefaultMaxSnapshotAge, want: ErrMembershipDenied},
		{name: "inactive", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.Status = StatusInactive }, maxAge: DefaultMaxSnapshotAge, want: ErrMembershipDenied},
		{name: "zero revision", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.Revision = 0 }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidSnapshot},
		{name: "missing authority", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.AuthoritySource = "" }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidSnapshot},
		{name: "expired", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.ValidUntil = now }, maxAge: DefaultMaxSnapshotAge, want: ErrSnapshotExpired},
		{name: "older than max age", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.ResolvedAt = now.Add(-61 * time.Second) }, maxAge: DefaultMaxSnapshotAge, want: ErrSnapshotExpired},
		{name: "future resolution", mutate: func(s *Snapshot, _ *principalBinding, _ *Scope) { s.ResolvedAt = now.Add(time.Second) }, maxAge: DefaultMaxSnapshotAge, want: ErrInvalidSnapshot},
		{name: "invalid max age", maxAge: 0, want: ErrInvalidSnapshot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snapshot, principal, testScope := testSnapshot(now), testBinding(), scope
			if tt.mutate != nil {
				tt.mutate(&snapshot, &principal, &testScope)
			}
			err := snapshot.validateBinding(principal, testScope, now, tt.maxAge)
			if tt.want == nil && err != nil {
				t.Fatalf("validateBinding() error = %v, want nil", err)
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("validateBinding() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSnapshotValidateRejectsZeroPrincipal(t *testing.T) {
	now := time.Now().UTC()
	err := (Snapshot{}).Validate(api.CanonicalPrincipal{}, Scope{OrganizationID: "org-1"}, now)
	if !errors.Is(err, ErrInvalidPrincipal) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidPrincipal)
	}
}
