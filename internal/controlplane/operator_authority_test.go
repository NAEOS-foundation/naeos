// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func f09Principal() CanonicalPrincipalKey {
	return CanonicalPrincipalKey{
		Issuer:              "https://identity.example.test",
		Audience:            "naeos-control-plane",
		TokenProfileID:      "reviewed-human-oidc-v1",
		TokenProfileVersion: 1,
		PrincipalKind:       OperatorPrincipalHuman,
		SubjectID:           "subject-123",
		ClientID:            "operator-console",
	}
}

func f09Entitlement(now time.Time) OperatorEntitlement {
	return OperatorEntitlement{
		ID: "entitlement-1", Version: 3, TenantID: "tenant-1",
		Principal: f09Principal(), Permission: OperatorPermissionExecutionReconcile,
		ExecutionID: "execution-1", Action: "execution.reconcile",
		AttemptID: "attempt-1", Status: "active",
		NotBefore: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute),
	}
}

func f09Binding() ReconciliationAuthorityBinding {
	return ReconciliationAuthorityBinding{
		TenantID: "tenant-1", ExecutionID: "execution-1",
		Action: "execution.reconcile", AttemptID: "attempt-1",
	}
}

func TestCanonicalPrincipalRequiresCompleteHumanIdentity(t *testing.T) {
	valid := f09Principal()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid principal rejected: %v", err)
	}
	if got := (CanonicalPrincipalKey{Issuer: valid.Issuer, Audience: valid.Audience, TokenProfileID: valid.TokenProfileID, TokenProfileVersion: valid.TokenProfileVersion, PrincipalKind: valid.PrincipalKind, SubjectID: valid.SubjectID}); got.ClientID != "" {
		t.Fatal("empty ClientID must be preserved")
	}
	tests := map[string]func(*CanonicalPrincipalKey){
		"missing issuer":               func(p *CanonicalPrincipalKey) { p.Issuer = "" },
		"missing audience":             func(p *CanonicalPrincipalKey) { p.Audience = "" },
		"missing profile":              func(p *CanonicalPrincipalKey) { p.TokenProfileID = "" },
		"missing profile version":      func(p *CanonicalPrincipalKey) { p.TokenProfileVersion = 0 },
		"missing subject":              func(p *CanonicalPrincipalKey) { p.SubjectID = "" },
		"missing kind":                 func(p *CanonicalPrincipalKey) { p.PrincipalKind = "" },
		"service principal":            func(p *CanonicalPrincipalKey) { p.PrincipalKind = "service" },
		"agent principal":              func(p *CanonicalPrincipalKey) { p.PrincipalKind = "agent" },
		"issuer leading whitespace":    func(p *CanonicalPrincipalKey) { p.Issuer = " " + p.Issuer },
		"audience trailing whitespace": func(p *CanonicalPrincipalKey) { p.Audience += " " },
		"profile leading whitespace":   func(p *CanonicalPrincipalKey) { p.TokenProfileID = " " + p.TokenProfileID },
		"subject trailing whitespace":  func(p *CanonicalPrincipalKey) { p.SubjectID += " " },
		"kind whitespace":              func(p *CanonicalPrincipalKey) { p.PrincipalKind += " " },
		"client whitespace":            func(p *CanonicalPrincipalKey) { p.ClientID = " " + p.ClientID },
	}
	for name, mutate := range tests {
	for name, mutate := range map[string]func(*CanonicalPrincipalKey){
		"missing issuer":          func(p *CanonicalPrincipalKey) { p.Issuer = "" },
		"missing audience":        func(p *CanonicalPrincipalKey) { p.Audience = "" },
		"missing profile":         func(p *CanonicalPrincipalKey) { p.TokenProfileID = "" },
		"missing profile version": func(p *CanonicalPrincipalKey) { p.TokenProfileVersion = 0 },
		"missing subject":         func(p *CanonicalPrincipalKey) { p.SubjectID = "" },
		"missing kind":            func(p *CanonicalPrincipalKey) { p.PrincipalKind = "" },
		"service principal": func(p *CanonicalPrincipalKey) {
			p.PrincipalKind = "service"
		},
		"agent principal": func(p *CanonicalPrincipalKey) { p.PrincipalKind = "agent" },
	} {
		t.Run(name, func(t *testing.T) {
			got := valid
			mutate(&got)
			if err := got.Validate(); !errors.Is(err, ErrOperatorAuthorityInvalid) {
				t.Fatalf("Validate() error = %v; want ErrOperatorAuthorityInvalid", err)
			}
		})
	}
}

