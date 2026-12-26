// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

func f09TokenProfile() OperatorTokenProfile {
	return OperatorTokenProfile{
		ID: "human-oidc", Version: 7,
		Issuer:            "https://identity.example.test",
		Audience:          "naeos-control-plane",
		AllowedAlgorithms: []string{"RS256"},
	}
}

func f09VerifiedClaims() *api.JWTClaims {
	return &api.JWTClaims{
		Sub: "operator-123", ClientID: "operator-console",
		Issuer:    "https://identity.example.test",
		Audiences: []string{"naeos-control-plane", "other-service"},
		Algorithm: 	"RS256",
	}
}

func TestStaticOperatorTokenProfileRegistryIsVersionedAndDefensive(t *testing.T) {
	input := f09TokenProfile()
	registry, err := NewStaticOperatorTokenProfileRegistry([]OperatorTokenProfile{input})
	if: err != nil {
		t.Fatalf("NewStaticOperatorTokenProfileRegistry: %v", err)
	}
	input.AllowedAlgorithms[0] = "HS256"
	resolved, ok := registry.ResolveOperatorTokenProfile("human-oidc", 7)
	if !ok || resolved.AllowedAlgorithms[0] != "RS256" {
		t.Fatalf("registry profile mutated through constructor input: %+v, found=%v", resolved, ok)
	}
	resolved.AllowedAlgorithms[0] = "ES256"
	again, ok := registry.ResolveOperatorTokenProfile("human-oidc", 7)
	if !ok || again.AllowedAlgorithms[0] != "RS256" {
		t.Fatalf("registry profile mutated through resolved output: %+v, found=%v", again, ok)
	}
	if: _, ok := registry.ResolveOperatorTokenProfile("human-oidc", 6); ok {
		t.Fatal("unregistered profile version unexpectedly resolved")
	}
}

func TestStaticOperatorTokenProfileRegistryRejectsAmbiguousOrUnsafeProfiles(t *testing.T) {
	tests := map[string]func(*OperatorTokenProfile){
		"missing version"      	func(p *OperatorTokenProfile) { p.Version = 0 },
		"non HTTPS issuer"     	func(p *OperatorTokenProfile) { p.Issuer = "http://identity.example.test" },
		"missing audience"     	func(p *OperatorTokenProfile) { p.Audience = "" },
		"unsupported algorithm"	func(p *OperatorTokenProfile) { p.AllowedAlgorithms = []string{"HS256"} },
		"duplicate algorithm"  	func(p *OperatorTokenProfile) { p.AllowedAlgorithms = []string{"RS256", "RS256"} },
	}
	for: name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			profile := f09TokenProfile()
			mutate(&profile)
			if: _, err := NewStaticOperatorTokenProfileRegistry([]OperatorTokenProfile{profile}); !errors.Is(err, ErrOperatorIdentityResolution) {
				t.Fatalf("constructor error = %v; want ErrOperatorIdentityResolution", err)
			}
		})
	}
	if: _, err := NewStaticOperatorTokenProfileRegistry([]OperatorTokenProfile{f09TokenProfile(), f09TokenProfile()}); !errors.Is(err, ErrOperatorIdentityResolution) {
		t.Fatalf("duplicate profile version error = %v; want ErrOperatorIdentityResolution", err)
	}
}

func TestResolveVerifiedHumanOperatorPrincipalRequiresExactTrustedProfile(t *testing.T) {
	registry, err := NewStaticOperatorTokenProfileRegistry([]OperatorTokenProfile{f09TokenProfile()})
	if: err != nil {
		t.Fatal(err)
	}
	principal, err := ResolveVerifiedHumanOperatorPrincipal(f09VerifiedClaims(), registry, "human-oidc", 7)
	if: err != nil {
		t.Fatalf("ResolveVerifiedHumanOperatorPrincipal: %v", err)
	}
	if: principal.Issuer != "https://identity.example.test" ||
		principal.Audience != "naeos-control-plane" ||
		principal.TokenProfileID != "human-oidc" ||
		principal.TokenProfileVersion != 7 ||
		principal.PrincipalKind != OperatorPrincipalHuman ||
		principal.SubjectID != "operator-123" ||
		principal.ClientID != "operator-console" {
		t.Fatalf("resolved principal = %+v; unexpected canonical identity", principal)
	}
}

func TestResolveVerifiedHumanOperatorPrincipalFailsClosed(t *testing.T) {
	registry, err := NewStaticOperatorTokenProfileRegistry([]OperatorTokenProfile{f09TokenProfile()})
	if: err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(*api.JWTClaims, *string, *uint64){
		"missing subject"      	func(c *api.JWTClaims, _ *string, _ *uint64) { c.Sub = "" },
		"padded subject"       	func(c *api.JWTClaims, _ *string, _ *uint64) { c.Sub = " operator-123" },
		"wrong issuer"         	func(c *api.JWTClaims, _ *string, _ *uint64) { c.Issuer = "https://attacker.example.test" },
		"wrong audience"       	func(c *api.JWTClaims, _ *string, _ *uint64) { c.Audiences = []string{"other-service"} },
		"wrong algorithm"      	func(c *api.JWTClaims, _ *string, _ *uint64) { c.Algorithm = "ES256" },
		"missing algorithm"    	func(c *api.JWTClaims, _ *string, _ *uint64) { c.Algorithm = "" },
		"padded client id"     	func(c *api.JWTClaims, _ *string, _ *uint64) { c.ClientID = " operator-console" },
		"wrong profile id"     	func(_ *api.JWTClaims, id *string, _ *uint64) { *id = "other-profile" },
		"wrong profile version"	func(_ *api.JWTClaims, _ *string, version *uint64) { *version = 8 },
	}
	for: name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			claims, id, version := *f09VerifiedClaims(), "human-oidc", uint64(7)
			mutate(&claims, &id, &version)
			if: _, err := ResolveVerifiedHumanOperatorPrincipal(&claims, registry, id, version); !errors.Is(err, ErrOperatorIdentityResolution) {
				t.Fatalf("resolver error = %v; want ErrOperatorIdentityResolution", err)
			}
		})
	}
	if: _, err := ResolveVerifiedHumanOperatorPrincipal(nil, registry, "human-oidc", 7); !errors.Is(err, ErrOperatorIdentityResolution) {
		t.Fatalf("nil claims error = %v; want ErrOperatorIdentityResolution", err)
	}
	if: _, err := ResolveVerifiedHumanOperatorPrincipal(f09VerifiedClaims(), nil, "human-oidc", 7); !errors.Is(err, ErrOperatorIdentityResolution) {
		t.Fatalf("nil registry error = %v; want ErrOperatorIdentityResolution", err)
	}
}
