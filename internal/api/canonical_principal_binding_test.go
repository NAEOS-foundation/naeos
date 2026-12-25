// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/identity"
)

func TestCanonicalPrincipalBindingIDPreservesTupleBoundaries(t *testing.T) {
	base := CanonicalPrincipal{
		issuer: "https://issuer.example/a:b", audience: "naeos",
		profileID: "profile", profileVersion: 1,
		kind: identity.PrincipalService, subjectID: "subject:with:delimiters",
		subjectSemantics: identity.SubjectServicePrincipal,
	}
	otherIssuer := base
	otherIssuer.issuer = "https://issuer.example/a"
	otherIssuer.subjectID = "b:c:subject:with:delimiters"
	if base.BindingID() == otherIssuer.BindingID() {
		t.Fatal("distinct issuer/subject tuples must not collide")
	}
	otherKind := base
	otherKind.kind = identity.PrincipalWorkload
	if base.BindingID() == otherKind.BindingID() {
		t.Fatal("distinct principal kinds must not collide")
	}
	if base.BindingID() == "" {
		t.Fatal("valid canonical principal must have a binding ID")
	}
	if (CanonicalPrincipal{}).BindingID() != "" {
		t.Fatal("invalid canonical principal must not have a binding ID")
	}
}
