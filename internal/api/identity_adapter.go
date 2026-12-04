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

var ErrCanonicalPrincipalInvalid = errors.New("verified token does not satisfy canonical identity profile")

// ValidateAndResolvePrincipal accepts only the raw bearer credential. It
// performs cryptographic JWT validation itself before resolving trusted
// profile configuration; callers cannot supply a claims DTO as proof of
// verification.
func (v *JWKSValidator) ValidateAndResolvePrincipal(
	ctx context.Context,
	token string,
	registry *identity.TokenProfileRegistry,
	now time.Time,
) (identity.CanonicalPrincipal, error) {
	if v == nil || registry == nil {
		return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	claims, err := v.Validate(ctx, token)
	if err != nil || claims == nil {
		return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	if len(claims.Audiences) != 1 {
		return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	if now.IsZero() {
		now = time.Now()
	}
	profile, err := registry.Resolve(claims.Issuer, claims.Audiences[0], now)
	if err != nil {
		return identity.CanonicalPrincipal{}, err
	}
	// The selected profile and the validator must share the same trust anchors.
	// A profile cannot redirect validation to a caller-selected JWKS endpoint.
	if profile.Issuer != v.issuer || profile.Audience != v.audience || profile.JWKSURL != v.url ||
		!identityProfileAllowsAlgorithm(profile.AllowedAlgorithms, claims.Algorithm) ||
		(claims.Sub == "" || hasCanonicalSurroundingWhitespace(claims.Sub)) {
		return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	clientID := claims.ClientID
	switch profile.ClientIDRule {
	case identity.ClientIDRequired:
		if clientID == "" || hasCanonicalSurroundingWhitespace(clientID) {
			return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
		}
	case identity.ClientIDOptional:
		if hasCanonicalSurroundingWhitespace(clientID) {
			return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
		}
	case identity.ClientIDForbidden:
		if clientID != "" {
			return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
		}
	default:
		return identity.CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}

	return identity.CanonicalPrincipal{
		Issuer:           profile.Issuer,
		Audience:         profile.Audience,
		ProfileID:        profile.ID,
		ProfileVersion:   profile.Version,
		Kind:             profile.PrincipalKind,
		SubjectID:        claims.Sub,
		ClientID:         clientID,
		SubjectSemantics: profile.SubjectSemantics,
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
