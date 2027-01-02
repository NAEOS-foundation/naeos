// Copyright 2027 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

var (
	ErrBindingNotFound     = errors.New("principal-agent binding not found")
	ErrBindingDisabled     = errors.New("principal-agent binding disabled")
	ErrBindingRevoked      = errors.New("principal-agent binding revoked")
	ErrBindingExpired      = errors.New("principal-agent binding expired")
	ErrBindingNotEffective = errors.New("principal-agent binding not yet effective")
	ErrBindingConflict     = errors.New("principal-agent binding conflict")
	ErrBindingIntegrity    = errors.New("principal-agent binding integrity failure")
	ErrBindingUnavailable  = errors.New("principal-agent binding repository unavailable")
)

// PrincipalAgentBinding is the immutable result of resolving a canonical
// principal against the current persisted binding projection.
type PrincipalAgentBinding struct {
	BindingID                 string
	Revision                  int64
	CanonicalBindingID        string
	Issuer                    string
	Audience                  string
	TokenProfileID            string
	PrincipalKind             string
	SubjectID                 string
	ClientID                  string
	BindingProfileVersion     uint64
	AuthenticatedProfileVersion uint64
	AgentID                   string
	Status                    string
	EffectiveFrom             time.Time
	ExpiresAt                 *time.Time
	RevokedAt                 *time.Time
	EvidenceRef               string
	EvidenceDigest            string
}

// PrincipalAgentBindingEvidenceVerifier must resolve the exact immutable
// evidence_ref revision and verify its canonical payload digest. A mutable
// alias or an unverifiable evidence object must fail closed.
type PrincipalAgentBindingEvidenceVerifier interface {
	VerifyPrincipalAgentBindingEvidence(context.Context, PrincipalAgentBinding) error
}

type PrincipalAgentBindingRepository interface {
	ResolveActive(context.Context, api.CanonicalPrincipal, time.Time) (PrincipalAgentBinding, error)
}

type PostgresPrincipalAgentBindingRepository struct {
	db       *sql.DB
	evidence PrincipalAgentBindingEvidenceVerifier
}

func NewPostgresPrincipalAgentBindingRepository(
	db *sql.DB,
	evidence PrincipalAgentBindingEvidenceVerifier,
) (*PostgresPrincipalAgentBindingRepository, error) {
	if db == nil || evidence == nil {
		return nil, ErrBindingUnavailable
	}
	return &PostgresPrincipalAgentBindingRepository{db: db, evidence: evidence}, nil
}

