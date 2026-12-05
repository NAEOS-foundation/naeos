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

func TestRegistryResolveRequiresExactIssuerAndAudience(t *testing.T) {
	registry, err := NewTokenProfileRegistry([]TokenProfile{testProfile()})
	if err != nil {
		t.Fatalf("NewTokenProfileRegistry: %v", err)
	}
	for _, tc := range []struct {
		name     string
		issuer   string
		audience string
	}{
		{name: "issuer is not normalized", issuer: "https://identity.example.test/", audience: "naeos-core"},
		{name: "audience must match exactly", issuer: "https://identity.example.test", audience: "naeos-intelligence"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := registry.Resolve(tc.issuer, tc.audience, time.Now()); !errors.Is(err, ErrProfileNotFound) {
				t.Fatalf("Resolve error = %v, want ErrProfileNotFound", err)
			}
		})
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
		name      string
		kind      PrincipalKind
		semantics SubjectSemantics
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
