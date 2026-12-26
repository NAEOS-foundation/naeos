// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/NAEOS-foundation/naeos/internal/identity"
)

func testCanonicalRegistry(t *testing.T, mutate func(*identity.TokenProfile)) *identity.TokenProfileRegistry {
	t.Helper()
	profile := identity.TokenProfile{
		ID:                "supabase-service-v1",
		Version:           1,
		Issuer:            "https://issuer.example",
		Audience:          "naeos-core",
		JWKSURL:           "https://issuer.example/jwks",
		AllowedAlgorithms: []string{"RS256"},
		PrincipalKind:     identity.PrincipalService,
		SubjectSemantics:  identity.SubjectServicePrincipal,
		ClientIDRule:      identity.ClientIDOptional,
		Active:            true,
	}
	if mutate != nil {
		mutate(&profile)
	}
	registry, err := identity.NewTokenProfileRegistry([]identity.TokenProfile{profile})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	return registry
}

func profiledTestValidator(t *testing.T, validator *JWKSValidator, mutate func(*identity.TokenProfile)) *ProfiledJWKSValidator {
	t.Helper()
	return &ProfiledJWKSValidator{
		validator: validator,
		registry:  testCanonicalRegistry(t, mutate),
	}
}

func TestCanonicalPrincipalZeroValueIsInvalid(t *testing.T) {
	var principal CanonicalPrincipal
	if principal.Valid() {
		t.Fatal("zero-value canonical principal must not be considered valid")
	}
}

func TestJWKSValidatorValidateAndResolvePrincipalUsesVerifiedTokenAndTrustedProfile(t *testing.T) {
	validator, key := newTestJWKSValidator(t)
	claims := defaultTestServiceClaims()
	claims.Subject = "service:naeos-core"
	claims.ClientID = "oauth-client-01"
	claims.PrincipalKind = "human"
	token := makeTestServiceToken(t, key, claims)

	profiled := profiledTestValidator(t, validator, nil)
	principal, err := profiled.ValidateAndResolvePrincipal(context.Background(), token)
	if err != nil {
		t.Fatalf("ValidateAndResolvePrincipal: %v", err)
	}
	if !principal.Valid() || principal.Kind() != identity.PrincipalService {
		t.Fatalf("principal kind = %q; want trusted profile kind %q", principal.Kind(), identity.PrincipalService)
	}
	if principal.SubjectID() != claims.Subject || principal.ClientID() != claims.ClientID {
		t.Fatalf("subject/client identity not preserved: %+v", principal)
	}
	if principal.ProfileID() != "supabase-service-v1" || principal.ProfileVersion() != 1 {
		t.Fatalf("profile provenance missing: %+v", principal)
	}
}

func TestJWKSValidatorValidateAndResolvePrincipalRejectsUnverifiedOrAmbiguousTokens(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*testServiceClaims)
	}{
		{name: "multiple audiences", mutate: func(c *testServiceClaims) { c.Audience = []string{"naeos-core", "other-api"} }},
		{name: "missing subject", mutate: func(c *testServiceClaims) { c.Subject = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			validator, key := newTestJWKSValidator(t)
			claims := defaultTestServiceClaims()
			tc.mutate(&claims)
			token := makeTestServiceToken(t, key, claims)
			if _, err := profiledTestValidator(t, validator, nil).ValidateAndResolvePrincipal(context.Background(), token); !errors.Is(err, ErrCanonicalPrincipalInvalid) {
				t.Fatalf("ValidateAndResolvePrincipal error = %v; want ErrCanonicalPrincipalInvalid", err)
			}
		})
	}

	t.Run("invalid signature", func(t *testing.T) {
		validator, key := newTestJWKSValidator(t)
		token := makeTestServiceToken(t, key, defaultTestServiceClaims())
		parts := strings.Split(token, ".")
		signature := []byte(parts[2])
		if signature[0] == 'A' {
			signature[0] = 'B'
		} else {
			signature[0] = 'A'
		}
		parts[2] = string(signature)
		if _, err := profiledTestValidator(t, validator, nil).ValidateAndResolvePrincipal(context.Background(), strings.Join(parts, ".")); err == nil {
			t.Fatal("accepted token with invalid signature")
		}
	})
}

