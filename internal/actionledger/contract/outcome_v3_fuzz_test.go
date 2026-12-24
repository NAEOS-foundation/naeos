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
