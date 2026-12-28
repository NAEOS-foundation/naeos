// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"reflect"
	"testing"
)

func reliabilityStream() []Event {
	return []Event{
		ev("e1", "action-1", 1, EventActionStateChanged, StateProposed, StateAuthorized),
		ev("e2", "action-1", 2, EventActionStateChanged, StateAuthorized, StateDispatching),
		{ID: "e3", ActionID: "action-1", Sequence: 3, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "attempt-1", AttemptOutcome: AttemptUnknown},
		ev("e4", "action-1", 4, EventActionStateChanged, StateDispatching, StateUnknown),
		ev("e5", "action-1", 5, EventActionStateChanged, StateUnknown, StateReconciling),
		{ID: "e6", ActionID: "action-1", Sequence: 6, SchemaVersion: EventSchemaVersion, Type: EventAttemptOutcomeRecorded, AttemptID: "attempt-2", AttemptOutcome: AttemptDefiniteFailure},
		ev("e7", "action-1", 7, EventActionStateChanged, StateReconciling, StateSucceeded),
	}
}

func TestReduceReplayIsDeterministicAndDoesNotMutateInput(t *testing.T) {
	events := reliabilityStream()
	before := append([]Event(nil), events...)

	first, err := Reduce(events)
	if err != nil {
		t.Fatalf("first replay: %v", err)
	}
	second, err := Reduce(events)
	if err != nil {
		t.Fatalf("second replay: %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("replay projections differ:\nfirst:  %#v\nsecond: %#v", first, second)
	}
	if !reflect.DeepEqual(events, before) {
		t.Fatal("Reduce mutated the caller-owned event stream")
	}
	if first.State != StateSucceeded || first.LastSequence != uint64(len(events)) {
		t.Fatalf("unexpected final projection: %#v", first)
	}
	if first.Attempts["attempt-1"] != AttemptUnknown || first.Attempts["attempt-2"] != AttemptDefiniteFailure {
		t.Fatalf("attempt facts were not preserved: %#v", first.Attempts)
	}
}

func TestReduceRejectsSemanticEventTampering(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]Event)
	}{
		{"sequence rewrite", func(es []Event) { es[1].Sequence = 99 }},
		{"event ID erased", func(es []Event) { es[1].ID = "  " }},
		{"duplicate event ID", func(es []Event) { es[1].ID = es[0].ID }},
		{"aggregate rewritten", func(es []Event) { es[1].ActionID = "other-action" }},
		{"schema downgraded", func(es []Event) { es[0].SchemaVersion = 0 }},
		{"schema unknown", func(es []Event) { es[0].SchemaVersion = 65535 }},
		{"event type rewritten", func(es []Event) { es[0].Type = "TAMPERED_EVENT" }},
		{"from-state rewritten", func(es []Event) { es[1].From = StateProposed }},
		{"illegal destination", func(es []Event) { es[1].To = StateSucceeded }},
		{"attempt ID erased", func(es []Event) { es[2].AttemptID = "" }},
		{"attempt outcome rewritten", func(es []Event) { es[2].AttemptOutcome = "TAMPERED_OUTCOME" }},
		{"attempt payload adds lifecycle state", func(es []Event) { es[2].To = StateSucceeded }},
		{"duplicate attempt fact", func(es []Event) { es[5].AttemptID = es[2].AttemptID }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := reliabilityStream()
			tt.mutate(events)
			if _, err := Reduce(events); err == nil {
				t.Fatal("expected corrupted event stream to be rejected")
			}
		})
	}
}

func FuzzReduceRejectsMalformedEvent(f *testing.F) {
	for _, seed := range []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, selector byte) {
		events := reliabilityStream()
		switch selector % 12 {
		case 0:
			events[0].Sequence = 0
		case 1:
			events[1].ID = events[0].ID
		case 2:
			events[1].ActionID = ""
		case 3:
			events[0].SchemaVersion++
		case 4:
			events[0].Type = EventType("UNSUPPORTED")
		case 5:
			events[1].From = State("AMBIGUOUS")
		case 6:
			events[1].To = State("AMBIGUOUS")
		case 7:
			events[2].AttemptID = " "
		case 8:
			events[2].AttemptOutcome = AttemptOutcome("AMBIGUOUS")
		case 9:
			events[2].From = StateProposed
		case 10:
			events[5].AttemptID = events[2].AttemptID
		case 11:
			events[6].Sequence++
		}

		if _, err := Reduce(events); err == nil {
			t.Fatalf("reducer accepted malformed stream for mutation selector %d", selector%12)
		}
	})
}
