// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"testing"
)

func TestJWKSValidatorPreservesSubjectAndClientIDSeparately(t *testing.T) {
	validator, key := newTestJWKSValidator(t)
	input := defaultTestServiceClaims()
	input.Subject = "human-or-workload-subject"
	input.ClientID = "machine-client"
	claims, err := validator.Validate(context.Background(), makeTestServiceToken(t, key, input))
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if claims.Issuer != input.Issuer {
		t.Fatalf("Issuer = %q, want %q", claims.Issuer, input.Issuer)
	}
	if claims.Sub != input.Subject {
		t.Fatalf("Sub = %q, want JWT sub %q", claims.Sub, input.Subject)
	}
	if claims.ClientID != input.ClientID {
		t.Fatalf("ClientID = %q, want %q", claims.ClientID, input.ClientID)
	}
}

func TestJWKSValidatorRejectsClientIDWithoutSubject(t *testing.T) {
	validator, key := newTestJWKSValidator(t)
	input := defaultTestServiceClaims()
	input.Subject = ""
	input.ClientID = "machine-client"
	if _, err := validator.Validate(context.Background(), makeTestServiceToken(t, key, input)); err == nil {
		t.Fatal("Validate accepted client_id as a substitute for the required sub claim")
	}
}
