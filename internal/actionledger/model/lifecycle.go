// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package model contains a side-effect-free prototype for action-ledger lifecycle
// validation. It does not persist state, authorize actions, or dispatch tools.
package model

import "fmt"

// State describes the lifecycle of a single action intent.
type State string

const (
	StateProposed     State = "PROPOSED"
	StateAuthorized   State = "AUTHORIZED"
	StateDispatching  State = "DISPATCHING"
	StateSucceeded    State = "SUCCEEDED"
	StateFailed      State = "FAILED"
	StateDenied       State = "DENIED"
	StateUnknown      State = "UNKNOWN"
	StateReconciling State = "RECONCILING"
)

// ValidateTransition checks the prototype lifecycle graph. UNKNOWN cannot be
// retried or dispatched directly; it must enter reconciliation first.
func ValidateTransition(from, to State) error {
	if from == to {
		return fmt.Errorf("self-transition %q is not allowed", from)
	}
	if !known(from) || !known(to) {
		return fmt.Errorf("unknown lifecycle state: %q -> %q", from, to)
	}
	if allowed(from, to) {
		return nil
	}
	return fmt.Errorf("illegal lifecycle transition: %q -> %q", from, to)
}

func known(s State) bool {
	switch s {
	case StateProposed, StateAuthorized, StateDispatching, StateSucceeded,
		StateFailed, StateDenied, StateUnknown, StateReconciling:
		return true
	default:
		return false
	}
}

func allowed(from, to State) bool {
	switch from {
	case StateProposed:
		return to == StateAuthorized || to == StateDenied
	case StateAuthorized:
		return to == StateDispatching || to == StateDenied
	case StateDispatching:
		return to == StateSucceeded || to == StateFailed || to == StateUnknown
	case StateUnknown:
		return to == StateReconciling
	case StateReconciling:
		return to == StateUnknown || to == StateSucceeded || to == StateFailed
	default:
		return false
	}
}
