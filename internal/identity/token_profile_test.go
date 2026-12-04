// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"errors"
	"testing"
	"time"
)

func testProfile() TokenProfile {
	return TokenProfile{
		ID:                "supabase-service-v1",
		Version:           1,
		Issuer:            "https://identity.example.test",
		Audience:          "naeos-core",
		JWKSURL:           "https://identity.example.test/.well-known/jwks.json",
		AllowedAlgorithms: []string{"RS256"},
		PrincipalKind:     PrincipalService,
		SubjectSemantics:  SubjectServicePrincipal,
		ClientIDRule:      ClientIDRequired,
		Active:            true,
	}
}

func testClaims() VerifiedClaims {
	return VerifiedClaims{
		Issuer:    "https://identity.example.test",
		Audiences: []string{"naeos-core"},
		Subject:   "service-core-01",
		ClientID:  "oauth-client-01",
		Algorithm: "RS256",
	}
}

func TestResolvePrincipalDerivesKindFromTrustedProfile(t *testing.T) {
	registry, err := NewTokenProfileRegistry([]TokenProfile{testProfile()})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	claims := testClaims()
	claims.PrincipalKindClaim = "human"

	principal, err := registry.ResolvePrincipal(claims, time.Now())
	if err != nil {
		t.Fatalf("ResolvePrincipal: %v", err)
	}
	if principal.Kind != PrincipalService {
		t.Fatalf("Kind = %q, want trusted profile kind %q", principal.Kind, PrincipalService)
	}
	if principal.SubjectID != claims.Subject || principal.ClientID != claims.ClientID {
		t.Fatalf("principal identity fields were not preserved: %+v", principal)
	}
	if principal.ProfileID != "supabase-service-v1" || principal.ProfileVersion != 1 {
		t.Fatalf("profile provenance missing: %+v", principal)
	}
}

func TestResolveRequiresExactIssuerAndAudience(t *testing.T) {
	registry, err := NewTokenProfileRegistry([]TokenProfile{testProfile()})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	for _, claims := range []VerifiedClaims{
		func() VerifiedClaims { c := testClaims(); c.Issuer = "https://identity.example.test/"; return c }(),
		func() VerifiedClaims { c := testClaims(); c.Audiences = []string{"naeos-intelligence"}; return c }(),
		func() VerifiedClaims {
			c := testClaims()
			c.Audiences = []string{"naeos-core", "naeos-intelligence"}
			return c
		}(),
	} {
		if _, err := registry.ResolvePrincipal(claims, time.Now()); !errors.Is(err, ErrProfileNotFound) && !errors.Is(err, ErrInvalidClaims) {
			t.Fatalf("ResolvePrincipal error = %v, want exact issuer/audience rejection", err)
		}
	}
}

func TestRegistryRejectsAmbiguousActiveProfiles(t *testing.T) {
	first := testProfile()
	second := testProfile()
	second.ID = "second-profile"
	second.Version = 2
	if _, err := NewTokenProfileRegistry([]TokenProfile{first, second}); !errors.Is(err, ErrProfileAmbiguous) {
		t.Fatalf("NewTokenProfileRegistry error = %v, want ErrProfileAmbiguous", err)
	}
}

func TestResolveRejectsInactiveAndExpiredProfiles(t *testing.T) {
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	inactive := testProfile()
	inactive.Active = false
	registry, err := NewTokenProfileRegistry([]TokenProfile{inactive})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry inactive profile: %v", err)
	}
	if _, err := registry.Resolve(inactive.Issuer, inactive.Audience, now); !errors.Is(err, ErrProfileInactive) {
		t.Fatalf("inactive Resolve error = %v, want ErrProfileInactive", err)
	}

	expired := testProfile()
	expired.ExpiresAt = now
	registry, err = NewTokenProfileRegistry([]TokenProfile{expired})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry expired profile: %v", err)
	}
	if _, err := registry.Resolve(expired.Issuer, expired.Audience, now); !errors.Is(err, ErrProfileInactive) {
		t.Fatalf("expired Resolve error = %v, want ErrProfileInactive", err)
	}
}

