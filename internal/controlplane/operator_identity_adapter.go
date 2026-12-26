// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

var ErrOperatorIdentityResolution = errors.New("operator identity resolution failed")

// OperatorTokenProfile is a deployment-selected, versioned trust profile.
// Its issuer, audience, and algorithm allow-list must be provisioned through
// the trusted deployment configuration, never from a request or token claim.
type OperatorTokenProfile struct {
	ID                string
	Version           uint64
	Issuer            string
	Audience          string
	AllowedAlgorithms []string
}

type operatorTokenProfileKey struct {
	id      string
	version uint64
}

// OperatorTokenProfileRegistry resolves an exact immutable profile version.
type OperatorTokenProfileRegistry interface {
	ResolveOperatorTokenProfile(id string, version uint64) (OperatorTokenProfile, bool)
}

// StaticOperatorTokenProfileRegistry is an immutable in-memory snapshot.
// Construct a new registry to publish a changed profile version.
type StaticOperatorTokenProfileRegistry struct {
	profiles map[operatorTokenProfileKey]OperatorTokenProfile
}

func NewStaticOperatorTokenProfileRegistry(profiles []OperatorTokenProfile) (*StaticOperatorTokenProfileRegistry, error) {
	registry := &StaticOperatorTokenProfileRegistry{
		profiles: make(map[operatorTokenProfileKey]OperatorTokenProfile, len(profiles)),
	}
	for _, profile := range profiles {
		issuer, err := url.Parse(profile.Issuer)
		if strings.TrimSpace(profile.ID) == "" || strings.TrimSpace(profile.ID) != profile.ID ||
			profile.Version == 0 || profile.Issuer == "" || err != nil ||
			issuer.Scheme != "https" || issuer.Host == "" || issuer.User != nil ||
			issuer.Fragment != "" || strings.TrimSpace(profile.Audience) == "" ||
			strings.TrimSpace(profile.Audience) != profile.Audience || len(profile.AllowedAlgorithms) == 0 {
			return nil, fmt.Errorf("%w: token profile is incomplete or invalid", ErrOperatorIdentityResolution)
		}
		seen := make(map[string]struct{}, len(profile.AllowedAlgorithms))
		for _, algorithm := range profile.AllowedAlgorithms {
			if algorithm != "RS256" && algorithm != "ES256" {
				return nil, fmt.Errorf("%w: unsupported signing algorithm", ErrOperatorIdentityResolution)
			}
			if _, exists := seen[algorithm]; exists {
				return nil, fmt.Errorf("%w: duplicate signing algorithm", ErrOperatorIdentityResolution)
			}
			seen[algorithm] = struct{}{}
		}
		key := operatorTokenProfileKey{id: profile.ID, version: profile.Version}
		if _, exists := registry.profiles[key]; exists {
			return nil, fmt.Errorf("%w: duplicate token profile version", ErrOperatorIdentityResolution)
		}
		profile.AllowedAlgorithms = append([]string(nil), profile.AllowedAlgorithms...)
		registry.profiles[key] = profile
	}
	return registry, nil
}

func (r *StaticOperatorTokenProfileRegistry) ResolveOperatorTokenProfile(id string, version uint64) (OperatorTokenProfile, bool) {
	if r == nil {
		return OperatorTokenProfile{}, false
	}
	profile, ok := r.profiles[operatorTokenProfileKey{id: id, version: version}]
	if !ok {
		return OperatorTokenProfile{}, false
	}
	profile.AllowedAlgorithms = append([]string(nil), profile.AllowedAlgorithms...)
	return profile, true
}

// ResolveVerifiedHumanOperatorPrincipal maps claims that have already passed
// the cryptographic validator bound to the deployment-selected profile.
// It does not validate JWT signatures, fetch JWKS, or authorize an operation.
func ResolveVerifiedHumanOperatorPrincipal(
	claims *api.JWTClaims,
	registry OperatorTokenProfileRegistry,
	profileID string,
	profileVersion uint64,
) (CanonicalPrincipalKey, error) {
	if claims == nil || registry == nil || strings.TrimSpace(profileID) == "" || profileVersion == 0 {
		return CanonicalPrincipalKey{}, ErrOperatorIdentityResolution
	}
	profile, ok := registry.ResolveOperatorTokenProfile(profileID, profileVersion)
	if !ok || profile.ID != profileID || profile.Version != profileVersion {
		return CanonicalPrincipalKey{}, fmt.Errorf("%w: selected token profile version is unavailable", ErrOperatorIdentityResolution)
	}
	if claims.Issuer != profile.Issuer || claims.Sub == "" ||
		strings.TrimSpace(claims.Sub) != claims.Sub ||
		(claims.ClientID != "" && strings.TrimSpace(claims.ClientID) != claims.ClientID) {
		return CanonicalPrincipalKey{}, fmt.Errorf("%w: verified token identity does not match selected profile", ErrOperatorIdentityResolution)
	}
	audienceMatches := false
	for _, audience := range claims.Audiences {
		if audience == profile.Audience {
			audienceMatches = true
			break
		}
	}
	if !audienceMatches {
		return CanonicalPrincipalKey{}, fmt.Errorf("%w: token audience does not match selected profile", ErrOperatorIdentityResolution)
	}
	algorithmAllowed := false
	for _, algorithm := range profile.AllowedAlgorithms {
		if claims.Algorithm == algorithm {
			algorithmAllowed = true
			break
		}
	}
	if !algorithmAllowed {
		return CanonicalPrincipalKey{}, fmt.Errorf("%w: token algorithm is not allowed by selected profile", ErrOperatorIdentityResolution)
	}
	principal := CanonicalPrincipalKey{
		Issuer: claims.Issuer, Audience: profile.Audience,
		TokenProfileID: profile.ID, TokenProfileVersion: profile.Version,
		PrincipalKind: OperatorPrincipalHuman, SubjectID: claims.Sub,
		ClientID: claims.ClientID,
	}
	if err := principal.Validate(); err != nil {
		return CanonicalPrincipalKey{}, fmt.Errorf("%w: %w", ErrOperatorIdentityResolution, err)
	}
	return principal, nil
}