func TestValidateOperatorEntitlementAcceptsExactActiveBinding(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	if err := ValidateOperatorEntitlement(f09Principal(), f09Entitlement(now), f09Binding(), now, 3); err != nil {
		t.Fatalf("valid entitlement rejected: %v", err)
	}
}

func TestValidateOperatorEntitlementFailsClosed(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	tests := map[string]func(*OperatorEntitlement, *CanonicalPrincipalKey, *ReconciliationAuthorityBinding, *time.Time, *uint64){
		"wrong tenant": func(_ *OperatorEntitlement, _ *CanonicalPrincipalKey, b *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			b.TenantID = "tenant-2"
		},
		"wrong execution": func(_ *OperatorEntitlement, _ *CanonicalPrincipalKey, b *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			b.ExecutionID = "execution-2"
		},
		"wrong action": func(_ *OperatorEntitlement, _ *CanonicalPrincipalKey, b *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			b.Action = "execution.delete"
		},
		"wrong attempt": func(_ *OperatorEntitlement, _ *CanonicalPrincipalKey, b *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			b.AttemptID = "attempt-2"
		},
		"wrong principal": func(_ *OperatorEntitlement, p *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			p.SubjectID = "spoofed"
		},
		"missing permission": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			e.Permission = "naeos:read"
		},
		"inactive": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			e.Status = "suspended"
		},
		"revoked": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			revoked := now.Add(-time.Second)
			e.RevokedAt = &revoked
		},
		"not yet valid": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			e.NotBefore = now.Add(time.Second)
		},
		"expired": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			e.ExpiresAt = now
		},
		"missing version": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, v *uint64) {
			e.Version = 0
			*v = 0
		},
		"stale positive version": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, v *uint64) {
			e.Version = 3
			*v = 4
		},
		"future positive version": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, v *uint64) {
			e.Version = 4
			*v = 3
		},
		"entitlement ID whitespace": func(e *OperatorEntitlement, _ *CanonicalPrincipalKey, _ *ReconciliationAuthorityBinding, _ *time.Time, _ *uint64) {
			e.ID += " "
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			entitlement, principal, binding, at, expectedVersion := f09Entitlement(now), f09Principal(), f09Binding(), now, uint64(3)
			mutate(&entitlement, &principal, &binding, &at, &expectedVersion)
			if err := ValidateOperatorEntitlement(principal, entitlement, binding, at, expectedVersion); !errors.Is(err, ErrOperatorAuthorityInvalid) {
				t.Fatalf("ValidateOperatorEntitlement() error = %v; want ErrOperatorAuthorityInvalid", err)
			}
		})
	}
	if err := ValidateOperatorEntitlement(f09Principal(), f09Entitlement(now), f09Binding(), time.Time{}, 3); !errors.Is(err, ErrOperatorAuthorityInvalid) {
		t.Fatalf("zero server time error = %v; want ErrOperatorAuthorityInvalid", err)
	}
}

func f09Intent(now time.Time) ReconciliationIntent {
	return ReconciliationIntent{
		ID: "intent-1", Principal: f09Principal(), EntitlementID: "entitlement-1",
		EntitlementVersion: 3, DecisionID: "decision-1", Binding: f09Binding(),
		Rationale:      "Verified provider evidence supports manual disposition.",
		EvidenceRef:    "evidence://immutable/record-1",
		EvidenceSHA256: strings.Repeat("a", 64), CreatedAt: now,
		CorrelationID: "correlation-1", CausationID: "cause-1",
	}
}

func f09IntentContext(now time.Time) ReconciliationIntentValidationContext {
	return ReconciliationIntentValidationContext{
		ServerCreatedAt: now, Principal: f09Principal(),
		EntitlementID: "entitlement-1", EntitlementVersion: 3,
		DecisionID: "decision-1", Binding: f09Binding(),
		EvidenceRef: "evidence://immutable/record-1", EvidenceSHA256: strings.Repeat("a", 64),
	}
}

