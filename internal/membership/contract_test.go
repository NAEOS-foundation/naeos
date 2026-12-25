// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package membership

import (
	"errors"
	"testing"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

func TestScopeValidate(t *testing.T) {
	tests := []struct {
		name string
		scope Scope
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

func TestSnapshotValidateRejectsUnverifiedPrincipal(t *testing.T) {
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	snapshot := Snapshot{
		Issuer: "https://issuer.example",
		Subject: "subject-1",
		OrganizationID: "org-1",
		MembershipID: "membership-1",
		Revision: 1,
		Status: StatusActive,
		AuthoritySource: "test",
		ResolvedAt: now,
		ValidUntil: now.Add(DefaultMaxSnapshotAge),
	}
	err := snapshot.Validate(api.CanonicalPrincipal{}, Scope{OrganizationID: "org-1"}, now, DefaultMaxSnapshotAge)
	if !errors.Is(err, ErrInvalidPrincipal) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidPrincipal)
	}
}

func TestSnapshotValidateRejectsInvalidScopeBeforePrincipalBinding(t *testing.T) {
	err := (Snapshot{}).Validate(api.CanonicalPrincipal{}, Scope{}, time.Now(), DefaultMaxSnapshotAge)
	if !errors.Is(err, ErrInvalidPrincipal) {
		t.Fatalf("Validate() error = %v, want invalid principal first, got %v", err, err)
	}
}

func TestSnapshotValidateRejectsNonPositiveMaxAge(t *testing.T) {
	err := (Snapshot{}).Validate(api.CanonicalPrincipal{}, Scope{OrganizationID: "org-1"}, time.Now(), 0)
	if !errors.Is(err, ErrInvalidPrincipal) {
		t.Fatalf("Validate() error = %v, want invalid principal first, got %v", err, err)
	}
}
