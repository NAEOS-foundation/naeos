// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package contract

import "testing"

func FuzzOutcomeAssertionV3RejectsUnsupportedOutcome(f *testing.F) {
	f.Add("UNKNOWN")
	f.Add("SUCCEEDED")
	f.Add("NOT_A_REAL_OUTCOME")
	f.Fuzz(func(t *testing.T, value string) {
		a := validV3Assertion(AttemptOutcome(value))
		err := a.Validate()
		switch AttemptOutcome(value) {
		case OutcomeSucceeded, OutcomeDefiniteNotExecuted, OutcomeDefiniteFailure, OutcomeUnknown:
			if err != nil {
				t.Fatalf("supported outcome rejected: %v", err)
			}
		default:
			if err == nil {
				t.Fatalf("unsupported outcome accepted: %q", value)
			}
		}
	})
}

func FuzzVerifiedReconciliationEvidenceBindingV3RejectsMismatches(f *testing.F) {
	f.Add("attempt-1", "provider-1", "adapter-v1", "SUCCEEDED")
	f.Add("attempt-2", "provider-1", "adapter-v1", "SUCCEEDED")
	f.Add("attempt-1", "provider-2", "adapter-v1", "SUCCEEDED")
	f.Add("attempt-1", "provider-1", "adapter-v2", "SUCCEEDED")
	f.Add("attempt-1", "provider-1", "adapter-v1", "UNKNOWN")
	f.Fuzz(func(t *testing.T, attemptID, providerRef, adapterVersion, outcome string) {
		a := validV3Assertion(OutcomeUnknown)
		b := validV3EvidenceBinding(a, "recon-1", AttemptOutcome(outcome))
		b.AttemptID, b.ProviderRef, b.AdapterContractVersion = AttemptID(attemptID), providerRef, AdapterContractVersion(adapterVersion)
		err := b.ValidateFor(a, "recon-1", AttemptOutcome(outcome), b.EvidenceRef)
		valid := attemptID == string(a.AttemptID) && providerRef == a.ProviderRef &&
			adapterVersion == string(a.AdapterContractVersion) &&
			(outcome == string(OutcomeSucceeded) || outcome == string(OutcomeDefiniteNotExecuted) || outcome == string(OutcomeDefiniteFailure))
		if valid && err != nil {
			t.Fatalf("matching binding rejected: %v", err)
		}
		if !valid && err == nil {
			t.Fatalf("mismatched binding accepted: %q %q %q %q", attemptID, providerRef, adapterVersion, outcome)
		}
	})
}
