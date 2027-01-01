// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package evidence

import (
	"encoding/json"
	"testing"
)

func TestEvidenceRecordPersistsInvocationIDAndVerifies(t *testing.T) {
	store := NewStore()
	record, err := store.Append(EvidenceRecord{
		RequestID:    "request-001",
		InvocationID: "invocation-001",
		Actor:        "test-actor",
		Resource:     "filesystem",
		Action:       "write",
	})
	if err != nil {
		t.Fatalf("append evidence: %v", err)
	}
	if record.InvocationID != "invocation-001" {
		t.Fatalf("invocation ID = %q; want invocation-001", record.InvocationID)
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal evidence: %v", err)
	}
	var decoded EvidenceRecord
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal evidence: %v", err)
	}
	if decoded.InvocationID != record.InvocationID {
		t.Fatalf("round-trip invocation ID = %q; want %q", decoded.InvocationID, record.InvocationID)
	}
	if index, err := store.Verify(); err != nil || index != -1 {
		t.Fatalf("evidence chain verification index=%d err=%v; want -1, nil", index, err)
	}
}

func TestEvidenceRecordInvocationIDIsBoundIntoHash(t *testing.T) {
	store := NewStore()
	if _, err := store.Append(EvidenceRecord{
		RequestID:    "request-002",
		InvocationID: "invocation-original",
		Actor:        "test-actor",
		Resource:     "filesystem",
		Action:       "write",
	}); err != nil {
		t.Fatalf("append evidence: %v", err)
	}

	store.records[0].InvocationID = "invocation-tampered"
	if index, err := store.Verify(); err == nil || index != 0 {
		t.Fatalf("tampered invocation ID was not detected: index=%d err=%v", index, err)
	}
}