func (r *PostgresPrincipalAgentBindingRepository) ResolveActive(
	ctx context.Context,
	principal api.CanonicalPrincipal,
	now time.Time,
) (PrincipalAgentBinding, error) {
	if ctx == nil || ctx.Err() != nil {
		if ctx != nil {
			return PrincipalAgentBinding{}, ctx.Err()
		}
		return PrincipalAgentBinding{}, ErrBindingUnavailable
	}
	if r == nil || r.db == nil || r.evidence == nil {
		return PrincipalAgentBinding{}, ErrBindingUnavailable
	}
	canonicalID := principal.BindingID()
	if !principal.Valid() || canonicalID == "" {
		return PrincipalAgentBinding{}, ErrBindingIntegrity
	}
	if now.IsZero() {
		return PrincipalAgentBinding{}, ErrBindingIntegrity
	}
	now = now.UTC()

	const columns = `binding_id::text, revision, canonical_binding_id,
		issuer, audience, token_profile_id, principal_kind, subject_id, client_id,
		profile_version_at_bind, agent_id, status, effective_from, expires_at,
		revoked_at, evidence_ref, evidence_digest`
	const identityPredicate = `issuer = $1 AND audience = $2 AND token_profile_id = $3
		AND principal_kind = $4 AND subject_id = $5 AND client_id = $6`
	args := []any{
		principal.Issuer(), principal.Audience(), principal.ProfileID(),
		string(principal.Kind()), principal.SubjectID(), principal.ClientID(),
	}

	// Active rows are unique by the database's six-part partial unique index.
	// Historical rows are consulted only to return the correct typed denial.
	query := `SELECT ` + columns + ` FROM naeos_control_plane.principal_agent_bindings_current
		WHERE ` + identityPredicate + ` AND status = 'active' LIMIT 2`
	binding, count, err := scanPrincipalAgentBinding(r.db.QueryContext(ctx, query, args...))
	if err != nil {
		return PrincipalAgentBinding{}, err
	}
	if count > 1 {
		return PrincipalAgentBinding{}, ErrBindingConflict
	}
	if count == 0 {
		historyQuery := `SELECT ` + columns + ` FROM naeos_control_plane.principal_agent_bindings_current
			WHERE ` + identityPredicate + ` ORDER BY updated_at DESC LIMIT 2`
		binding, count, err = scanPrincipalAgentBinding(r.db.QueryContext(ctx, historyQuery, args...))
		if err != nil {
			return PrincipalAgentBinding{}, err
		}
		if count == 0 {
			return PrincipalAgentBinding{}, ErrBindingNotFound
		}
		if count > 1 && binding.Status == "active" {
			return PrincipalAgentBinding{}, ErrBindingConflict
		}
		switch binding.Status {
		case "disabled":
			return PrincipalAgentBinding{}, ErrBindingDisabled
		case "revoked":
			return PrincipalAgentBinding{}, ErrBindingRevoked
		default:
			return PrincipalAgentBinding{}, ErrBindingConflict
		}
	}

	if binding.CanonicalBindingID != canonicalID ||
		binding.Issuer != principal.Issuer() ||
		binding.Audience != principal.Audience() ||
		binding.TokenProfileID != principal.ProfileID() ||
		binding.PrincipalKind != string(principal.Kind()) ||
		binding.SubjectID != principal.SubjectID() ||
		binding.ClientID != principal.ClientID() ||
		binding.BindingID == "" || binding.Revision < 1 ||
		binding.AgentID == "" || binding.AgentID != trimExact(binding.AgentID) ||
		binding.EvidenceRef == "" || binding.EvidenceRef == "latest" {
		return PrincipalAgentBinding{}, ErrBindingIntegrity
	}
	binding.AuthenticatedProfileVersion = principal.ProfileVersion()

	if now.Before(binding.EffectiveFrom) {
		return PrincipalAgentBinding{}, ErrBindingNotEffective
	}
	if binding.ExpiresAt != nil && !now.Before(*binding.ExpiresAt) {
		return PrincipalAgentBinding{}, ErrBindingExpired
	}
	if binding.Status != "active" || binding.RevokedAt != nil {
		return PrincipalAgentBinding{}, ErrBindingIntegrity
	}
	if err := r.evidence.VerifyPrincipalAgentBindingEvidence(ctx, binding); err != nil {
		return PrincipalAgentBinding{}, fmt.Errorf("%w: evidence verification failed: %v", ErrBindingIntegrity, err)
	}
	return binding, nil
}

func trimExact(value string) string {
	return strings.TrimSpace(value)
}

type principalBindingScanner interface {
	Scan(...any) error
}

func scanPrincipalAgentBinding(rows *sql.Rows, queryErr error) (PrincipalAgentBinding, int, error) {
	if queryErr != nil {
		return PrincipalAgentBinding{}, 0, postgresBindingError(queryErr)
	}
	defer rows.Close()
	var result PrincipalAgentBinding
	count := 0
	for rows.Next() {
		var expiresAt, revokedAt sql.NullTime
		var profileVersion int64
		var binding PrincipalAgentBinding
		if err := rows.Scan(
			&binding.BindingID, &binding.Revision, &binding.CanonicalBindingID,
			&binding.Issuer, &binding.Audience, &binding.TokenProfileID, &binding.PrincipalKind,
			&binding.SubjectID, &binding.ClientID, &profileVersion, &binding.AgentID,
			&binding.Status, &binding.EffectiveFrom, &expiresAt, &revokedAt,
			&binding.EvidenceRef, &binding.EvidenceDigest,
		); err != nil {
			return PrincipalAgentBinding{}, 0, postgresBindingError(err)
		}
		if profileVersion < 1 {
			return PrincipalAgentBinding{}, 0, ErrBindingIntegrity
		}
		binding.BindingProfileVersion = uint64(profileVersion)
		binding.EffectiveFrom = binding.EffectiveFrom.UTC()
		if expiresAt.Valid {
			value := expiresAt.Time.UTC()
			binding.ExpiresAt = &value
		}
		if revokedAt.Valid {
			value := revokedAt.Time.UTC()
			binding.RevokedAt = &value
		}
		count++
		if count == 1 {
			result = binding
		}
	}
	if err := rows.Err(); err != nil {
		return PrincipalAgentBinding{}, 0, postgresBindingError(err)
	}
	return result, count, nil
}

func postgresBindingError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBindingNotFound
	}
	return fmt.Errorf("%w: %v", ErrBindingUnavailable, err)
}
