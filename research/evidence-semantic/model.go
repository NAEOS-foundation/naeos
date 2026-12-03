// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0
package semantic

import "time"

// State is the semantic lifecycle state derived from observations.
type State string

const (
	StateIndeterminate     State = "INDETERMINATE"
	StateAuthorized        State = "AUTHORIZED"
	StateDispatched        State = "DISPATCHED"
	StateAttempted         State = "ATTEMPTED"
	StateEffectConfirmed   State = "EFFECT_CONFIRMED"
	StateNoEffectConfirmed State = "NO_EFFECT_CONFIRMED"
	StateConflicting       State = "CONFLICTING"
)

// ObservationState describes what an evidence source actually observed.
// It must not be inferred from an executor's success message.
type ObservationState string

const (
	ObservationDispatched ObservationState = "DISPATCHED"
	ObservationAttempted  ObservationState = "ATTEMPTED"
	ObservationEffect     ObservationState = "EFFECT_PRESENT"
	ObservationNoEffect  ObservationState = "NO_EFFECT"
)

// OperationEnvelope binds evidence to one requested operation.
type OperationEnvelope struct {
	SchemaVersion   string    `json:"schema_version"`
	OperationID     string    `json:"operation_id"`
	PrincipalID     string    `json:"principal_id"`
	Action          string    `json:"action"`
	TargetProvider  string    `json:"target_provider"`
	TargetResource  string    `json:"target_resource"`
	RequestedEffect string    `json:"requested_effect"`
	ParameterDigest string    `json:"parameter_digest"`
	ExecutionID     string    `json:"execution_id"`
	CreatedAt       time.Time `json:"created_at"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// Observation is an adapter-normalized record. The adapter is responsible for
// authenticating the native source and setting Authoritative only when the
// source is permitted to attest to the specified effect.
type Observation struct {
	Provider           string            `json:"provider"`
	TrustDomain        string            `json:"trust_domain"`
	OperationID        string            `json:"operation_id"`
	ExecutionID        string            `json:"execution_id"`
	TargetProvider     string            `json:"target_provider"`
	TargetResource     string            `json:"target_resource"`
	Action             string            `json:"action"`
	ParameterDigest    string            `json:"parameter_digest"`
	NativeTransaction  string            `json:"native_transaction_id"`
	State              ObservationState  `json:"state"`
	Authoritative      bool              `json:"authoritative"`
	ObservedAt         time.Time         `json:"observed_at"`
	ValidUntil         time.Time         `json:"valid_until"`
	EvidenceDigest     string            `json:"evidence_digest"`
}

// Policy controls how many independent authoritative trust domains are
// required to confirm an effect or its absence.
type Policy struct {
	Version                  string
	RequiredEffectDomains    int
	RequiredNoEffectDomains  int
	MaxClockSkew             time.Duration
}

// Result records the derived state and the evidence domains used.
type Result struct {
	State          State
	PolicyVersion  string
	TrustDomains   []string
	Reason         string
}
