// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

func TestNewPostgresPrincipalBindingRepositoryRejectsNilDB(t *testing.T) {
	if _, err := NewPostgresPrincipalBindingRepository(nil); !errors.Is(err, ErrPrincipalBindingUnavailable) {
		t.Fatalf("expected unavailable error, got %v", err)
	}
}

func TestResolveAgentBindingRejectsUnavailableRepository(t *testing.T) {
	var repo *PostgresPrincipalBindingRepository
	_, err := repo.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, "agent-1")
	if !errors.Is(err, ErrPrincipalBindingUnavailable) {
		t.Fatalf("nil repository error = %v", err)
	}

	repo = &PostgresPrincipalBindingRepository{}
	_, err = repo.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, "agent-1")
	if !errors.Is(err, ErrPrincipalBindingUnavailable) {
		t.Fatalf("nil DB error = %v", err)
	}
}

func TestResolveAgentBindingRejectsInvalidPrincipalAndTargetBeforeQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo, err := NewPostgresPrincipalBindingRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	_, err = repo.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, "agent-1")
	if !errors.Is(err, ErrPrincipalBindingInvalid) {
		t.Fatalf("invalid principal error = %v", err)
	}

	_, err = repo.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, "")
	if !errors.Is(err, ErrPrincipalBindingInvalid) {
		t.Fatalf("empty agent ID error = %v", err)
	}

	_, err = repo.ResolveAgentBinding(context.Background(), api.CanonicalPrincipal{}, " agent-1 ")
	if !errors.Is(err, ErrPrincipalBindingInvalid) {
		t.Fatalf("non-canonical agent ID error = %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("invalid inputs unexpectedly reached database: %v", err)
	}
}

func TestPrincipalBindingRepositoryConstructorAcceptsSQLHandle(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo, err := NewPostgresPrincipalBindingRepository(db)
	if err != nil {
		t.Fatalf("constructor rejected valid SQL handle: %v", err)
	}
	if repo == nil || repo.db == nil {
		t.Fatal("constructor returned repository without database handle")
	}
}