func TestValidateReconciliationIntentRequiresCompleteAuditablePayload(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	if err := ValidateReconciliationIntent(f09Intent(now), f09IntentContext(now)); err != nil {
		t.Fatalf("valid intent rejected: %v", err)
	}
	tests := map[string]func(*ReconciliationIntent){
		"missing actor":               func(i *ReconciliationIntent) { i.Principal.SubjectID = "" },
		"non-human actor":             func(i *ReconciliationIntent) { i.Principal.PrincipalKind = "service" },
		"missing entitlement":         func(i *ReconciliationIntent) { i.EntitlementID = "" },
		"missing entitlement version": func(i *ReconciliationIntent) { i.EntitlementVersion = 0 },
		"missing decision":            func(i *ReconciliationIntent) { i.DecisionID = "" },
		"missing tenant":              func(i *ReconciliationIntent) { i.Binding.TenantID = "" },
		"missing execution":           func(i *ReconciliationIntent) { i.Binding.ExecutionID = "" },
		"missing action":              func(i *ReconciliationIntent) { i.Binding.Action = "" },
		"missing attempt":             func(i *ReconciliationIntent) { i.Binding.AttemptID = "" },
		"missing rationale":           func(i *ReconciliationIntent) { i.Rationale = "" },
		"oversized rationale":         func(i *ReconciliationIntent) { i.Rationale = strings.Repeat("x", 1025) },
		"missing evidence reference":  func(i *ReconciliationIntent) { i.EvidenceRef = "" },
		"invalid evidence digest":     func(i *ReconciliationIntent) { i.EvidenceSHA256 = "not-a-digest" },
		"uppercase evidence digest":   func(i *ReconciliationIntent) { i.EvidenceSHA256 = strings.Repeat("A", 64) },
		"missing correlation":         func(i *ReconciliationIntent) { i.CorrelationID = "" },
		"missing causation":           func(i *ReconciliationIntent) { i.CausationID = "" },
		"missing timestamp":           func(i *ReconciliationIntent) { i.CreatedAt = time.Time{} },
		"future timestamp":            func(i *ReconciliationIntent) { i.CreatedAt = now.Add(time.Second) },
		"backdated timestamp":         func(i *ReconciliationIntent) { i.CreatedAt = now.Add(-time.Second) },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			intent := f09Intent(now)
			mutate(&intent)
			if err := ValidateReconciliationIntent(intent, f09IntentContext(now)); !errors.Is(err, ErrReconciliationIntentInvalid) {
				t.Fatalf("ValidateReconciliationIntent() error = %v; want ErrReconciliationIntentInvalid", err)
			}
		})
	}
}

func TestValidateReconciliationIntentRejectsMismatchedAuthoritativeReferences(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	tests := map[string]func(*ReconciliationIntent, *ReconciliationIntentValidationContext){
		"entitlement ID": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.EntitlementID = "entitlement-other"
		},
		"entitlement version": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) { c.EntitlementVersion = 4 },
		"decision": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.DecisionID = "decision-other"
		},
		"tenant binding": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.Binding.TenantID = "tenant-other"
		},
		"execution binding": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.Binding.ExecutionID = "execution-other"
		},
		"action binding": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.Binding.Action = "execution.cancel"
		},
		"attempt binding": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.Binding.AttemptID = "attempt-other"
		},
		"evidence reference": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.EvidenceRef = "evidence://other"
		},
		"evidence digest": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.EvidenceSHA256 = strings.Repeat("b", 64)
		},
		"server timestamp": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.ServerCreatedAt = now.Add(time.Second)
		},
		"authoritative principal mismatch": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.Principal.SubjectID = "different-subject"
		},
		"invalid authoritative principal": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) { c.Principal.SubjectID = "" },
		"missing server timestamp": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) {
			c.ServerCreatedAt = time.Time{}
		},
		"missing expected version": func(i *ReconciliationIntent, c *ReconciliationIntentValidationContext) { c.EntitlementVersion = 0 },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			intent, context := f09Intent(now), f09IntentContext(now)
			mutate(&intent, &context)
			if err := ValidateReconciliationIntent(intent, context); !errors.Is(err, ErrReconciliationIntentInvalid) {
				t.Fatalf("ValidateReconciliationIntent() error = %v; want ErrReconciliationIntentInvalid", err)
			}
		})
	}
}
