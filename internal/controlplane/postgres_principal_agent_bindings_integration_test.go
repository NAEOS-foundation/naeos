// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresPrincipalAgentBindingResolution(t *testing.T) {
	runtimeURL := os.Getenv("NAEOS_CONTROLPLANE_TEST_DATABASE_URL")
	adminURL := os.Getenv("NAEOS_CONTROLPLANE_ADMIN_TEST_DATABASE_URL")
	if runtimeURL == "" || adminURL == "" {
		t.Skip("set isolated runtime and admin PostgreSQL URLs to test principal bindings")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	admin, err := sql.Open("pgx", adminURL)
	if err != nil {
		t.Fatalf("open isolated admin database: %v", err)
	}
	defer admin.Close()
	runtimeDB, err := sql.Open("pgx", runtimeURL)
	if err != nil {
		t.Fatalf("open isolated runtime database: %v", err)
	}
	defer runtimeDB.Close()

	suffix := controlPlaneID("PRINCIPAL-BINDING")
	issuer := "https://issuer.example/" + suffix
	subject := "subject-" + suffix
	clientID := "client-" + suffix
	agentID := "agent-" + suffix
	bindingID := "binding-" + suffix
	emptyClientBindingID := bindingID + "-empty-client"
	emptyClientAgentID := agentID + "-empty-client"

	_, err = admin.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_bindings
			(binding_id, issuer, subject_id, client_id, agent_id, status, valid_from)
		VALUES ($1, $2, $3, $4, $5, 'active', now() - interval '1 minute')`,
		bindingID, issuer, subject, clientID, agentID)
	if err != nil {
		t.Fatalf("seed binding using isolated admin connection: %v", err)
	}
	replacementBindingID := bindingID + "-replacement"
	_, err = admin.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_bindings
			(binding_id, issuer, subject_id, client_id, agent_id, status, valid_from)
		VALUES ($1, $2, $3, '', $4, 'active', now() - interval '1 minute')`,
		emptyClientBindingID, issuer, subject, emptyClientAgentID)
	if err != nil {
		t.Fatalf("seed exact empty-client binding: %v", err)
	}
	defer func() {
		_, _ = admin.ExecContext(context.Background(),
			"DELETE FROM naeos_control_plane.principal_agent_bindings WHERE binding_id IN ($1, $2, $3)", bindingID, replacementBindingID, emptyClientBindingID)
	}()

	repository := NewPostgresPrincipalAgentBindingRepository(runtimeDB)
	resolved, err := repository.ResolveAgent(ctx, issuer, subject, clientID)
	if err != nil || resolved != agentID {
		t.Fatalf("exact binding = (%q, %v); want (%q, nil)", resolved, err, agentID)
	}
	resolved, err = repository.ResolveAgent(ctx, issuer, subject, "")
	if err != nil || resolved != emptyClientAgentID {
		t.Fatalf("empty client_id binding = (%q, %v); want (%q, nil)", resolved, err, emptyClientAgentID)
	}
	if _, err := repository.ResolveAgent(ctx, issuer, subject, " "); !errors.Is(err, ErrRepositoryConflict) {
		t.Fatalf("whitespace client_id error = %v; want ErrRepositoryConflict", err)
	}
	if _, err := repository.ResolveAgent(ctx, " "+issuer, subject, clientID); !errors.Is(err, ErrRepositoryConflict) {
		t.Fatalf("whitespace issuer error = %v; want ErrRepositoryConflict", err)
	}
	if _, err := repository.ResolveAgent(ctx, issuer, subject+" ", clientID); !errors.Is(err, ErrRepositoryConflict) {
		t.Fatalf("whitespace subject error = %v; want ErrRepositoryConflict", err)
	}

	// Revocation preserves the historical binding while permitting a new
	// binding identity for the same principal tuple.
	if _, err := admin.ExecContext(ctx, `
		UPDATE naeos_control_plane.principal_agent_bindings
		SET status = 'revoked'
		WHERE binding_id = $1`, bindingID); err != nil {
		t.Fatalf("revoke original binding: %v", err)
	}
	replacementAgentID := agentID + "-replacement"
	if _, err := admin.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_bindings
			(binding_id, issuer, subject_id, client_id, agent_id, status, valid_from)
		VALUES ($1, $2, $3, $4, $5, 'active', now() - interval '1 minute')`,
		replacementBindingID, issuer, subject, clientID, replacementAgentID); err != nil {
		t.Fatalf("create replacement binding after revocation: %v", err)
	}
	resolved, err = repository.ResolveAgent(ctx, issuer, subject, clientID)
	if err != nil || resolved != replacementAgentID {
		t.Fatalf("replacement binding = (%q, %v); want (%q, nil)", resolved, err, replacementAgentID)
	}

	// The partial unique index must reject a second active row for the same
	// tuple, even though revoked historical rows are retained.
	_, err = admin.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_bindings
			(binding_id, issuer, subject_id, client_id, agent_id, status, valid_from)
		VALUES ($1, $2, $3, $4, $5, 'active', now() - interval '1 minute')`,
		bindingID+"-duplicate", issuer, subject, clientID, agentID+"-duplicate")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("second active binding error = %v; want PostgreSQL unique_violation (23505)", err)
	}
	for _, identity := range []struct {
		name, issuer, subject, clientID string
	}{
		{name: "wrong issuer", issuer: issuer + "/other", subject: subject, clientID: clientID},
		{name: "wrong subject", issuer: issuer, subject: subject + "/other", clientID: clientID},
		{name: "wrong client", issuer: issuer, subject: subject, clientID: clientID + "/other"},
	} {
		t.Run(identity.name, func(t *testing.T) {
			if _, err := repository.ResolveAgent(ctx, identity.issuer, identity.subject, identity.clientID); !errors.Is(err, ErrRepositoryNotFound) {
				t.Fatalf("ResolveAgent error = %v; want ErrRepositoryNotFound", err)
			}
		})
	}

	// Disabled and expired bindings must never authorize, even when the
	// issuer/subject/client tuple otherwise matches exactly.
	for _, inactive := range []struct {
		name, status string
		validUntil   any
	}{
		{name: "disabled", status: "disabled", validUntil: nil},
		{name: "expired", status: "active", validUntil: time.Now().UTC().Add(-time.Minute)},
	} {
		t.Run(inactive.name+" binding", func(t *testing.T) {
			id := bindingID + "-" + inactive.name
			_, err := admin.ExecContext(ctx, `
				INSERT INTO naeos_control_plane.principal_agent_bindings
					(binding_id, issuer, subject_id, client_id, agent_id, status, valid_from, valid_until)
				VALUES ($1, $2, $3, $4, $5, $6, now() - interval '2 minutes', $7)`,
				id, issuer, subject+"-"+inactive.name, clientID, agentID, inactive.status, inactive.validUntil)
			if err != nil {
				t.Fatalf("seed %s binding: %v", inactive.name, err)
			}
			defer func() {
				_, _ = admin.ExecContext(context.Background(),
					"DELETE FROM naeos_control_plane.principal_agent_bindings WHERE binding_id = $1", id)
			}()
			if _, err := repository.ResolveAgent(ctx, issuer, subject+"-"+inactive.name, clientID); !errors.Is(err, ErrRepositoryNotFound) {
				t.Fatalf("ResolveAgent for %s binding error = %v; want ErrRepositoryNotFound", inactive.name, err)
			}
		})
	}

	var canSelect, canInsert, canUpdate, canDelete bool
	err = runtimeDB.QueryRowContext(ctx, `
		SELECT
			has_table_privilege(current_user, 'naeos_control_plane.principal_agent_bindings', 'SELECT'),
			has_table_privilege(current_user, 'naeos_control_plane.principal_agent_bindings', 'INSERT'),
			has_table_privilege(current_user, 'naeos_control_plane.principal_agent_bindings', 'UPDATE'),
			has_table_privilege(current_user, 'naeos_control_plane.principal_agent_bindings', 'DELETE')`,
	).Scan(&canSelect, &canInsert, &canUpdate, &canDelete)
	if err != nil {
		t.Fatalf("inspect runtime binding privileges: %v", err)
	}
	if !canSelect || canInsert || canUpdate || canDelete {
		t.Fatalf("runtime binding privileges SELECT=%v INSERT=%v UPDATE=%v DELETE=%v; want read-only", canSelect, canInsert, canUpdate, canDelete)
	}
}
