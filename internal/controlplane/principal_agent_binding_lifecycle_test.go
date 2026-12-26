// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"
	"testing"
	"time"
)

func lifecycleTestActor() PrincipalIdentity {
	return PrincipalIdentity{"https://admin.example", "human", "admin", ""}
}

func lifecycleTestRequest(action PrincipalAgentBindingAction, version int64, bindingID, reason, key string) PrincipalAgentBindingLifecycleRequest {
	request := PrincipalAgentBindingLifecycleRequest{}
	request.Action = action
	request.ExpectedVersion = version
	request.BindingID = bindingID
	request.Reason = reason
	request.IdempotencyKey = key
	request.Actor = lifecycleTestActor()
	return request
}

func TestApplyPrincipalAgentBindingLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	principal := PrincipalIdentity{"https://workload.example", "workload", "client-subject", "client-8"}
	request := lifecycleTestRequest(PrincipalAgentBindingCreate, 0, "binding-1", "approved pilot onboarding", "idem-create")
	request.Principal = principal
	request.AgentID = "agent-1"
	request.ValidFrom = now.Add(-time.Minute)

	created, event, err := ApplyPrincipalAgentBindingLifecycle(nil, request, now)
	if err != nil {
		t.Fatalf("create binding: %v", err)
	}
	if created.Status != PrincipalAgentBindingActive || created.Version != 1 ||
		event.FromVersion != 0 || event.ToVersion != 1 || event.Actor != request.Actor {
		t.Fatalf("unexpected create result: record=%+v event=%+v", created, event)
	}

	disabled, event, err := ApplyPrincipalAgentBindingLifecycle(&created,
		lifecycleTestRequest(PrincipalAgentBindingDisable, 1, created.BindingID, "suspend", "idem-disable"),
		now.Add(time.Minute))
	if err != nil || disabled.Status != PrincipalAgentBindingDisabled || disabled.Version != 2 ||
		event.FromStatus != PrincipalAgentBindingActive || event.ToStatus != PrincipalAgentBindingDisabled {
		t.Fatalf("unexpected disable result: record=%+v event=%+v err=%v", disabled, event, err)
	}

	enabled, event, err := ApplyPrincipalAgentBindingLifecycle(&disabled,
		lifecycleTestRequest(PrincipalAgentBindingEnable, 2, disabled.BindingID, "resume", "idem-enable"),
		now.Add(2*time.Minute))
	if err != nil || enabled.Status != PrincipalAgentBindingActive || enabled.Version != 3 ||
		event.FromStatus != PrincipalAgentBindingDisabled || event.ToStatus != PrincipalAgentBindingActive {
		t.Fatalf("unexpected enable result: record=%+v event=%+v err=%v", enabled, event, err)
	}

	revoked, event, err := ApplyPrincipalAgentBindingLifecycle(&enabled,
		lifecycleTestRequest(PrincipalAgentBindingRevoke, 3, enabled.BindingID, "pilot ended", "idem-revoke"),
		now.Add(3*time.Minute))
	if err != nil || revoked.Status != PrincipalAgentBindingRevoked || revoked.Version != 4 ||
		event.FromStatus != PrincipalAgentBindingActive || event.ToStatus != PrincipalAgentBindingRevoked {
		t.Fatalf("unexpected revoke result: record=%+v event=%+v err=%v", revoked, event, err)
	}
	if revoked.Principal != created.Principal || revoked.AgentID != created.AgentID ||
		!revoked.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("lifecycle mutation changed immutable binding identity")
	}
}

