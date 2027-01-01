// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

var ErrProfileConfigInvalid = errors.New("token profile configuration is invalid")

//go:embed token-profiles.yaml
var embeddedTokenProfiles embed.FS

type tokenProfileDocument struct {
	SchemaVersion int                         `yaml:"schema_version"`
	Profiles      []tokenProfileDocumentEntry `yaml:"profiles"`
}

type tokenProfileDocumentEntry struct {
	ID                string           `yaml:"id"`
	Version           uint64           `yaml:"version"`
	Issuer            string           `yaml:"issuer"`
	Audience          string           `yaml:"audience"`
	JWKSURL           string           `yaml:"jwks_url"`
	AllowedAlgorithms []string         `yaml:"allowed_algorithms"`
	PrincipalKind     PrincipalKind    `yaml:"principal_kind"`
	SubjectSemantics  SubjectSemantics `yaml:"subject_semantics"`
	ClientIDRule      ClientIDRule     `yaml:"client_id_rule"`
	Active            bool             `yaml:"active"`
	NotBefore         string           `yaml:"not_before,omitempty"`
	ExpiresAt         string           `yaml:"expires_at,omitempty"`
}

func parseProfileTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, value)
}

// LoadTokenProfileRegistry loads a YAML document for unit tests and tooling.
// Production composition must use LoadEmbeddedTokenProfileRegistry.
func LoadTokenProfileRegistry(path, selectedID string, selectedVersion uint64) (*TokenProfileRegistry, TokenProfile, error) {
	if path == "" {
		return nil, TokenProfile{}, ErrProfileConfigInvalid
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, TokenProfile{}, fmt.Errorf("%w: unable to read profile document", ErrProfileConfigInvalid)
	}
	return loadTokenProfileRegistry(raw, selectedID, selectedVersion)
}

// LoadEmbeddedTokenProfileRegistry loads the version-controlled trust registry
// embedded into the application binary. Deployment may select only ID/version.
func LoadEmbeddedTokenProfileRegistry(selectedID string, selectedVersion uint64) (*TokenProfileRegistry, TokenProfile, error) {
	raw, err := embeddedTokenProfiles.ReadFile("token-profiles.yaml")
	if err != nil {
		return nil, TokenProfile{}, ErrProfileConfigInvalid
	}
	return loadTokenProfileRegistry(raw, selectedID, selectedVersion)
}

func loadTokenProfileRegistry(raw []byte, selectedID string, selectedVersion uint64) (*TokenProfileRegistry, TokenProfile, error) {
	if selectedID == "" || selectedVersion == 0 {
		return nil, TokenProfile{}, ErrProfileConfigInvalid
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	var document tokenProfileDocument
	if err := decoder.Decode(&document); err != nil {
		return nil, TokenProfile{}, fmt.Errorf("%w: malformed YAML document", ErrProfileConfigInvalid)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, TokenProfile{}, fmt.Errorf("%w: exactly one YAML document is required", ErrProfileConfigInvalid)
	}
	if document.SchemaVersion != 1 || len(document.Profiles) == 0 {
		return nil, TokenProfile{}, ErrProfileConfigInvalid
	}

	profiles := make([]TokenProfile, 0, len(document.Profiles))
	var selected *TokenProfile
	var err error
	for _, entry := range document.Profiles {
		profile := TokenProfile{
			ID: entry.ID, Version: entry.Version, Issuer: entry.Issuer,
			Audience: entry.Audience, JWKSURL: entry.JWKSURL,
			AllowedAlgorithms: append([]string(nil), entry.AllowedAlgorithms...),
			PrincipalKind:     entry.PrincipalKind, SubjectSemantics: entry.SubjectSemantics,
			ClientIDRule: entry.ClientIDRule, Active: entry.Active,
		}
		if entry.NotBefore != "" {
			profile.NotBefore, err = parseProfileTime(entry.NotBefore)
			if err != nil {
				return nil, TokenProfile{}, ErrProfileConfigInvalid
			}
		}
		if entry.ExpiresAt != "" {
			profile.ExpiresAt, err = parseProfileTime(entry.ExpiresAt)
			if err != nil {
				return nil, TokenProfile{}, ErrProfileConfigInvalid
			}
		}
		profiles = append(profiles, profile)
		if profile.ID == selectedID && profile.Version == selectedVersion {
			copy := cloneProfile(profile)
			selected = &copy
		}
	}
	if selected == nil || !selected.Active {
		return nil, TokenProfile{}, ErrProfileInactive
	}
	registry, err := NewTokenProfileRegistry(profiles)
	if err != nil {
		return nil, TokenProfile{}, err
	}
	resolved, err := registry.Resolve(selected.Issuer, selected.Audience, time.Now().UTC())
	if err != nil || resolved.ID != selected.ID || resolved.Version != selected.Version {
		return nil, TokenProfile{}, ErrProfileConfigInvalid
	}
	return registry, cloneProfile(resolved), nil
}
