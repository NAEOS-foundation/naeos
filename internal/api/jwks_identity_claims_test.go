// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"testing"
)

func TestJWKSValidatorRejectsClientIDWithoutSubject(t *testing.T) {
	validator, key := newTestJWKSValidator(t)
	input := defaultTestServiceClaims()
	input.Subject = ""
	input.ClientID = "machine-client"
	if _, err := validator.Validate(context.Background(), makeTestServiceToken(t, key, input)); err == nil {
		t.Fatal("Validate accepted client_id as a substitute for the required sub claim")
	}
}
