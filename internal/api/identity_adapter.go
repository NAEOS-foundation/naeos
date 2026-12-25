// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/base64"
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
	scope            string
	scopes           []string
}

func (p CanonicalPrincipal) Valid() bool {
	return p.issuer != "" && p.audience != "" && p.profileID != "" &&
		p.profileVersion != 0 && p.kind != "" && p.subjectID != "" && p.subjectSemantics != ""
}

func (p CanonicalPrincipal) Issuer() string                              { return p.issuer }
func (p CanonicalPrincipal) Audience() string                            { return p.audience }
func (p CanonicalPrincipal) ProfileID() string                           { return p.profileID }
func (p CanonicalPrincipal) ProfileVersion() uint64                      { return p.profileVersion }
func (p CanonicalPrincipal) Kind() identity.PrincipalKind                { return p.kind }
func (p CanonicalPrincipal) SubjectID() string                           { return p.subjectID }
func (p CanonicalPrincipal) ClientID() string                            { return p.clientID }
func (p CanonicalPrincipal) SubjectSemantics() identity.SubjectSemantics { return p.subjectSemantics }

// HasScope checks only scopes copied from the cryptographically verified token.
func (p CanonicalPrincipal) HasScope(expected string) bool {
	if expected == "" {
		return false
	}
	for _, scope := range strings.Fields(p.scope) {
		if scope == expected {
			return true
		}
	}
	for _, scope := range p.scopes {
		if strings.TrimSpace(scope) == expected {
			return true
		}
	}
	return false
}

// BindingID encodes the canonical issuer+subject+kind tuple without lossy
// normalization or delimiter ambiguity. It is an opaque internal principal key.
func (p CanonicalPrincipal) BindingID() string {
	if !p.Valid() {
		return ""
	}
	encode := base64.RawURLEncoding.EncodeToString
	return "naeos-principal:v1:" + encode([]byte(p.issuer)) + ":" +
		encode([]byte(p.kind)) + ":" + encode([]byte(p.subjectID))
}

var ErrCanonicalPrincipalInvalid = errors.New("verified token does not satisfy canonical identity profile")

type ProfiledJWKSValidator struct {
	validator *JWKSValidator
	registry  *identity.TokenProfileRegistry
}

func NewProfiledJWKSValidator(
	issuer string,
	audience string,
	jwksURL string,
	registry *identity.TokenProfileRegistry,
) (*ProfiledJWKSValidator, error) {
	if registry == nil {
		return nil, ErrCanonicalPrincipalInvalid
	}
	validator, err := NewJWKSValidator(issuer, audience, jwksURL)
	if err != nil {
		return nil, err
	}
	return &ProfiledJWKSValidator{validator: validator, registry: registry}, nil
}

func (v *ProfiledJWKSValidator) Warmup(ctx context.Context) error {
	if v == nil || v.validator == nil || v.registry == nil {
		return ErrCanonicalPrincipalInvalid
	}
	return v.validator.Warmup(ctx)
}

func (v *ProfiledJWKSValidator) ValidateAndResolvePrincipal(
	ctx context.Context,
	token string,
) (CanonicalPrincipal, error) {
	if v == nil || v.validator == nil || v.registry == nil {
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	claims, err := v.validator.Validate(ctx, token)
	if err != nil || claims == nil {
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	if len(claims.Audiences) != 1 {
		return CanonicalPrincipal{}, ErrCanonicalPrincipalInvalid
	}
	profile, err := v.registry.Resolve(claims.Issuer, claims.Audiences[0], time.Now().UTC())
	if err != nil {
		return CanonicalPrincipal{}, err
	}
	if profile.Issuer != v.validator.issuer || profile.Audience != v.validator.audience ||
		profile.JWKSURL != v.validator.url ||
		!identityProfileAllowsAlgorithm(profile.AllowedAlgorithms, claims.Algorithm) ||
		claims.Sub == "" || hasCanonicalSurroundingWhitespace(claims.Sub) {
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
		issuer: profile.Issuer, audience: profile.Audience,
		profileID: profile.ID, profileVersion: profile.Version,
		kind: profile.PrincipalKind, subjectID: claims.Sub,
		clientID: clientID, subjectSemantics: profile.SubjectSemantics,
		scope: claims.Scope, scopes: append([]string(nil), claims.Scopes...),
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