func TestApplyPrincipalAgentBindingLifecycleRejectsInvalidRequests(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	valid := lifecycleTestRequest(PrincipalAgentBindingCreate, 0, "binding-1", "approved", "idem-1")
	valid.Principal = PrincipalIdentity{"https://issuer.example", "workload", "subject", ""}
	valid.AgentID = "agent-1"
	valid.ValidFrom = now

	tests := []struct {
		name    string
		request PrincipalAgentBindingLifecycleRequest
		want    error
	}{
		{"missing reason", func() PrincipalAgentBindingLifecycleRequest { r := valid; r.Reason = ""; return r }(), ErrBindingLifecycleInvalid},
		{"missing idempotency", func() PrincipalAgentBindingLifecycleRequest { r := valid; r.IdempotencyKey = ""; return r }(), ErrBindingLifecycleInvalid},
		{"missing actor", func() PrincipalAgentBindingLifecycleRequest { r := valid; r.Actor = PrincipalIdentity{}; return r }(), ErrBindingLifecycleUnauthorized},
		{"missing subject", func() PrincipalAgentBindingLifecycleRequest { r := valid; r.Principal.SubjectID = ""; return r }(), ErrBindingLifecycleInvalid},
		{"missing agent", func() PrincipalAgentBindingLifecycleRequest { r := valid; r.AgentID = ""; return r }(), ErrBindingLifecycleInvalid},
		{"invalid validity", func() PrincipalAgentBindingLifecycleRequest {
			r := valid
			until := now
			r.ValidUntil = &until
			return r
		}(), ErrBindingLifecycleInvalid},
		{"nonzero create version", func() PrincipalAgentBindingLifecycleRequest { r := valid; r.ExpectedVersion = 1; return r }(), ErrBindingLifecycleConflict},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := ApplyPrincipalAgentBindingLifecycle(nil, test.request, now)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestApplyPrincipalAgentBindingLifecycleRejectsStaleAndTerminalTransitions(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	record := PrincipalAgentBindingRecord{}
	record.BindingID = "binding-1"
	record.Principal = PrincipalIdentity{"https://issuer.example", "workload", "subject", ""}
	record.AgentID = "agent-1"
	record.Status = PrincipalAgentBindingRevoked
	record.ValidFrom = now.Add(-2 * time.Hour)
	record.Version = 4
	record.CreatedAt = now.Add(-time.Hour)
	record.UpdatedAt = now.Add(-time.Minute)

	base := lifecycleTestRequest(PrincipalAgentBindingEnable, 4, record.BindingID, "reactivate", "idem-enable")
	stale := lifecycleTestRequest(PrincipalAgentBindingRevoke, 3, record.BindingID, "stale", "idem-stale")
	wrongID := lifecycleTestRequest(PrincipalAgentBindingEnable, 4, "other", "wrong ID", "idem-wrong")
	create := lifecycleTestRequest(PrincipalAgentBindingCreate, 4, record.BindingID, "overwrite", "idem-create")
	tests := []struct {
		name    string
		request PrincipalAgentBindingLifecycleRequest
	}{
		{"revoked terminal", base},
		{"stale version", stale},
		{"wrong binding ID", wrongID},
		{"create overwrite", create},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := ApplyPrincipalAgentBindingLifecycle(&record, test.request, now); !errors.Is(err, ErrBindingLifecycleConflict) {
				t.Fatalf("error = %v, want ErrBindingLifecycleConflict", err)
			}
		})
	}
}

func TestApplyPrincipalAgentBindingLifecycleDoesNotMutateInput(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	record := PrincipalAgentBindingRecord{}
	record.BindingID = "binding-1"
	record.Principal = PrincipalIdentity{"https://issuer.example", "workload", "subject", ""}
	record.AgentID = "agent-1"
	record.Status = PrincipalAgentBindingActive
	record.ValidFrom = now.Add(-time.Hour)
	record.Version = 1
	record.CreatedAt = now.Add(-time.Hour)
	record.UpdatedAt = now.Add(-time.Minute)
	original := record

	_, _, err := ApplyPrincipalAgentBindingLifecycle(&record,
		lifecycleTestRequest(PrincipalAgentBindingDisable, 1, record.BindingID, "suspend", "idem-disable"), now)
	if err != nil {
		t.Fatalf("disable binding: %v", err)
	}
	if record != original {
		t.Fatal("lifecycle function mutated its input record")
	}
}
