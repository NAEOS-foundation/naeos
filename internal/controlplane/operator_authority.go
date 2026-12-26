// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	OperatorPrincipalHuman               = "human"
	OperatorPermissionExecutionReconcile = "naeos:operator:execution:reconcile"
)

var (
	ErrOperatorAuthorityInvalid    = errors.New("operator authority is invalid")
	ErrReconciliationIntentInvalid = errors.New("reconciliation intent is invalid")
)

// CanonicalPrincipalKey is the complete identity key resolved by the trusted
// identity adapter. Values must come from verified token/profile resolution,
// never from request fields. Empty ClientID is preserved as a meaningful value.
type CanonicalPrincipalKey struct {
	Issuer              string
	Audience            string
	TokenProfileID      string
	TokenProfileVersion uint64
	PrincipalKind       string
	SubjectID           string
	ClientID            string
}

// Validate requires the fields needed to distinguish a verified principal.
// This validates shape only; it does not validate a token or establish trust.
func (p CanonicalPrincipalKey) Validate() error {
	if strings.TrimSpace(p.Issuer) == "" ||
		strings.TrimSpace(p.Audience) == "" ||
		strings.TrimSpace(p.TokenProfileID) == "" || p.TokenProfileVersion == 0 ||
		strings.TrimSpace(p.PrincipalKind) == "" ||
		strings.TrimSpace(p.SubjectID) == "" {
		return fmt.Errorf("%w: canonical principal key is incomplete", ErrOperatorAuthorityInvalid)
	}
	if p.PrincipalKind != OperatorPrincipalHuman {
		return fmt.Errorf("%w: principal kind %q is not eligible", ErrOperatorAuthorityInvalid, p.PrincipalKind)
	}
	return nil
}

// OperatorEntitlement is an authoritative, versioned grant to perform one
// operator permission within a narrowly bound tenant and execution attempt.
// It is a data contract, not a persistence implementation.
type OperatorEntitlement struct {
	ID          string
	Version     uint64
	TenantID    string
	Principal   CanonicalPrincipalKey
	Permission  string
	ExecutionID string
	Action      string
	AttemptID   string
	Status      string
	NotBefore   time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
}

// ReconciliationAuthorityBinding is the exact target to which an entitlement
// and pre-audit intent must be bound.
type ReconciliationAuthorityBinding struct {
	TenantID    string
	ExecutionID string
	Action      string
	AttemptID   string
}

// ValidateOperatorEntitlement checks the exact authority binding and lifecycle
// at the supplied server-controlled time. It does not perform token validation,
// canonical-principal resolution, or an atomic final-boundary DB recheck.
func ValidateOperatorEntitlement(
	principal CanonicalPrincipalKey,
	entitlement OperatorEntitlement,
	binding ReconciliationAuthorityBinding,
	now time.Time,
) error {
	if err := principal.Validate(); err != nil {
		return err
	}
	if now.IsZero() {
		return fmt.Errorf("%w: server time is required", ErrOperatorAuthorityInvalid)
	}
	if strings.TrimSpace(entitlement.ID) == "" || entitlement.Version == 0 ||
		strings.TrimSpace(entitlement.TenantID) == "" ||
		strings.TrimSpace(entitlement.Permission) == "" ||
		strings.TrimSpace(entitlement.ExecutionID) == "" ||
		strings.TrimSpace(entitlement.Action) == "" ||
		strings.TrimSpace(entitlement.AttemptID) == "" {
		return fmt.Errorf("%w: entitlement is incomplete", ErrOperatorAuthorityInvalid)
	}
	if entitlement.Status != "active" || entitlement.RevokedAt != nil {
		return fmt.Errorf("%w: entitlement is not active", ErrOperatorAuthorityInvalid)
	}
	if entitlement.NotBefore.IsZero() || entitlement.ExpiresAt.IsZero() ||
		now.Before(entitlement.NotBefore) || !now.Before(entitlement.ExpiresAt) {
		return fmt.Errorf("%w: entitlement is outside its validity window", ErrOperatorAuthorityInvalid)
	}
	if entitlement.Permission != OperatorPermissionExecutionReconcile {
		return fmt.Errorf("%w: required permission is absent", ErrOperatorAuthorityInvalid)
	}
	if entitlement.Principal != principal {
		return fmt.Errorf("%w: entitlement principal does not match", ErrOperatorAuthorityInvalid)
	}
	if strings.TrimSpace(binding.TenantID) == "" ||
		strings.TrimSpace(binding.ExecutionID) == "" ||
		strings.TrimSpace(binding.Action) == "" ||
		strings.TrimSpace(binding.AttemptID) == "" ||
		entitlement.TenantID != binding.TenantID ||
		entitlement.ExecutionID != binding.ExecutionID ||
		entitlement.Action != binding.Action ||
		entitlement.AttemptID != binding.AttemptID {
		return fmt.Errorf("%w: entitlement target binding does not match", ErrOperatorAuthorityInvalid)
	}
	return nil
}

// ReconciliationIntent is the proposed durable pre-audit payload. It contains
// references and digests only; bearer tokens, secrets, and provider credentials
// must never be copied into this record.
type ReconciliationIntent struct {
	ID                 string
	Principal          CanonicalPrincipalKey
	EntitlementID      string
	EntitlementVersion uint64
	DecisionID         string
	Binding            ReconciliationAuthorityBinding
	Rationale          string
	EvidenceRef        string
	EvidenceSHA256     string
	CreatedAt          time.Time
	CorrelationID      string
	CausationID        string
}

// ValidateReconciliationIntent validates the immutable pre-audit payload shape.
// It does not persist the record or prove that evidence is authentic.
func ValidateReconciliationIntent(intent ReconciliationIntent) error {
	if err := intent.Principal.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrReconciliationIntentInvalid, err)
	}
	if strings.TrimSpace(intent.ID) == "" ||
		strings.TrimSpace(intent.EntitlementID) == "" ||
		intent.EntitlementVersion == 0 ||
		strings.TrimSpace(intent.DecisionID) == "" ||
		strings.TrimSpace(intent.Binding.TenantID) == "" ||
		strings.TrimSpace(intent.Binding.ExecutionID) == "" ||
		strings.TrimSpace(intent.Binding.Action) == "" ||
		strings.TrimSpace(intent.Binding.AttemptID) == "" ||
		strings.TrimSpace(intent.Rationale) == "" ||
		strings.TrimSpace(intent.EvidenceRef) == "" ||
		strings.TrimSpace(intent.CorrelationID) == "" ||
		strings.TrimSpace(intent.CausationID) == "" ||
		intent.CreatedAt.IsZero() {
		return ErrReconciliationIntentInvalid
	}
	if len(intent.Rationale) > 1024 {
		return fmt.Errorf("%w: rationale exceeds 1024 bytes", ErrReconciliationIntentInvalid)
	}
	digest, err := hex.DecodeString(intent.EvidenceSHA256)
	if err != nil || len(digest) != sha256.Size || strings.ToLower(intent.EvidenceSHA256) != intent.EvidenceSHA256 {
		return fmt.Errorf("%w: evidence digest must be lowercase SHA-256 hex", ErrReconciliationIntentInvalid)
	}
	return nil
}
