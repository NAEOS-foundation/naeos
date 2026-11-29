// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package model

import "fmt"

const EventSchemaVersion uint16 = 1

type EventType string

const (
	EventActionStateChanged    EventType = "ACTION_STATE_CHANGED"
	EventAttemptOutcomeRecorded EventType = "ATTEMPT_OUTCOME_RECORDED"
)

type AttemptOutcome string

const (
	AttemptSucceeded           AttemptOutcome = "SUCCEEDED"
	AttemptDefiniteNotExecuted AttemptOutcome = "DEFINITE_NOT_EXECUTED"
	AttemptDefiniteFailure     AttemptOutcome = "DEFINITE_FAILURE"
	AttemptUnknown             AttemptOutcome = "UNKNOWN"
)

// Event is an immutable pure-model input. Sequence is authoritative; timestamps
// are deliberately omitted. This package has no persistence or side effects.
type Event struct {
	ID             string
	ActionID       string
	Sequence       uint64
	SchemaVersion  uint16
	Type           EventType
	From           State
	To             State
	AttemptID      string
	AttemptOutcome AttemptOutcome
}

type Projection struct {
	ActionID     string
	State        State
	LastSequence uint64
	Attempts     map[string]AttemptOutcome
}

// Reduce rebuilds a projection from genesis. Gaps, duplicates, invalid
// transitions, mismatched aggregate IDs, and unknown versions/types fail closed.
func Reduce(events []Event) (Projection, error) {
	p := Projection{State: StateProposed, Attempts: make(map[string]AttemptOutcome)}
	seenIDs := make(map[string]struct{}, len(events))
	for i, e := range events {
		expected := uint64(i + 1)
		if e.ID == "" || e.ActionID == "" {
			return Projection{}, fmt.Errorf("event %d: IDs required", expected)
		}
		if _, ok := seenIDs[e.ID]; ok {
			return Projection{}, fmt.Errorf("event %d: duplicate ID %q", expected, e.ID)
		}
		seenIDs[e.ID] = struct{}{}
		if e.Sequence != expected {
			return Projection{}, fmt.Errorf("event %q: sequence %d, expected %d", e.ID, e.Sequence, expected)
		}
		if e.SchemaVersion != EventSchemaVersion {
			return Projection{}, fmt.Errorf("event %q: unsupported schema %d", e.ID, e.SchemaVersion)
		}
		if p.ActionID == "" {
			p.ActionID = e.ActionID
		} else if e.ActionID != p.ActionID {
			return Projection{}, fmt.Errorf("event %q: aggregate mismatch", e.ID)
		}
		switch e.Type {
		case EventActionStateChanged:
			if e.AttemptID != "" || e.AttemptOutcome != "" {
				return Projection{}, fmt.Errorf("event %q: invalid action-state payload", e.ID)
			}
			if e.From != p.State {
				return Projection{}, fmt.Errorf("event %q: expected from-state %q, got %q", e.ID, p.State, e.From)
			}
			if err := ValidateTransition(e.From, e.To); err != nil {
				return Projection{}, fmt.Errorf("event %q: %w", e.ID, err)
			}
			p.State = e.To
		case EventAttemptOutcomeRecorded:
			if e.AttemptID == "" || !validAttemptOutcome(e.AttemptOutcome) {
				return Projection{}, fmt.Errorf("event %q: invalid attempt outcome payload", e.ID)
			}
			if _, ok := p.Attempts[e.AttemptID]; ok {
				return Projection{}, fmt.Errorf("event %q: duplicate attempt outcome %q", e.ID, e.AttemptID)
			}
			if p.State != StateDispatching && p.State != StateUnknown && p.State != StateReconciling {
				return Projection{}, fmt.Errorf("event %q: attempt outcome invalid in state %q", e.ID, p.State)
			}
			p.Attempts[e.AttemptID] = e.AttemptOutcome
		default:
			return Projection{}, fmt.Errorf("event %q: unsupported type %q", e.ID, e.Type)
		}
		p.LastSequence = e.Sequence
	}
	return p, nil
}

func validAttemptOutcome(o AttemptOutcome) bool {
	switch o {
	case AttemptSucceeded, AttemptDefiniteNotExecuted, AttemptDefiniteFailure, AttemptUnknown:
		return true
	default:
		return false
	}
}
