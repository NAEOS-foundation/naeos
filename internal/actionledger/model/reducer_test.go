// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package model

import "testing"

func ev(id, action string, seq uint64, typ EventType, from, to State) Event {
	return Event{ID: id, ActionID: action, Sequence: seq, SchemaVersion: EventSchemaVersion, Type: typ, From: from, To: to}
}

func TestReduceDeterministicReplay(t *testing.T) {
	events := []Event{
		ev("e1", "a1", 1, EventActionStateChanged, StateProposed, StateAuthorized),
		ev("e2", "a1", 2, EventActionStateChanged, StateAuthorized, StateDispatching),
		{ID: "e3", ActionID: "a1", Sequence: 3, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "attempt-1", AttemptOutcome: AttemptUnknown},
		ev("e4", "a1", 4, EventActionStateChanged, StateDispatching, StateUnknown),
	}
	p1, err := Reduce(events)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Reduce(events)
	if err != nil {
		t.Fatal(err)
	}
	if p1.ActionID != p2.ActionID || p1.State != p2.State || p1.LastSequence != p2.LastSequence {
		t.Fatalf("non-deterministic projection: %#v %#v", p1, p2)
	}
	if p1.Attempts["attempt-1"] != AttemptUnknown {
		t.Fatalf("attempt outcome missing: %#v", p1.Attempts)
	}
}

func TestReduceRejectsMalformedStreams(t *testing.T) {
	valid := ev("1", "a", 1, EventActionStateChanged, StateProposed, StateAuthorized)
	cases := map[string][]Event{
		"sequence gap":        {ev("1", "a", 2, EventActionStateChanged, StateProposed, StateAuthorized)},
		"duplicate event id":  {valid, ev("1", "a", 2, EventActionStateChanged, StateAuthorized, StateDenied)},
		"illegal transition":  {ev("1", "a", 1, EventActionStateChanged, StateProposed, StateDispatching)},
		"unknown type":        {{ID: "1", ActionID: "a", Sequence: 1, SchemaVersion: EventSchemaVersion, Type: "UNRECOGNIZED"}},
		"unsupported version": {{ID: "1", ActionID: "a", Sequence: 1, SchemaVersion: 99, Type: EventActionStateChanged, From: StateProposed, To: StateAuthorized}},
		"aggregate mismatch":  {valid, ev("2", "other", 2, EventActionStateChanged, StateAuthorized, StateDenied)},
		"blank IDs":           {{ID: " ", ActionID: "a", Sequence: 1, SchemaVersion: EventSchemaVersion, Type: EventActionStateChanged, From: StateProposed, To: StateAuthorized}},
		"duplicate attempt": {
			ev("1", "a", 1, EventActionStateChanged, StateProposed, StateAuthorized),
			ev("2", "a", 2, EventActionStateChanged, StateAuthorized, StateDispatching),
			{ID: "3", ActionID: "a", Sequence: 3, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "x", AttemptOutcome: AttemptUnknown},
			{ID: "4", ActionID: "a", Sequence: 4, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "x", AttemptOutcome: AttemptUnknown},
		},
	}
	for name, events := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Reduce(events); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestReduceAttemptOutcomeValidation(t *testing.T) {
	prefix := []Event{
		ev("1", "a", 1, EventActionStateChanged, StateProposed, StateAuthorized),
		ev("2", "a", 2, EventActionStateChanged, StateAuthorized, StateDispatching),
	}
	cases := []Event{
		{ID: "3", ActionID: "a", Sequence: 3, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptOutcome: AttemptUnknown},
		{ID: "3", ActionID: "a", Sequence: 3, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "x", AttemptOutcome: "MAYBE"},
		{ID: "3", ActionID: "a", Sequence: 3, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "x", AttemptOutcome: AttemptUnknown, From: StateUnknown},
		{ID: "3", ActionID: "a", Sequence: 3, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "x", AttemptOutcome: AttemptUnknown, To: StateFailed},
	}
	for i, e := range cases {
		t.Run(string(rune('a'+i)), func(t *testing.T) {
			stream := append(append([]Event{}, prefix...), e)
			if _, err := Reduce(stream); err == nil {
				t.Fatal("expected invalid attempt payload")
			}
		})
	}
}

func TestReduceEmptyStream(t *testing.T) {
	p, err := Reduce(nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.LastSequence != 0 || p.State != StateProposed {
		t.Fatalf("unexpected genesis: %#v", p)
	}
}
