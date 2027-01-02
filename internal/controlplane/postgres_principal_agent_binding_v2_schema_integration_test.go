// Copyright 2027 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresPrincipalAgentBindingV2Schema(t *testing.T) {
	runtimeURL := os.Getenv("NAEOS_CONTROLPLANE_TEST_DATABASE_URL")
	adminURL := os.Getenv("NAEOS_CONTROLPLANE_ADMIN_TEST_DATABASE_URL")
	if runtimeURL == "" || adminURL == "" {
		t.Skip("set isolated runtime and admin PostgreSQL URLs to test binding v2 schema")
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

	var revisions, current, events, evidence, revisionsRLS, currentRLS, eventsRLS, evidenceRLS bool
	err = runtimeDB.QueryRowContext(ctx, `
		SELECT
			to_regclass('naeos_control_plane.principal_agent_binding_revisions') IS NOT NULL,
			to_regclass('naeos_control_plane.principal_agent_bindings_current') IS NOT NULL,
			to_regclass('naeos_control_plane.principal_agent_binding_events') IS NOT NULL,
			to_regclass('naeos_control_plane.principal_agent_binding_evidence_revisions') IS NOT NULL,
			(SELECT relrowsecurity FROM pg_catalog.pg_class WHERE oid = to_regclass('naeos_control_plane.principal_agent_binding_revisions')),
			(SELECT relrowsecurity FROM pg_catalog.pg_class WHERE oid = to_regclass('naeos_control_plane.principal_agent_bindings_current')),
			(SELECT relrowsecurity FROM pg_catalog.pg_class WHERE oid = to_regclass('naeos_control_plane.principal_agent_binding_events')),
			(SELECT relrowsecurity FROM pg_catalog.pg_class WHERE oid = to_regclass('naeos_control_plane.principal_agent_binding_evidence_revisions'))`).Scan(
		&revisions, &current, &events, &evidence, &revisionsRLS, &currentRLS, &eventsRLS, &evidenceRLS)
	if err != nil {
		t.Fatalf("inspect v2 binding schema: %v", err)
	}
	if !revisions || !current || !events || !evidence || !revisionsRLS || !currentRLS || !eventsRLS || !evidenceRLS {
		t.Fatalf("v2 binding schema state revisions=%v current=%v events=%v evidence=%v RLS=(%v,%v,%v,%v); want all present with RLS enabled",
			revisions, current, events, evidence, revisionsRLS, currentRLS, eventsRLS, evidenceRLS)
	}

	for _, table := range []string{
		"naeos_control_plane.principal_agent_binding_revisions",
		"naeos_control_plane.principal_agent_bindings_current",
		"naeos_control_plane.principal_agent_binding_events",
		"naeos_control_plane.principal_agent_binding_evidence_revisions",
	} {
		var canSelect, canInsert, canUpdate, canDelete bool
		query := `SELECT
			has_table_privilege(current_user, $1, 'SELECT'),
			has_table_privilege(current_user, $1, 'INSERT'),
			has_table_privilege(current_user, $1, 'UPDATE'),
			has_table_privilege(current_user, $1, 'DELETE')`
		if err := runtimeDB.QueryRowContext(ctx, query, table).Scan(&canSelect, &canInsert, &canUpdate, &canDelete); err != nil {
			t.Fatalf("inspect runtime privileges for %s: %v", table, err)
		}
		if !canSelect || canInsert || canUpdate || canDelete {
			t.Fatalf("runtime privileges for %s SELECT=%v INSERT=%v UPDATE=%v DELETE=%v; want SELECT-only",
				table, canSelect, canInsert, canUpdate, canDelete)
		}
	}

	for _, index := range []string{
		"principal_agent_binding_one_active_principal",
		"principal_agent_binding_one_active_agent",
	} {
		var exists bool
		if err := admin.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_catalog.pg_indexes
				WHERE schemaname = 'naeos_control_plane' AND indexname = $1
			)`, index).Scan(&exists); err != nil {
			t.Fatalf("inspect %s: %v", index, err)
		}
		if !exists {
			t.Fatalf("required partial uniqueness index %s is missing", index)
		}
	}
}
