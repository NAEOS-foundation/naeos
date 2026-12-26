// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"
	"testing"
	"time"
)

func TestApplyPrincipalAgentBindingLifecycleRejectsImmutableFieldChanges(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	current := PrincipalAgentBindingRecord{}
	current.BindingID = "binding-immutable"
	current.Principal = PrincipalIdentity{"https://issuer.example", "workload", "subject-a", ""}
	current.AgentID = "agent-a"
	current.Status = PrincipalAgentBindingActive
	current.ValidFrom = now.Add(-time.Hour)
	current.Version = 1
	base := lifecycleTestRequest(PrincipalAgentBindingDisable, 1, current.BindingID, "suspend", "idem-immutable")

	tests := []struct {
		name   string
		mutate func(*PrincipalAgentBindingLifecycleRequest)
	}{
		{"principal", func(r *PrincipalAgentBindingLifecycleRequest) {
			r.Principal = PrincipalIdentity{"https://attacker.example", "workload", "attacker", ""}
		}},
		{"agent", func(r *PrincipalAgentBindingLifecycleRequest) { r.AgentID = "attacker-agent" }},
		{"valid from", func(r *PrincipalAgentBindingLifecycleRequest) { r.ValidFrom = now.Add(time.Hour) }},
		{"valid until", func(r *PrincipalAgentBindingLifecycleRequest) { until := now.Add(time.Hour); r.ValidUntil = &until }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := base
			test.mutate(&request)
			if _, _, err := ApplyPrincipalAgentBindingLifecycle(&current, request, now); !errors.Is(err, ErrBindingLifecycleInvalid) {
				t.Fatalf("error = %v, want ErrBindingLifecycleInvalid", err)
			}
		})
	}
}

func TestApplyPrincipalAgentBindingLifecycleCannotEnableOutsideValidity(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	expiredAt := now.Add(-time.Second)
	current := PrincipalAgentBindingRecord{}
	current.BindingID = "binding-expired"
	current.Principal = PrincipalIdentity{"https://issuer.example", "workload", "subject", ""}
	current.AgentID = "agent"
	current.Status = PrincipalAgentBindingDisabled
	current.ValidFrom = now.Add(-time.Hour)
	current.ValidUntil = &expiredAt
	current.Version = 2

	request := lifecycleTestRequest(PrincipalAgentBindingEnable, 2, current.BindingID, "attempt enable after expiry", "idem-expired-enable")
	if _, _, err := ApplyPrincipalAgentBindingLifecycle(&current, request, now); !errors.Is(err, ErrBindingLifecycleConflict) {
		t.Fatalf("error = %v, want ErrBindingLifecycleConflict", err)
	}
}

func TestApplyPrincipalAgentBindingLifecycleRejectsNonCanonicalIdentity(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	request := lifecycleTestRequest(PrincipalAgentBindingCreate, 0, "binding-canonical", "approved", "idem-canonical")
	request.Principal = PrincipalIdentity{"https://issuer.example ", "workload", "subject", ""}
	request.AgentID = "agent"
	request.ValidFrom = now
	if _, _, err := ApplyPrincipalAgentBindingLifecycle(nil, request, now); !errors.Is(err, ErrBindingLifecycleInvalid) {
		t.Fatalf("error = %v, want ErrBindingLifecycleInvalid", err)
	}
}

func TestApplyPrincipalAgentBindingLifecycleRejectsCorruptPersistedRecords(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	valid := PrincipalAgentBindingRecord{
		BindingID: "binding-valid",
		Principal: PrincipalIdentity{"https://issuer.example", "workload", "subject", ""},
		AgentID:   "agent",
		Status:    PrincipalAgentBindingActive,
		ValidFrom: now.Add(-time.Hour),
		Version:   1,
	}
	tests := []struct {
		name   string
		mutate func(*PrincipalAgentBindingRecord)
	}{
		{"empty binding id", func(r *PrincipalAgentBindingRecord) { r.BindingID = "" }},
		{"noncanonical agent", func(r *PrincipalAgentBindingRecord) { r.AgentID = " agent " }},
		{"invalid principal", func(r *PrincipalAgentBindingRecord) { r.Principal.SubjectID = "" }},
		{"zero valid from", func(r *PrincipalAgentBindingRecord) { r.ValidFrom = time.Time{} }},
		{"invalid validity interval", func(r *PrincipalAgentBindingRecord) { until := now.Add(-2 * time.Hour); r.ValidUntil = &until }},
		{"unknown status", func(r *PrincipalAgentBindingRecord) { r.Status = "pending" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record := valid
			test.mutate(&record)
			request := lifecycleTestRequest(PrincipalAgentBindingDisable, 1, valid.BindingID, "suspend", "idem-corrupt")
			if _, _, err := ApplyPrincipalAgentBindingLifecycle(&record, request, now); !errors.Is(err, ErrBindingLifecycleInvalid) {
				t.Fatalf("error = %v, want ErrBindingLifecycleInvalid", err)
			}
		})
	}
}

func TestApplyPrincipalAgentBindingLifecycleRejectsBackwardsTimestamp(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	record := PrincipalAgentBindingRecord{
		BindingID: "binding-time",
		Principal: PrincipalIdentity{"https://issuer.example", "workload", "subject", ""},
		AgentID:   "agent",
		Status:    PrincipalAgentBindingActive,
		ValidFrom: now.Add(-time.Hour),
		Version:   1,
		UpdatedAt: now.Add(time.Minute),
	}
	request := lifecycleTestRequest(PrincipalAgentBindingDisable, 1, record.BindingID, "suspend", "idem-time")
	if _, _, err := ApplyPrincipalAgentBindingLifecycle(&record, request, now); !errors.Is(err, ErrBindingLifecycleConflict) {
		t.Fatalf("error = %v, want ErrBindingLifecycleConflict", err)
	}
}

func TestApplyPrincipalAgentBindingLifecycleRejectsVersionOverflow(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	record := PrincipalAgentBindingRecord{
		BindingID: "binding-overflow",
		Principal: PrincipalIdentity{"https://issuer.example", "workload", "subject", ""},
		AgentID:   "agent",
		Status:    PrincipalAgentBindingActive,
		ValidFrom: now.Add(-time.Hour),
		Version:   int64(^uint64(0) >> 1),
	}
	request := lifecycleTestRequest(PrincipalAgentBindingDisable, record.Version, record.BindingID, "suspend", "idem-overflow")
	if _, _, err := ApplyPrincipalAgentBindingLifecycle(&record, request, now); !errors.Is(err, ErrBindingLifecycleConflict) {
		t.Fatalf("error = %v, want ErrBindingLifecycleConflict", err)
	}
}