func TestRegistryRejectsIncompatiblePrincipalAndSubjectSemantics(t *testing.T) {
	cases := []struct {
		name       string
		kind       PrincipalKind
		semantics  SubjectSemantics
	}{
		{name: "human with service subject", kind: PrincipalHuman, semantics: SubjectServicePrincipal},
		{name: "human with workload subject", kind: PrincipalHuman, semantics: SubjectWorkload},
		{name: "service with user subject", kind: PrincipalService, semantics: SubjectUser},
		{name: "service with workload subject", kind: PrincipalService, semantics: SubjectWorkload},
		{name: "workload with user subject", kind: PrincipalWorkload, semantics: SubjectUser},
		{name: "workload with service subject", kind: PrincipalWorkload, semantics: SubjectServicePrincipal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile := testProfile()
			profile.PrincipalKind = tc.kind
			profile.SubjectSemantics = tc.semantics
			if _, err := NewTokenProfileRegistry([]TokenProfile{profile}); !errors.Is(err, ErrInvalidProfile) {
				t.Fatalf("NewTokenProfileRegistry error = %v, want ErrInvalidProfile", err)
			}
		})
	}
}

func TestResolvePrincipalRejectsInvalidSubjectClientAndAlgorithm(t *testing.T) {
	registry, err := NewTokenProfileRegistry([]TokenProfile{testProfile()})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	cases := []struct {
		name   string
		change func(*VerifiedClaims)
	}{
		{name: "missing subject", change: func(c *VerifiedClaims) { c.Subject = "" }},
		{name: "whitespace subject", change: func(c *VerifiedClaims) { c.Subject = " service " }},
		{name: "missing required client id", change: func(c *VerifiedClaims) { c.ClientID = "" }},
		{name: "unsupported algorithm", change: func(c *VerifiedClaims) { c.Algorithm = "HS256" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claims := testClaims()
			tc.change(&claims)
			if _, err := registry.ResolvePrincipal(claims, time.Now()); !errors.Is(err, ErrInvalidClaims) {
				t.Fatalf("ResolvePrincipal error = %v, want ErrInvalidClaims", err)
			}
		})
	}
}

func TestOptionalClientIDCanonicalizesAbsenceToExactEmptyValue(t *testing.T) {
	profile := testProfile()
	profile.ClientIDRule = ClientIDOptional
	registry, err := NewTokenProfileRegistry([]TokenProfile{profile})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	claims := testClaims()
	claims.ClientID = ""
	principal, err := registry.ResolvePrincipal(claims, time.Now())
	if err != nil {
		t.Fatalf("ResolvePrincipal: %v", err)
	}
	if principal.ClientID != "" {
		t.Fatalf("ClientID = %q, want exact empty value", principal.ClientID)
	}
}

func TestForbiddenClientIDRejectsPresence(t *testing.T) {
	profile := testProfile()
	profile.ClientIDRule = ClientIDForbidden
	registry, err := NewTokenProfileRegistry([]TokenProfile{profile})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	if _, err := registry.ResolvePrincipal(testClaims(), time.Now()); !errors.Is(err, ErrInvalidClaims) {
		t.Fatalf("ResolvePrincipal error = %v, want ErrInvalidClaims", err)
	}
}

func TestRegistryCopiesProfileAlgorithmSlice(t *testing.T) {
	profile := testProfile()
	registry, err := NewTokenProfileRegistry([]TokenProfile{profile})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	profile.AllowedAlgorithms[0] = "HS256"
	resolved, err := registry.Resolve(profile.Issuer, profile.Audience, time.Now())
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(resolved.AllowedAlgorithms) != 1 || resolved.AllowedAlgorithms[0] != "RS256" {
		t.Fatalf("registry profile was mutated through caller slice: %+v", resolved.AllowedAlgorithms)
	}
}

func TestRegistryRejectsUnsupportedAlgorithmAndInvalidValidityWindow(t *testing.T) {
	profile := testProfile()
	profile.AllowedAlgorithms = []string{"HS256"}
	if _, err := NewTokenProfileRegistry([]TokenProfile{profile}); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("unsupported algorithm error = %v, want ErrInvalidProfile", err)
	}
	profile = testProfile()
	profile.NotBefore = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	profile.ExpiresAt = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	if _, err := NewTokenProfileRegistry([]TokenProfile{profile}); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("invalid validity window error = %v, want ErrInvalidProfile", err)
	}
}
