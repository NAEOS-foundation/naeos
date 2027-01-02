// Copyright 2027 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"bytes"
	"errors"
	"testing"

	"github.com/gowebpki/jcs"
)

func TestCanonicalPrincipalAgentBindingEvidenceRFC8785(t *testing.T) {
	payload := PrincipalAgentBindingEvidencePayload{
		BindingID:          "8b9c5c7a-4a3e-4c5d-9f7a-9e2c4d6a1b20",
		BindingRevision:    1,
		CanonicalBindingID: "naeos-principal:v2:fixture",
		AgentID:             "agent-fixture",
		Status:              "active",
		EvidenceType:        "principal-agent-binding-lifecycle",
	}
	canonical, digest, err := CanonicalPrincipalAgentBindingEvidence(payload)
	if err != nil {
		t.Fatalf("canonicalize evidence: %v", err)
	}
	if !bytes.Equal(canonical, []byte(`{"agent_id":"agent-fixture","binding_id":"8b9c5c7a-4a3e-4c5d-9f7a-9e2c4d6a1b20","binding_revision":1,"canonical_binding_id":"naeos-principal:v2:fixture","evidence_type":"principal-agent-binding-lifecycle","status":"active"}`)) {
		t.Fatalf("unexpected RFC 8785 bytes: %s", canonical)
	}
	if len(digest) != len("sha256:")+64 || digest[:7] != "sha256:" {
		t.Fatalf("unexpected digest format: %q", digest)
	}
}

func TestCanonicalPrincipalAgentBindingEvidenceRejectsInvalidJSON(t *testing.T) {
	// The public helper accepts a typed payload; this test also pins the
	// canonicalizer's rejection of malformed raw JSON through the dependency.
	if _, err := jcs.Transform([]byte(`{"duplicate":1,"duplicate":2}`)); err == nil {
		t.Fatal("RFC 8785 canonicalizer accepted duplicate object keys")
	}
}

func TestCanonicalPrincipalAgentBindingEvidenceRejectsInvalidUTF8(t *testing.T) {
	payload := PrincipalAgentBindingEvidencePayload{
		BindingID:          string([]byte{0xff}),
		BindingRevision:    1,
		CanonicalBindingID: "naeos-principal:v2:fixture",
		AgentID:             "agent-fixture",
		Status:              "active",
		EvidenceType:        "principal-agent-binding-lifecycle",
	}
	if _, _, err := CanonicalPrincipalAgentBindingEvidence(payload); !errors.Is(err, ErrBindingIntegrity) {
		t.Fatalf("invalid UTF-8 error = %v; want ErrBindingIntegrity", err)
	}
}
