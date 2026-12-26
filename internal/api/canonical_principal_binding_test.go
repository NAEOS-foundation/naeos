// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/identity"
)

func canonicalBindingTestPrincipal() CanonicalPrincipal {
	return CanonicalPrincipal{
		issuer:           "https://issuer.example/a:b",
		audience:         "naeos-control-plane",
		profileID:        "profile",
		profileVersion:   1,
		kind:             identity.PrincipalService,
		subjectID:        "subject:with:delimiters",
		clientID:         "client:one",
		subjectSemantics: identity.SubjectServicePrincipal,
	}
}

func TestCanonicalPrincipalBindingIDPreservesRatifiedSixPartTuple(t *testing.T) {
	base := canonicalBindingTestPrincipal()
	if got := base.BindingID(); got == "" {
		t.Fatal("valid canonical principal must have a binding ID")
	}
	if got := (CanonicalPrincipal{}).BindingID(); got != "" {
		t.Fatalf("invalid principal binding ID = %q; want empty", got)
	}

	cases := []struct {
		name   string
		mutate func(*CanonicalPrincipal)
	}{
		{name: "issuer", mutate: func(p *CanonicalPrincipal) { p.issuer = "https://other-issuer.example" }},
		{name: "audience", mutate: func(p *CanonicalPrincipal) { p.audience = "other-service" }},
		{name: "profile id", mutate: func(p *CanonicalPrincipal) { p.profileID = "other-profile" }},
		{name: "principal kind", mutate: func(p *CanonicalPrincipal) { p.kind = identity.PrincipalWorkload }},
		{name: "subject", mutate: func(p *CanonicalPrincipal) { p.subjectID = "other-subject" }},
		{name: "client id", mutate: func(p *CanonicalPrincipal) { p.clientID = "other-client" }},
		{name: "absent optional client id", mutate: func(p *CanonicalPrincipal) { p.clientID = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			other := base
			tc.mutate(&other)
			if got, want := other.BindingID(), base.BindingID(); got == want {
				t.Fatalf("distinct canonical tuple component produced same binding ID %q", got)
			}
		})
	}
	if got, want := base.BindingID(), canonicalBindingTestPrincipal().BindingID(); got != want {
		t.Fatalf("identical canonical tuples produced different IDs: %q != %q", got, want)
	}
}

func TestCanonicalPrincipalProfileVersionIsContextNotPrincipalKey(t *testing.T) {
	base := canonicalBindingTestPrincipal()
	rotated := base
	rotated.profileVersion = 2
	if got, want := rotated.BindingID(), base.BindingID(); got != want {
		t.Fatalf("profile version changed canonical principal key: %q != %q", got, want)
	}
	if rotated.ProfileVersion() == base.ProfileVersion() {
		t.Fatal("test setup must retain distinct profile versions in authentication context")
	}
}

func TestCanonicalPrincipalBindingIDPreservesTupleBoundaries(t *testing.T) {
	base := canonicalBindingTestPrincipal()
	other := base
	other.issuer = "https://issuer.example/a"
	other.subjectID = "b:c:subject:with:delimiters"
	if base.BindingID() == other.BindingID() {
		t.Fatal("distinct issuer/subject tuples must not collide")
	}
}
