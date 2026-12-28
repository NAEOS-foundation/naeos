// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"
	"testing"

	"github.com/NAEOS-foundation/naeos/internal/api"
)

func TestResolveVerifiedHumanOperatorPrincipalRejectsZeroValue(t *testing.T) {
	var unverified api.CanonicalPrincipal
	if _, err := ResolveVerifiedHumanOperatorPrincipal(unverified); !errors.Is(err, ErrOperatorIdentityResolution) {
		t.Fatalf("resolver error = %v; want ErrOperatorIdentityResolution", err)
	}
}
