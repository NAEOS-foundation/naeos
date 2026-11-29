// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package model

import "testing"

func TestValidateTransitionLegalEdges(t *testing.T) {
	legal := [][2]State{
		{StateProposed, StateAuthorized},
		{StateProposed, StateDenied},
		{StateAuthorized, StateDispatching},
		{StateAuthorized, StateDenied},
		{StateDispatching, StateSucceeded},
		{StateDispatching, StateFailed},
		{StateDispatching, StateUnknown},
		{StateUnknown, StateReconciling},
		{StateReconciling, StateUnknown},
		{StateReconciling, StateSucceeded},
		{StateReconciling, StateFailed},
	}
	for _, edge := range legal {
		t.Run(string(edge[0])+"_"+string(edge[1]), func(t *testing.T) {
			if err := ValidateTransition(edge[0], edge[1]); err != nil {
				t.Fatalf("expected legal transition, got %v", err)
			}
		})
	}
}

func TestValidateTransitionRejectsIllegalEdges(t *testing.T) {
	states := []State{
		StateProposed, StateAuthorized, StateDispatching, StateSucceeded,
		StateFailed, StateDenied, StateUnknown, StateReconciling,
	}
	for _, from := range states {
		for _, to := range states {
			if from == to || isLegal(from, to) {
				continue
			}
			t.Run(string(from)+"_"+string(to), func(t *testing.T) {
				if err := ValidateTransition(from, to); err == nil {
					t.Fatalf("expected illegal transition %q -> %q to be rejected", from, to)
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

func TestValidateTransitionRejectsSelfTransitions(t *testing.T) {
	for _, state := range []State{
		StateProposed, StateAuthorized, StateDispatching, StateSucceeded,
		StateFailed, StateDenied, StateUnknown, StateReconciling,
	} {
		if err := ValidateTransition(state, state); err == nil {
			t.Errorf("expected self-transition %q to be rejected", state)
		}
	}
}

func isLegal(from, to State) bool {
	return ValidateTransition(from, to) == nil
}
