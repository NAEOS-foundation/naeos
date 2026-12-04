// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/identity"
)

// CanonicalPrincipal is an opaque result of cryptographic token validation
// and trusted profile resolution. Its fields are intentionally unexported so
// other packages cannot forge a non-zero canonical identity value.
type CanonicalPrincipal struct {
	issuer           string
	audience         string
	profileID        string
	profileVersion   uint64
	kind             identity.PrincipalKind
	subjectID        string
	clientID         string
	subjectSemantics identity.SubjectSemantics
}

// Valid reports whether this value contains the minimum canonical identity
// provenance required by downstream authorization code.
func (p CanonicalPrincipal) Valid() bool {
	return p.issuer != "" && p.audience != "" && p.profileID != "" &&
		p.profileVersion != 0 && p.subjectID != ""
}

func (p CanonicalPrincipal) Issuer() string { return p.issuer }
func (p CanonicalPrincipal) Audience() string { return p.audience }
func (p CanonicalPrincipal) ProfileID() string { return p.profileID }
func (p CanonicalPrincipal) ProfileVersion() uint64 { return p.profileVersion }
func (p CanonicalPrincipal) Kind() identity.PrincipalKind { return p.kind }
func (p CanonicalPrincipal) SubjectID() string { return p.subjectID }
func (p CanonicalPrincipal) ClientID() string { return p.clientID }
func (p CanonicalPrincipal) SubjectSemantics() identity.SubjectSemantics { return p.subjectSemantics }

var ErrCanonicalPrincipalInvalid = errors.New("verified token does not satisfy canonical identity profile")

// ValidateAndResolvePrincipal accepts only the raw bearer credential. It
// performs cryptographic JWT validation itself before resolving trusted
// profile configuration; callers cannot supply a claims DTO as proof of
// verification.
func (v *JWKSValidator) ValidateAndResolvePrincipal(
	ctx context.Context,
	token string,
	registry *identity.TokenProfileRegistry,
) (CanonicalPrincipal, error) {
	if v == nil || registry == nil {
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	claims, err := v.Validate(ctx, token)
	if err != nil || claims == nil {
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	if len(claims.Audiences) != 1 {
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	profile, err := registry.Resolve(claims.Issuer, claims.Audiences[0], time.Now().UTC())
	if err != nil {
		return CanonicalPrincipal{}, err
	}
	// The selected profile and the validator must share the same trust anchors.
	// A profile cannot redirect validation to a caller-selected JWKS endpoint.
	if profile.Issuer != v.issuer || profile.Audience != v.audience || profile.JWKSURL != v.url ||
		!identityProfileAllowsAlgorithm(profile.AllowedAlgorithms, claims.Algorithm) ||
		(claims.Sub == "" || hasCanonicalSurroundingWhitespace(claims.Sub)) {
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	clientID := claims.ClientID
	switch profile.ClientIDRule {
	case identity.ClientIDRequired:
		if clientID == "" || hasCanonicalSurroundingWhitespace(clientID) {
			return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
		}
	case identity.ClientIDOptional:
		if hasCanonicalSurroundingWhitespace(clientID) {
			return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
		}
	case identity.ClientIDForbidden:
		if clientID != "" {
			return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
		}
	default:
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}

	return CanonicalPrincipal{
		issuer:           profile.Issuer,
		audience:         profile.Audience,
		profileID:        profile.ID,
		profileVersion:   profile.Version,
		kind:             profile.PrincipalKind,
		subjectID:        claims.Sub,
		clientID:         clientID,
		subjectSemantics: profile.SubjectSemantics,
	}, nil
}

func identityProfileAllowsAlgorithm(allowed []string, algorithm string) bool {
	for _, candidate := range allowed {
		if candidate == algorithm {
			return true
		}
	}
	return false
}

func hasCanonicalSurroundingWhitespace(value string) bool {
	return value != strings.TrimSpace(value)
}
