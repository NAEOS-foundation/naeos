// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package model

import "testing"

func TestValidateTransitionAgainstExplicitGraph(t *testing.T) {
	states := []State{
		StateProposed, StateAuthorized, StateDispatching, StateSucceeded,
		StateFailed, StateDenied, StateUnknown, StateReconciling,
	}
	legal := map[[2]State]bool{
		{StateProposed, StateAuthorized}:       true,
		{StateProposed, StateDenied}:           true,
		{StateAuthorized, StateDispatching}:    true,
		{StateAuthorized, StateDenied}:         true,
		{StateDispatching, StateSucceeded}:     true,
		{StateDispatching, StateFailed}:        true,
		{StateDispatching, StateUnknown}:       true,
		{StateUnknown, StateReconciling}:       true,
		{StateReconciling, StateUnknown}:       true,
		{StateReconciling, StateSucceeded}:     true,
		{StateReconciling, StateFailed}:        true,
	}

	for _, from := range states {
		for _, to := range states {
			from, to := from, to
			t.Run(string(from)+"_"+string(to), func(t *testing.T) {
				err := ValidateTransition(from, to)
				expected := legal[[2]State{from, to}]
				if expected && err != nil {
					t.Fatalf("expected legal transition %q -> %q, got: %v", from, to, err)
				}
				if !expected && err == nil {
					t.Fatalf("expected transition %q -> %q to be rejected", from, to)
				}
			})
		}
	}
}

func TestValidateTransitionRejectsUnknownStates(t *testing.T) {
	if err := ValidateTransition(State("UNRECOGNIZED"), StateProposed); err == nil {
		t.Fatal("expected unknown source state rejection")
	}
	if err := ValidateTransition(StateProposed, State("UNRECOGNIZED")); err == nil {
		t.Fatal("expected unknown destination state rejection")
	}
}

func TestValidateTransitionRejectsUnknownStatesEvenWhenEqual(t *testing.T) {
	unknown := State("UNRECOGNIZED")
	if err := ValidateTransition(unknown, unknown); err == nil {
		t.Fatal("expected unknown self-transition rejection")
	}
}
