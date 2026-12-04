// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package identity contains side-effect-free trust-profile and canonical
// principal primitives. It does not validate JWT signatures or grant authority.
package identity

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

var (
	ErrInvalidProfile   = errors.New("invalid token profile")
	ErrProfileNotFound  = errors.New("token profile not found")
	ErrProfileAmbiguous = errors.New("token profile is ambiguous")
	ErrProfileInactive  = errors.New("token profile is inactive or outside its validity window")
	ErrInvalidClaims    = errors.New("verified identity claims do not satisfy token profile")
)

type PrincipalKind string

const (
	PrincipalHuman    PrincipalKind = "human"
	PrincipalService  PrincipalKind = "service"
	PrincipalWorkload PrincipalKind = "workload"
)

type SubjectSemantics string

const (
	SubjectUser             SubjectSemantics = "user_subject"
	SubjectServicePrincipal SubjectSemantics = "service_principal_subject"
	SubjectWorkload         SubjectSemantics = "workload_subject"
)

type ClientIDRule string

const (
	ClientIDRequired  ClientIDRule = "required"
	ClientIDOptional  ClientIDRule = "optional"
	ClientIDForbidden ClientIDRule = "forbidden"
)

// TokenProfile is trusted configuration. Callers must never construct or
// override it from JWT claims or request fields.
type TokenProfile struct {
	ID                string
	Version           uint64
	Issuer            string
	Audience          string
	JWKSURL           string
	AllowedAlgorithms []string
	PrincipalKind     PrincipalKind
	SubjectSemantics  SubjectSemantics
	ClientIDRule      ClientIDRule
	Active            bool
	NotBefore         time.Time
	ExpiresAt         time.Time
}

type profileKey struct {
	issuer   string
	audience string
}

// TokenProfileRegistry is immutable after construction. It contains only
// deployment-governed profiles; it has no registration or mutation methods.
type TokenProfileRegistry struct {
	profiles map[profileKey][]TokenProfile
}

func NewTokenProfileRegistry(profiles []TokenProfile) (*TokenProfileRegistry, error) {
	registry := &TokenProfileRegistry{profiles: make(map[profileKey][]TokenProfile, len(profiles))}
	seenIDs := make(map[string]struct{}, len(profiles))
	activeKeys := make(map[profileKey]struct{}, len(profiles))
	for _, input := range profiles {
		profile := cloneProfile(input)
		if err := validateProfile(profile); err != nil {
			return nil, err
		}
		idVersion := fmt.Sprintf("%s@%d", profile.ID, profile.Version)
		if _, exists := seenIDs[idVersion]; exists {
			return nil, fmt.Errorf("%w: duplicate profile id/version", ErrInvalidProfile)
		}
		seenIDs[idVersion] = struct{}{}

		key := profileKey{issuer: profile.Issuer, audience: profile.Audience}
		if profile.Active {
			if _, exists := activeKeys[key]; exists {
				return nil, ErrProfileAmbiguous
			}
			activeKeys[key] = struct{}{}
		}
		registry.profiles[key] = append(registry.profiles[key], profile)
	}
	return registry, nil
}

// Resolve requires an exact issuer/audience match and exactly one active
// profile whose validity interval contains now. It performs no normalization.
func (r *TokenProfileRegistry) Resolve(issuer, audience string, now time.Time) (TokenProfile, error) {
	if r == nil || issuer == "" || audience == "" || hasSurroundingWhitespace(issuer) || hasSurroundingWhitespace(audience) {
		return TokenProfile{}, ErrProfileNotFound
	}
	profiles := r.profiles[profileKey{issuer: issuer, audience: audience}]
	if len(profiles) == 0 {
		return TokenProfile{}, ErrProfileNotFound
	}
	var selected *TokenProfile
	for i := range profiles {
		profile := &profiles[i]
		if !profile.Active || (!profile.NotBefore.IsZero() && now.Before(profile.NotBefore)) ||
			(!profile.ExpiresAt.IsZero() && !now.Before(profile.ExpiresAt)) {
			continue
		}
		if selected != nil {
			return TokenProfile{}, ErrProfileAmbiguous
		}
		selected = profile
	}
	if selected == nil {
		return TokenProfile{}, ErrProfileInactive
	}
	return cloneProfile(*selected), nil
}

// VerifiedClaims is a transport DTO for claims already validated by a trusted
// JWT validator. Its fields are caller-constructible and are NOT proof of
// verification: only the adapter immediately downstream of signature and
// registered-claim validation may populate it. Never populate it from decoded
// unverified claims, request fields, or caller-controlled metadata.
// PrincipalKindClaim is deliberately ignored: principal kind comes from profile.
type VerifiedClaims struct {
	Issuer             string
	Audiences          []string
	Subject            string
	ClientID           string
	Algorithm          string
	PrincipalKindClaim string
}

