// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"database/sql"
	"strings"
)

// PrincipalAgentBindingRepository resolves a verified JWT identity to one
// explicitly provisioned NAEOS agent. Implementations must fail closed.
type PrincipalAgentBindingRepository interface {
	ResolveAgent(context.Context, string, string, string) (string, error)
}

// PostgresPrincipalAgentBindingRepository performs exact issuer, sub, and
// client_id matching. Empty client_id is an exact value, never a wildcard.
type PostgresPrincipalAgentBindingRepository struct {
	db *sql.DB
}

func NewPostgresPrincipalAgentBindingRepository(db *sql.DB) *PostgresPrincipalAgentBindingRepository {
	return &PostgresPrincipalAgentBindingRepository{db: db}
}

func (r *PostgresPrincipalAgentBindingRepository) ResolveAgent(
	ctx context.Context, issuer, subject, clientID string,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if r == nil || r.db == nil {
		return "", ErrRepositoryUnavailable
	}
	// Identity tuple values are opaque, byte-exact lookup keys. Reject
	// surrounding whitespace rather than silently normalizing the identity.
	if issuer != strings.TrimSpace(issuer) ||
		subject != strings.TrimSpace(subject) ||
		clientID != strings.TrimSpace(clientID) ||
		issuer == "" || subject == "" {
		return "", ErrRepositoryConflict
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT agent_id
		FROM naeos_control_plane.principal_agent_bindings
		WHERE issuer = $1
		  AND subject_id = $2
		  AND client_id = $3
		  AND status = 'active'
		  AND valid_from <= now()
		  AND (valid_until IS NULL OR valid_until > now())
		ORDER BY binding_id
		LIMIT 2`, issuer, subject, clientID)
	if err != nil {
		return "", postgresRepositoryError(err)
	}
	defer rows.Close()

	var agentID string
	count := 0
	for rows.Next() {
		var candidate string
		if err := rows.Scan(&candidate); err != nil {
			return "", postgresRepositoryError(err)
		}
		count++
		if count == 1 {
			agentID = strings.TrimSpace(candidate)
		}
	}
	if err := rows.Err(); err != nil {
		return "", postgresRepositoryError(err)
	}
	switch count {
	case 0:
		return "", ErrRepositoryNotFound
	case 1:
		if agentID == "" {
			return "", ErrRepositoryIntegrity
		}
		return agentID, nil
	default:
		return "", ErrRepositoryIntegrity
	}
}

// Compile-time assertion: the PostgreSQL implementation satisfies the resolver contract.
var _ PrincipalAgentBindingRepository = (*PostgresPrincipalAgentBindingRepository)(nil)
