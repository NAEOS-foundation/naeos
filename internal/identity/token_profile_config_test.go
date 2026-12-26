// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeProfileConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "token-profiles.yaml")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

const validProfileDocument = `schema_version: 1
profiles:
  - id: "example-service"
    version: 1
    issuer: "https://issuer.example.test"
    audience: "naeos-control-plane"
    jwks_url: "https://issuer.example.test/.well-known/jwks.json"
    allowed_algorithms: ["RS256"]
    principal_kind: "service"
    subject_semantics: "service_principal_subject"
    client_id_rule: "required"
    active: true
`

func TestLoadTokenProfileRegistrySelectsExactImmutableProfile(t *testing.T) {
	path := writeProfileConfig(t, validProfileDocument)
	registry, selected, err := LoadTokenProfileRegistry(path, "example-service", 1)
	if err != nil {
		t.Fatalf("LoadTokenProfileRegistry: %v", err)
	}
	if selected.ID != "example-service" || selected.Version != 1 || selected.PrincipalKind != PrincipalService {
		t.Fatalf("selected profile = %+v", selected)
	}
	resolved, err := registry.Resolve(selected.Issuer, selected.Audience, time.Now().UTC())
	if err != nil || resolved.ID != selected.ID || resolved.Version != selected.Version {
		t.Fatalf("registry resolution = %+v, %v", resolved, err)
	}
}

func TestLoadTokenProfileRegistryFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		id      string
		version uint64
	}{
		{name: "unknown schema", body: "schema_version: 2\nprofiles: []\n", id: "example-service", version: 1},
		{name: "unknown field", body: validProfileDocument + "    unexpected: true\n", id: "example-service", version: 1},
		{name: "missing selected profile", body: validProfileDocument, id: "missing", version: 1},
		{name: "zero version", body: validProfileDocument, id: "example-service", version: 0},
		{name: "inactive selected profile", body: "schema_version: 1\nprofiles:\n  - id: example-service\n    version: 1\n    issuer: https://issuer.example.test\n    audience: naeos-control-plane\n    jwks_url: https://issuer.example.test/jwks\n    allowed_algorithms: [RS256]\n    principal_kind: service\n    subject_semantics: service_principal_subject\n    client_id_rule: required\n    active: false\n", id: "example-service", version: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := LoadTokenProfileRegistry(writeProfileConfig(t, tc.body), tc.id, tc.version)
			if err == nil {
				t.Fatal("expected fail-closed profile configuration error")
			}
		})
	}
}

func TestLoadTokenProfileRegistryRejectsMultipleDocuments(t *testing.T) {
	path := writeProfileConfig(t, validProfileDocument+"---\nschema_version: 1\nprofiles: []\n")
	if _, _, err := LoadTokenProfileRegistry(path, "example-service", 1); err == nil {
		t.Fatal("multiple YAML documents must be rejected")
	}
}

func TestEmbeddedTokenProfileRegistryFailsClosedUntilProfilesAreRatified(t *testing.T) {
	if _, _, err := LoadEmbeddedTokenProfileRegistry("unconfigured", 1); err == nil {
		t.Fatal("empty embedded registry must not permit startup")
	}
}