type CanonicalPrincipal struct {
	Issuer           string
	Audience         string
	ProfileID        string
	ProfileVersion   uint64
	Kind             PrincipalKind
	SubjectID        string
	ClientID         string
	SubjectSemantics SubjectSemantics
}

// ResolvePrincipal resolves the trusted profile and derives the canonical
// principal in one operation. Claims must already have a verified signature.
// Exactly one audience is required to prevent cross-service token reuse.
func (r *TokenProfileRegistry) ResolvePrincipal(claims VerifiedClaims, now time.Time) (CanonicalPrincipal, error) {
	if len(claims.Audiences) != 1 {
		return CanonicalPrincipal{}, ErrInvalidClaims
	}
	profile, err := r.Resolve(claims.Issuer, claims.Audiences[0], now)
	if err != nil {
		return CanonicalPrincipal{}, err
	}
	if !contains(profile.AllowedAlgorithms, claims.Algorithm) || claims.Subject == "" ||
		hasSurroundingWhitespace(claims.Subject) {
		return CanonicalPrincipal{}, ErrInvalidClaims
	}

	clientID := claims.ClientID
	switch profile.ClientIDRule {
	case ClientIDRequired:
		if clientID == "" || hasSurroundingWhitespace(clientID) {
			return CanonicalPrincipal{}, ErrInvalidClaims
		}
	case ClientIDOptional:
		if hasSurroundingWhitespace(clientID) {
			return CanonicalPrincipal{}, ErrInvalidClaims
		}
	case ClientIDForbidden:
		if clientID != "" {
			return CanonicalPrincipal{}, ErrInvalidClaims
		}
	default:
		return CanonicalPrincipal{}, ErrInvalidProfile
	}

	return CanonicalPrincipal{
		Issuer:           profile.Issuer,
		Audience:         profile.Audience,
		ProfileID:        profile.ID,
		ProfileVersion:   profile.Version,
		Kind:             profile.PrincipalKind,
		SubjectID:        claims.Subject,
		ClientID:         clientID,
		SubjectSemantics: profile.SubjectSemantics,
	}, nil
}

func validateProfile(profile TokenProfile) error {
	if profile.ID == "" || hasSurroundingWhitespace(profile.ID) || profile.Version == 0 ||
		!validHTTPSURL(profile.Issuer) || profile.Audience == "" || hasSurroundingWhitespace(profile.Audience) ||
		!validHTTPSURL(profile.JWKSURL) || !validPrincipalKind(profile.PrincipalKind) ||
		!validSubjectSemantics(profile.SubjectSemantics) ||
		!validPrincipalSubjectSemantics(profile.PrincipalKind, profile.SubjectSemantics) ||
		!validClientIDRule(profile.ClientIDRule) {
		return ErrInvalidProfile
	}
	if !profile.ExpiresAt.IsZero() && !profile.NotBefore.IsZero() && !profile.ExpiresAt.After(profile.NotBefore) {
		return ErrInvalidProfile
	}
	if len(profile.AllowedAlgorithms) == 0 {
		return ErrInvalidProfile
	}
	seen := make(map[string]struct{}, len(profile.AllowedAlgorithms))
	for _, algorithm := range profile.AllowedAlgorithms {
		// These are the only algorithms currently supported by the repository's
		// JWKS validator. New algorithms require a separately reviewed validator change.
		if algorithm != "RS256" && algorithm != "ES256" {
			return ErrInvalidProfile
		}
		if _, exists := seen[algorithm]; exists {
			return ErrInvalidProfile
		}
		seen[algorithm] = struct{}{}
	}
	return nil
}

func validHTTPSURL(value string) bool {
	if value == "" || hasSurroundingWhitespace(value) {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" &&
		parsed.User == nil && parsed.Fragment == ""
}

func hasSurroundingWhitespace(value string) bool {
	return value != strings.TrimSpace(value)
}

func validPrincipalKind(kind PrincipalKind) bool {
	return kind == PrincipalHuman || kind == PrincipalService || kind == PrincipalWorkload
}

func validSubjectSemantics(value SubjectSemantics) bool {
	return value == SubjectUser || value == SubjectServicePrincipal || value == SubjectWorkload
}

// validPrincipalSubjectSemantics prevents a trusted profile from assigning
// subject semantics that contradict its configured principal classification.
func validPrincipalSubjectSemantics(kind PrincipalKind, semantics SubjectSemantics) bool {
	switch kind {
	case PrincipalHuman:
		return semantics == SubjectUser
	case PrincipalService:
		return semantics == SubjectServicePrincipal
	case PrincipalWorkload:
		return semantics == SubjectWorkload
	default:
		return false
	}
}

func validClientIDRule(value ClientIDRule) bool {
	return value == ClientIDRequired || value == ClientIDOptional || value == ClientIDForbidden
}

func contains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func cloneProfile(profile TokenProfile) TokenProfile {
	profile.AllowedAlgorithms = append([]string(nil), profile.AllowedAlgorithms...)
	return profile
}