func TestJWKSValidatorValidateAndResolvePrincipalEnforcesTrustedProfileRules(t *testing.T) {
	t.Run("required client id", func(t *testing.T) {
		validator, key := newTestJWKSValidator(t)
		token := makeTestServiceToken(t, key, defaultTestServiceClaims())
		profiled := profiledTestValidator(t, validator, func(profile *identity.TokenProfile) {
			profile.ClientIDRule = identity.ClientIDRequired
		})
		if _, err := profiled.ValidateAndResolvePrincipal(context.Background(), token); !errors.Is(err, ErrCanonicalPrincipalInvalid) {
			t.Fatalf("error = %v; want ErrCanonicalPrincipalInvalid", err)
		}
	})

	t.Run("profile JWKS endpoint must match validator trust anchor", func(t *testing.T) {
		validator, key := newTestJWKSValidator(t)
		token := makeTestServiceToken(t, key, defaultTestServiceClaims())
		profiled := profiledTestValidator(t, validator, func(profile *identity.TokenProfile) {
			profile.JWKSURL = "https://other.example/jwks"
		})
		if _, err := profiled.ValidateAndResolvePrincipal(context.Background(), token); !errors.Is(err, ErrCanonicalPrincipalInvalid) {
			t.Fatalf("error = %v; want ErrCanonicalPrincipalInvalid", err)
		}
	})

	t.Run("forbidden client id", func(t *testing.T) {
		validator, key := newTestJWKSValidator(t)
		claims := defaultTestServiceClaims()
		claims.ClientID = "oauth-client-01"
		token := makeTestServiceToken(t, key, claims)
		profiled := profiledTestValidator(t, validator, func(profile *identity.TokenProfile) {
			profile.ClientIDRule = identity.ClientIDForbidden
		})
		if _, err := profiled.ValidateAndResolvePrincipal(context.Background(), token); !errors.Is(err, ErrCanonicalPrincipalInvalid) {
			t.Fatalf("error = %v; want ErrCanonicalPrincipalInvalid", err)
		}
	})

	t.Run("future profile activation uses server time", func(t *testing.T) {
		validator, key := newTestJWKSValidator(t)
		token := makeTestServiceToken(t, key, defaultTestServiceClaims())
		profiled := profiledTestValidator(t, validator, func(profile *identity.TokenProfile) {
			profile.NotBefore = time.Now().Add(time.Hour)
		})
		if _, err := profiled.ValidateAndResolvePrincipal(context.Background(), token); !errors.Is(err, identity.ErrProfileInactive) {
			t.Fatalf("error = %v; want ErrProfileInactive", err)
		}
	})

	t.Run("profile algorithm allowlist", func(t *testing.T) {
		validator, key := newTestJWKSValidator(t)
		token := makeTestServiceToken(t, key, defaultTestServiceClaims())
		profiled := profiledTestValidator(t, validator, func(profile *identity.TokenProfile) {
			profile.AllowedAlgorithms = []string{"ES256"}
		})
		if _, err := profiled.ValidateAndResolvePrincipal(context.Background(), token); !errors.Is(err, ErrCanonicalPrincipalInvalid) {
			t.Fatalf("error = %v; want ErrCanonicalPrincipalInvalid", err)
		}
	})
}

func TestJWKSValidatorValidateAndResolveHumanOperatorProfile(t *testing.T) {
	validator, key := newTestJWKSValidator(t)
	claims := defaultTestServiceClaims()
	claims.Subject = "operator-123"
	claims.ClientID = "operator-console"
	token := makeTestServiceToken(t, key, claims)

	profiled := profiledTestValidator(t, validator, func(profile *identity.TokenProfile) {
		profile.ID = "human-oidc-v1"
		profile.PrincipalKind = identity.PrincipalHuman
		profile.SubjectSemantics = identity.SubjectUser
		profile.ClientIDRule = identity.ClientIDOptional
	})
	principal, err := profiled.ValidateAndResolvePrincipal(context.Background(), token)
	if err != nil {
		t.Fatalf("ValidateAndResolvePrincipal: %v", err)
	}
	if !principal.Valid() ||
		principal.Kind() != identity.PrincipalHuman ||
		principal.SubjectSemantics() != identity.SubjectUser {
		t.Fatalf("principal = %+v; want verified human/user identity", principal)
	}
	if principal.Issuer() != claims.Issuer ||
		principal.Audience() != claims.Audience[0] ||
		principal.ProfileID() != "human-oidc-v1" ||
		principal.ProfileVersion() != 1 ||
		principal.SubjectID() != claims.Subject ||
		principal.ClientID() != claims.ClientID {
		t.Fatalf("human principal lost trusted profile or identity attributes: %+v", principal)
	}
}
