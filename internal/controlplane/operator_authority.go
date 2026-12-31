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

func hasOuterWhitespace(value string) bool {
	return value != strings.TrimSpace(value)
}

func validRequiredIdentifier(value string) bool {
	return value != "" && !hasOuterWhitespace(value)
}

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

// Validate requires exact, non-empty identifiers for the fields needed to
// distinguish a verified human principal. A non-empty ClientID is also exact;
// an empty ClientID remains a meaningful, preserved value. This validates
// shape only; it does not validate a token or establish trust.
func (p CanonicalPrincipalKey) Validate() error {
	if !validRequiredIdentifier(p.Issuer) ||
		!validRequiredIdentifier(p.Audience) ||
		!validRequiredIdentifier(p.TokenProfileID) ||
		p.TokenProfileVersion == 0 ||
		!validRequiredIdentifier(p.PrincipalKind) ||
		!validRequiredIdentifier(p.SubjectID) ||
		hasOuterWhitespace(p.ClientID) {
		return fmt.Errorf("%w: canonical principal key is incomplete or non-canonical", ErrOperatorAuthorityInvalid)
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
// against a caller-supplied authoritative version and server-controlled time.
// The expected version must be loaded from the authoritative store. This
// function does not perform token validation, canonical-principal resolution,
// or an atomic final-boundary DB recheck.
func ValidateOperatorEntitlement(
	principal CanonicalPrincipalKey,
	entitlement OperatorEntitlement,
	binding ReconciliationAuthorityBinding,
	now time.Time,
	expectedVersion uint64,
) error {
	if err := principal.Validate(); err != nil {
		return err
	}
	if now.IsZero() || expectedVersion == 0 {
		return fmt.Errorf("%w: server time and authoritative entitlement version are required", ErrOperatorAuthorityInvalid)
	}
	if !validRequiredIdentifier(entitlement.ID) || entitlement.Version == 0 ||
		entitlement.Version != expectedVersion ||
		!validRequiredIdentifier(entitlement.TenantID) ||
		!validRequiredIdentifier(entitlement.Permission) ||
		!validRequiredIdentifier(entitlement.ExecutionID) ||
		!validRequiredIdentifier(entitlement.Action) ||
		!validRequiredIdentifier(entitlement.AttemptID) {
		return fmt.Errorf("%w: entitlement is incomplete, non-canonical, or stale", ErrOperatorAuthorityInvalid)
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
	if !validRequiredIdentifier(binding.TenantID) ||
		!validRequiredIdentifier(binding.ExecutionID) ||
		!validRequiredIdentifier(binding.Action) ||
		!validRequiredIdentifier(binding.AttemptID) ||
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

// ReconciliationIntentValidationContext contains values obtained by a trusted
// server-side adapter from authoritative records and its server clock. It is
// comparison input, not proof by itself that the caller or persistence layer
// is trusted.
type ReconciliationIntentValidationContext struct {
	ServerCreatedAt    time.Time
	Principal          CanonicalPrincipalKey
	EntitlementID      string
	EntitlementVersion uint64
	DecisionID         string
	Binding            ReconciliationAuthorityBinding
	EvidenceRef        string
	EvidenceSHA256     string
}

// ValidateReconciliationIntent checks payload shape, exact cross-record
// references, and equality with a server-generated creation timestamp. It does
// not persist the record, establish provenance of the context, or prove that
// evidence is authentic; those guarantees belong to the trusted writer/store.
func ValidateReconciliationIntent(
	intent ReconciliationIntent,
	context ReconciliationIntentValidationContext,
) error {
	if err := intent.Principal.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrReconciliationIntentInvalid, err)
	}
	if err := context.Principal.Validate(); err != nil {
		return fmt.Errorf("%w: trusted principal is invalid: %w", ErrReconciliationIntentInvalid, err)
	}
	if !validRequiredIdentifier(intent.ID) ||
		!validRequiredIdentifier(intent.EntitlementID) ||
		intent.EntitlementVersion == 0 ||
		!validRequiredIdentifier(intent.DecisionID) ||
		!validRequiredIdentifier(intent.Binding.TenantID) ||
		!validRequiredIdentifier(intent.Binding.ExecutionID) ||
		!validRequiredIdentifier(intent.Binding.Action) ||
		!validRequiredIdentifier(intent.Binding.AttemptID) ||
		strings.TrimSpace(intent.Rationale) == "" ||
		!validRequiredIdentifier(intent.EvidenceRef) ||
		!validRequiredIdentifier(intent.CorrelationID) ||
		!validRequiredIdentifier(intent.CausationID) ||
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
	expectedDigest, err := hex.DecodeString(context.EvidenceSHA256)
	if err != nil || len(expectedDigest) != sha256.Size ||
		strings.ToLower(context.EvidenceSHA256) != context.EvidenceSHA256 {
		return fmt.Errorf("%w: trusted evidence digest is invalid", ErrReconciliationIntentInvalid)
	}
	if context.ServerCreatedAt.IsZero() ||
		!intent.CreatedAt.Equal(context.ServerCreatedAt) ||
		!validRequiredIdentifier(context.EntitlementID) ||
		context.EntitlementVersion == 0 ||
		!validRequiredIdentifier(context.DecisionID) ||
		!validRequiredIdentifier(context.Binding.TenantID) ||
		!validRequiredIdentifier(context.Binding.ExecutionID) ||
		!validRequiredIdentifier(context.Binding.Action) ||
		!validRequiredIdentifier(context.Binding.AttemptID) ||
		!validRequiredIdentifier(context.EvidenceRef) {
		return fmt.Errorf("%w: trusted validation context is incomplete or timestamp differs", ErrReconciliationIntentInvalid)
	}
	if intent.Principal != context.Principal ||
		intent.EntitlementID != context.EntitlementID ||
		intent.EntitlementVersion != context.EntitlementVersion ||
		intent.DecisionID != context.DecisionID ||
		intent.Binding != context.Binding ||
		intent.EvidenceRef != context.EvidenceRef ||
		intent.EvidenceSHA256 != context.EvidenceSHA256 {
		return fmt.Errorf("%w: intent references do not match authoritative context", ErrReconciliationIntentInvalid)
	}
	return nil
}
