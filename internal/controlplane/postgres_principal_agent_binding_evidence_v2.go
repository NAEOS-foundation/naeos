// Copyright 2027 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/gowebpki/jcs"
)

// PostgresPrincipalAgentBindingEvidenceVerifier verifies the exact immutable
// evidence revision referenced by a binding. It deliberately has no write API.
type PostgresPrincipalAgentBindingEvidenceVerifier struct {
	db *sql.DB
}

func NewPostgresPrincipalAgentBindingEvidenceVerifier(db *sql.DB) (*PostgresPrincipalAgentBindingEvidenceVerifier, error) {
	if db == nil {
		return nil, ErrBindingUnavailable
	}
	return &PostgresPrincipalAgentBindingEvidenceVerifier{db: db}, nil
}

type PrincipalAgentBindingEvidencePayload struct {
	BindingID          string `json:"binding_id"`
	BindingRevision    int64  `json:"binding_revision"`
	CanonicalBindingID string `json:"canonical_binding_id"`
	AgentID            string `json:"agent_id"`
	Status             string `json:"status"`
	EvidenceType       string `json:"evidence_type"`
}

func CanonicalPrincipalAgentBindingEvidence(payload PrincipalAgentBindingEvidencePayload) ([]byte, string, error) {
	if payload.BindingID == "" || payload.BindingRevision < 1 ||
		payload.BindingRevision > 9007199254740991 ||
		payload.CanonicalBindingID == "" || payload.AgentID == "" ||
		(payload.Status != "active" && payload.Status != "disabled" && payload.Status != "revoked") ||
		payload.EvidenceType != "principal-agent-binding-lifecycle" {
		return nil, "", fmt.Errorf("%w: evidence payload identity or schema is invalid", ErrBindingIntegrity)
	}
	for _, value := range []string{
		payload.BindingID, payload.CanonicalBindingID, payload.AgentID, payload.Status, payload.EvidenceType,
	} {
		if !utf8.ValidString(value) {
			return nil, "", fmt.Errorf("%w: evidence payload contains invalid UTF-8", ErrBindingIntegrity)
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", fmt.Errorf("%w: encode evidence payload: %v", ErrBindingIntegrity, err)
	}
	canonical, err := jcs.Transform(raw)
	if err != nil {
		return nil, "", fmt.Errorf("%w: RFC 8785 canonicalization: %v", ErrBindingIntegrity, err)
	}
	sum := sha256.Sum256(canonical)
	return canonical, "sha256:" + hex.EncodeToString(sum[:]), nil
}

func (v *PostgresPrincipalAgentBindingEvidenceVerifier) VerifyPrincipalAgentBindingEvidence(
	ctx context.Context,
	binding PrincipalAgentBinding,
) error {
	if ctx == nil || ctx.Err() != nil {
		if ctx != nil {
			return ctx.Err()
		}
		return ErrBindingUnavailable
	}
	if v == nil || v.db == nil || binding.EvidenceRef == "" || binding.EvidenceRef == "latest" {
		return ErrBindingIntegrity
	}

	var storedBindingID string
	var storedRevision int64
	var canonicalPayload []byte
	var storedDigest string
	err := v.db.QueryRowContext(ctx, `
		SELECT binding_id::text, binding_revision, payload_canonical, digest
		FROM naeos_control_plane.principal_agent_binding_evidence_revisions
		WHERE evidence_ref = $1
	`, binding.EvidenceRef).Scan(&storedBindingID, &storedRevision, &canonicalPayload, &storedDigest)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: exact evidence revision not found", ErrBindingIntegrity)
	}
	if err != nil {
		return fmt.Errorf("%w: read exact evidence revision: %v", ErrBindingUnavailable, err)
	}
	if storedBindingID != binding.BindingID || storedRevision != binding.Revision ||
		storedDigest != binding.EvidenceDigest || len(canonicalPayload) == 0 {
		return fmt.Errorf("%w: evidence reference, binding revision, or digest mismatch", ErrBindingIntegrity)
	}

	if !utf8.Valid(canonicalPayload) {
		return fmt.Errorf("%w: stored evidence contains invalid UTF-8", ErrBindingIntegrity)
	}
	canonical, err := jcs.Transform(canonicalPayload)
	if err != nil || !bytes.Equal(canonical, canonicalPayload) {
		return fmt.Errorf("%w: stored evidence is not valid canonical RFC 8785 JSON", ErrBindingIntegrity)
	}
	sum := sha256.Sum256(canonicalPayload)
	actualDigest := "sha256:" + hex.EncodeToString(sum[:])
	if actualDigest != storedDigest {
		return fmt.Errorf("%w: evidence SHA-256 digest mismatch", ErrBindingIntegrity)
	}

	var payload PrincipalAgentBindingEvidencePayload
	decoder := json.NewDecoder(bytes.NewReader(canonicalPayload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		return fmt.Errorf("%w: decode canonical evidence payload: %v", ErrBindingIntegrity, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("%w: evidence payload contains trailing JSON", ErrBindingIntegrity)
	}
	if payload.BindingID != binding.BindingID ||
		payload.BindingRevision != binding.Revision ||
		payload.CanonicalBindingID != binding.CanonicalBindingID ||
		payload.AgentID != binding.AgentID ||
		payload.Status != binding.Status ||
		payload.EvidenceType != "principal-agent-binding-lifecycle" {
		return fmt.Errorf("%w: evidence payload does not describe the exact binding revision", ErrBindingIntegrity)
	}
	return nil
}
