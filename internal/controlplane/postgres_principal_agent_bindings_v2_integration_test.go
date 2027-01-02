// Copyright 2027 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresPrincipalAgentBindingV2ResolveExactIdentity(t *testing.T) {
	runtimeURL := os.Getenv("NAEOS_CONTROLPLANE_TEST_DATABASE_URL")
	adminURL := os.Getenv("NAEOS_CONTROLPLANE_ADMIN_TEST_DATABASE_URL")
	if runtimeURL == "" || adminURL == "" {
		t.Skip("set isolated runtime and admin PostgreSQL URLs to test binding v2 resolution")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	principal := newProductionTestPrincipal(t)
	canonicalID := principal.BindingID()
	if canonicalID == "" {
		t.Fatal("test principal did not produce a canonical binding ID")
	}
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

	var bindingID string
	if err := admin.QueryRowContext(ctx, "SELECT gen_random_uuid()::text").Scan(&bindingID); err != nil {
		t.Fatalf("generate binding ID: %v", err)
	}
	operationID := controlPlaneID("BINDING-V2-OP")
	evidenceRef := "evidence://principal-agent-binding/" + operationID + "#revision=1"
	agentID := "agent-provisioned-v2"
	evidencePayload := PrincipalAgentBindingEvidencePayload{
		BindingID:          bindingID,
		BindingRevision:    1,
		CanonicalBindingID: canonicalID,
		AgentID:            agentID,
		Status:             "active",
		EvidenceType:       "principal-agent-binding-lifecycle",
	}
	canonicalEvidence, evidenceDigest, err := CanonicalPrincipalAgentBindingEvidence(evidencePayload)
	if err != nil {
		t.Fatalf("canonicalize binding evidence: %v", err)
	}
	effectiveFrom := time.Now().UTC().Add(-time.Minute)
	profileVersion := int64(principal.ProfileVersion())

	tx, err := admin.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin binding seed transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_binding_evidence_revisions (
			evidence_ref, binding_id, binding_revision, payload_canonical, digest
		) VALUES ($1, $2::uuid, 1, $3, $4)`,
		evidenceRef, bindingID, canonicalEvidence, evidenceDigest)
	if err != nil {
		t.Fatalf("insert immutable canonical evidence revision: %v", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_binding_revisions (
			binding_id, revision, canonical_binding_id, issuer, audience,
			token_profile_id, principal_kind, subject_id, client_id,
			profile_version_at_bind, agent_id, status, effective_from,
			evidence_ref, evidence_digest, operation_id
		) VALUES ($1::uuid, 1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
			'active', $11, $12, $13, $14)`,
		bindingID, canonicalID, principal.Issuer(), principal.Audience(),
		principal.ProfileID(), string(principal.Kind()), principal.SubjectID(),
		principal.ClientID(), profileVersion, agentID, effectiveFrom,
		evidenceRef, evidenceDigest, operationID)
	if err != nil {
		t.Fatalf("insert immutable binding revision: %v", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_binding_events (
			event_id, operation_id, binding_id, revision, canonical_binding_id,
			operation_type, resulting_status, actor_principal_id, reason,
			policy_version, evidence_ref, evidence_digest, occurred_at
		) VALUES (gen_random_uuid(), $1, $2::uuid, 1, $3, 'provision',
			'active', 'ci-authorized-actor', 'ephemeral integration fixture',
			'policy-v1', $4, $5, now())`,
		operationID, bindingID, canonicalID, evidenceRef, evidenceDigest)
	if err != nil {
		t.Fatalf("insert immutable lifecycle event: %v", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_bindings_current (
			binding_id, revision, canonical_binding_id, issuer, audience,
			token_profile_id, principal_kind, subject_id, client_id,
			profile_version_at_bind, agent_id, status, effective_from,
			evidence_ref, evidence_digest
		) VALUES ($1::uuid, 1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
			'active', $11, $12, $13)`,
		bindingID, canonicalID, principal.Issuer(), principal.Audience(),
		principal.ProfileID(), string(principal.Kind()), principal.SubjectID(),
		principal.ClientID(), profileVersion, agentID, effectiveFrom,
		evidenceRef, evidenceDigest)
	if err != nil {
		t.Fatalf("insert current binding projection: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit binding fixture and evidence atomically: %v", err)
	}

	verifier, err := NewPostgresPrincipalAgentBindingEvidenceVerifier(runtimeDB)
	if err != nil {
		t.Fatalf("construct PostgreSQL evidence verifier: %v", err)
	}
	repository, err := NewPostgresPrincipalAgentBindingRepository(runtimeDB, verifier)
	if err != nil {
		t.Fatalf("construct binding repository: %v", err)
	}
	resolved, err := repository.ResolveActive(ctx, principal, time.Now().UTC())
	if err != nil {
		t.Fatalf("resolve exact canonical principal: %v", err)
	}
	if resolved.AgentID != agentID || resolved.CanonicalBindingID != canonicalID ||
		resolved.BindingID != bindingID || resolved.AuthenticatedProfileVersion != principal.ProfileVersion() {
		t.Fatalf("resolved binding = %+v; want agent=%q canonical=%q profileVersion=%d",
			resolved, agentID, canonicalID, principal.ProfileVersion())
	}

	missingEvidence := resolved
	missingEvidence.EvidenceRef = resolved.EvidenceRef + "-missing"
	if err := verifier.VerifyPrincipalAgentBindingEvidence(ctx, missingEvidence); !errors.Is(err, ErrBindingIntegrity) {
		t.Fatalf("missing exact evidence reference error = %v; want ErrBindingIntegrity", err)
	}
	wrongRevision := resolved
	wrongRevision.Revision++
	if err := verifier.VerifyPrincipalAgentBindingEvidence(ctx, wrongRevision); !errors.Is(err, ErrBindingIntegrity) {
		t.Fatalf("wrong evidence revision error = %v; want ErrBindingIntegrity", err)
	}

	corruptedBinding := resolved
	corruptedBinding.EvidenceDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	if err := verifier.VerifyPrincipalAgentBindingEvidence(ctx, corruptedBinding); !errors.Is(err, ErrBindingIntegrity) {
		t.Fatalf("corrupted evidence digest error = %v; want ErrBindingIntegrity", err)
	}

	var nonCanonicalBindingID string
	if err := admin.QueryRowContext(ctx, "SELECT gen_random_uuid()::text").Scan(&nonCanonicalBindingID); err != nil {
		t.Fatalf("generate non-canonical evidence fixture ID: %v", err)
	}
	nonCanonicalRef := evidenceRef + "-noncanonical"
	nonCanonicalBytes := append(append([]byte(nil), canonicalEvidence...), ' ')
	nonCanonicalSum := sha256.Sum256(nonCanonicalBytes)
	nonCanonicalDigest := "sha256:" + hex.EncodeToString(nonCanonicalSum[:])
	if _, err := admin.ExecContext(ctx, `
		INSERT INTO naeos_control_plane.principal_agent_binding_evidence_revisions (
			evidence_ref, binding_id, binding_revision, payload_canonical, digest
		) VALUES ($1, $2::uuid, 1, $3, $4)`,
		nonCanonicalRef, nonCanonicalBindingID, nonCanonicalBytes, nonCanonicalDigest); err != nil {
		t.Fatalf("insert non-canonical evidence fixture: %v", err)
	}
	nonCanonicalBinding := resolved
	nonCanonicalBinding.BindingID = nonCanonicalBindingID
	nonCanonicalBinding.EvidenceRef = nonCanonicalRef
	nonCanonicalBinding.EvidenceDigest = nonCanonicalDigest
	if err := verifier.VerifyPrincipalAgentBindingEvidence(ctx, nonCanonicalBinding); !errors.Is(err, ErrBindingIntegrity) {
		t.Fatalf("non-canonical evidence error = %v; want ErrBindingIntegrity", err)
	}

	if _, err := admin.ExecContext(ctx, `
		UPDATE naeos_control_plane.principal_agent_binding_evidence_revisions
		SET payload_canonical = payload_canonical || ' '::bytea
		WHERE evidence_ref = $1
	`, evidenceRef); err == nil {
		t.Fatal("database accepted mutation of immutable evidence revision")
	}
}
