// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

func TestNewPostgresPrincipalBindingRepositoryRejectsNilDB(t *testing.T) {
	if _, err := NewPostgresPrincipalBindingRepository(nil); !errors.Is(err, ErrPrincipalBindingUnavailable) {
		t.Fatalf("expected unavailable error, got %v", err)
	}
}

func TestResolveAgentBindingFailsClosedForInvalidPrincipal(t *testing.T) {
	repo := &PostgresPrincipalBindingRepository{}
	_, err := repo.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, "agent-1")
	if !errors.Is(err, ErrPrincipalBindingUnavailable) {
		t.Fatalf("expected unavailable error for nil repository DB, got %v", err)
	}

	db, err := NewPostgresPrincipalBindingRepositoryForTest()
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, "agent-1")
	if !errors.Is(err, ErrPrincipalBindingInvalid) {
		t.Fatalf("expected invalid-principal error, got %v", err)
	}
	_, err = db.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, " agent-1 ")
	if !errors.Is(err, ErrPrincipalBindingInvalid) {
		t.Fatalf("expected invalid-agent error, got %v", err)
	}
}

// NewPostgresPrincipalBindingRepositoryForTest supplies a real, inert SQL handle
// without introducing a second mock dependency; the invalid-principal checks
// must return before any query is attempted.
func NewPostgresPrincipalBindingRepositoryForTest() (*PostgresPrincipalBindingRepository, error) {
	return NewPostgresPrincipalBindingRepository(&sql.DB{})
}
