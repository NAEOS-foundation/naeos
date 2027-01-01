// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

var (
	ErrPrincipalBindingNotFound    = errors.New("principal-agent binding not found")
	ErrPrincipalBindingInactive    = errors.New("principal-agent binding is not active")
	ErrPrincipalBindingAmbiguous   = errors.New("principal-agent binding is ambiguous")
	ErrPrincipalBindingUnavailable = errors.New("principal-agent binding repository unavailable")
	ErrPrincipalBindingInvalid     = errors.New("canonical principal and exact agent ID are required")
)

// AgentBinding is the persisted association between one verified canonical
// principal and one NAEOS agent. It conveys no authority beyond target binding.
type AgentBinding struct {
	BindingID               string
	AgentID                 string
	Status                  string
	Version                 int64
	ProfileVersionAtBinding uint64
}

// PrincipalBindingRepository resolves an exact principal-to-agent association.
// Implementations must fail closed on missing, inactive, ambiguous, or unavailable data.
type PrincipalBindingRepository interface {
	ResolveAgentBinding(context.Context, api.CanonicalPrincipal, string) (AgentBinding, error)
}

type PostgresPrincipalBindingRepository struct {
	db *sql.DB
}

func NewPostgresPrincipalBindingRepository(db *sql.DB) (*PostgresPrincipalBindingRepository, error) {
	if db == nil {
		return nil, ErrPrincipalBindingUnavailable
	}
	return &PostgresPrincipalBindingRepository{db: db}, nil
}

// ResolveAgentBinding deliberately ignores caller-supplied identity fields:
// CanonicalPrincipal can only be populated by the verified identity adapter.
// The agent ID is an exact target selector, never evidence of authority.
func (r *PostgresPrincipalBindingRepository) ResolveAgentBinding(
	ctx context.Context,
	principal api.CanonicalPrincipal,
	agentID string,
) (AgentBinding, error) {
	if r == nil || r.db == nil {
		return AgentBinding{}, ErrPrincipalBindingUnavailable
	}
	if !principal.Valid() || agentID == "" || agentID != strings.TrimSpace(agentID) {
		return AgentBinding{}, ErrPrincipalBindingInvalid
	}

	const query = `SELECT binding_id, agent_id, status, version, profile_version_at_binding
		FROM naeos_control_plane.principal_agent_bindings
		WHERE issuer = $1
		  AND audience = $2
		  AND token_profile_id = $3
		  AND principal_kind = $4
		  AND subject_id = $5
		  AND client_id = $6
		  AND agent_id = $7
		  AND status IN ('active', 'suspended')
		LIMIT 2`

	rows, err := r.db.QueryContext(ctx, query,
		principal.Issuer(),
		principal.Audience(),
		principal.ProfileID(),
		string(principal.Kind()),
		principal.SubjectID(),
		principal.ClientID(),
		agentID,
	)
	if err != nil {
		return AgentBinding{}, ErrPrincipalBindingUnavailable
	}
	defer rows.Close()

	var binding AgentBinding
	count := 0
	for rows.Next() {
		count++
		if count > 1 {
			return AgentBinding{}, ErrPrincipalBindingAmbiguous
		}
		if err := rows.Scan(
			&binding.BindingID,
			&binding.AgentID,
			&binding.Status,
			&binding.Version,
			&binding.ProfileVersionAtBinding,
		); err != nil {
			return AgentBinding{}, ErrPrincipalBindingUnavailable
		}
	}
	if err := rows.Err(); err != nil {
		return AgentBinding{}, ErrPrincipalBindingUnavailable
	}
	if count == 0 {
		return AgentBinding{}, ErrPrincipalBindingNotFound
	}
	if binding.Status != "active" {
		return AgentBinding{}, ErrPrincipalBindingInactive
	}
	return binding, nil
}
