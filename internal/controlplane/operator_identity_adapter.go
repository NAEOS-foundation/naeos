// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"

	"github.com/NAEOS-foundation/naeos/internal/api"
	"github.com/NAEOS-foundation/naeos/internal/identity"
)

var ErrOperatorIdentityResolution = errors.New("operator identity resolution failed")

// ResolveVerifiedHumanOperatorPrincipal adapts the opaque canonical principal
// returned by api.ProfiledJWKSValidator into the control-plane operator key.
//
// api.CanonicalPrincipal can only be populated by the API package after raw
// bearer-token signature validation and trusted, versioned profile resolution.
// This adapter deliberately accepts neither raw JWT claims nor caller-supplied
// profile metadata. It performs identity classification only; it does not
// grant operator entitlement or authorize a reconciliation action.
func ResolveVerifiedHumanOperatorPrincipal(
	principal api.CanonicalPrincipal,
) (CanonicalPrincipalKey, error) {
	if !principal.Valid() ||
		principal.Kind() != identity.PrincipalHuman ||
		principal.SubjectSemantics() != identity.SubjectUser {
		return CanonicalPrincipalKey{}, ErrOperatorIdentityResolution
	}

	operator := CanonicalPrincipalKey{
		Issuer:              principal.Issuer(),
		Audience:            principal.Audience(),
		TokenProfileID:      principal.ProfileID(),
		TokenProfileVersion: principal.ProfileVersion(),
		PrincipalKind:       string(principal.Kind()),
		SubjectID:           principal.SubjectID(),
		ClientID:            principal.ClientID(),
	}
	if err := operator.Validate(); err != nil {
		return CanonicalPrincipalKey{}, ErrOperatorIdentityResolution
	}
	return operator, nil
}
