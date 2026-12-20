// Copyright 2026 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Package contract defines side-effect-free, versioned action-ledger contracts.
// Structural validation does not authenticate identities, authorize actions,
// or prove external outcomes.
package contract

import (
	"context"
	"errors"
	"fmt"
)

const SchemaVersionV2 = 2

type (
	ActionID               string
	EventID                string
	AttemptID              string
	ReconciliationID       string
	TenantID               string
	DecisionRef            string
	EvidenceRef            string
	ObservationRef         string
	ActorRef               string
	AdapterContractVersion string
)

type Principal struct {
	Issuer  string
	Subject string
}

// Validate rejects incomplete issuer-qualified identities. It performs no
// normalization; canonicalization belongs to a separately approved boundary.
func (p Principal) Validate() error {
	if p.Issuer == "" || p.Subject == "" {
		return NewError(CodeUnauthorized, "principal requires issuer and subject", nil)
	}
	return nil
}

// SameIdentity compares the issuer-qualified identity pair exactly.
func (p Principal) SameIdentity(other Principal) bool {
	return p.Issuer == other.Issuer && p.Subject == other.Subject
}

type IdempotencyScope struct {
	TenantID  TenantID
	Principal Principal
	Key       string
}

func (s IdempotencyScope) Validate() error {
	if s.TenantID == "" || s.Key == "" {
		return NewError(CodeConflict, "idempotency scope requires tenant and key", nil)
	}
	return s.Principal.Validate()
}

type IntentDigest struct {
	Algorithm               string
	CanonicalizationVersion string
	Value                   string
}

func (d IntentDigest) Validate() error {
	if d.Algorithm == "" || d.CanonicalizationVersion == "" || d.Value == "" {
		return NewError(CodeIntegrityFailure, "intent digest and versions are required", nil)
	}
	return nil
}

type ActorKind string

const (
	ActorPrincipal ActorKind = "PRINCIPAL"
	ActorSystem    ActorKind = "SYSTEM"
	ActorOperator  ActorKind = "OPERATOR"
	ActorProvider  ActorKind = "PROVIDER"
)

type EventType string

const (
	EventActionProposed                    EventType = "ACTION_PROPOSED"
	EventActionAuthorized                  EventType = "ACTION_AUTHORIZED"
	EventActionDenied                      EventType = "ACTION_DENIED"
	EventAttemptReserved                   EventType = "ATTEMPT_RESERVED"
	EventFinalAuthorizationRevalidated     EventType = "FINAL_AUTHORIZATION_REVALIDATED"
	EventDispatchBoundaryCommitted         EventType = "DISPATCH_BOUNDARY_COMMITTED"
	EventAttemptOutcomeObserved            EventType = "ATTEMPT_OUTCOME_OBSERVED"
	EventAttemptOutcomeAccepted            EventType = "ATTEMPT_OUTCOME_ACCEPTED"
	EventReconciliationStarted             EventType = "RECONCILIATION_STARTED"
	EventReconciliationObservationRecorded EventType = "RECONCILIATION_OBSERVATION_RECORDED"
	EventReconciliationEvidenceValidated   EventType = "RECONCILIATION_EVIDENCE_VALIDATED"
	EventReconciliationInconclusive        EventType = "RECONCILIATION_INCONCLUSIVE"
	EventReconciliationResolved            EventType = "RECONCILIATION_RESOLVED"
	EventOperatorResolutionRecorded        EventType = "OPERATOR_RESOLUTION_RECORDED"
)

type Event struct {
	ID                       EventID
	ActionID                 ActionID
	TenantID                 TenantID
	Principal                Principal
	Sequence                 uint64
	SchemaVersion            uint32
	Type                     EventType
	ActorKind                ActorKind
	ActorRef                 ActorRef
	AttemptID                AttemptID
	ReconciliationID         ReconciliationID
	IntentDigest             IntentDigest
	DecisionRef              DecisionRef
	EvidenceRef              EvidenceRef
	ObservationRef           ObservationRef
	ReasonRef                string
	FencingGeneration        uint64
	ExpectedAggregateVersion uint64
	AdapterContractVersion   AdapterContractVersion
	ProviderRef              string
}

// validateActorForEvent prevents a caller principal from being treated as
// a policy engine, provider, system worker, or operator authority.
func validateActorForEvent(eventType EventType, actor ActorKind) error {
	allowed := false
	switch eventType {
	case EventActionProposed:
		allowed = actor == ActorPrincipal
	case EventActionAuthorized, EventActionDenied, EventAttemptReserved,
		EventFinalAuthorizationRevalidated, EventDispatchBoundaryCommitted,
		EventAttemptOutcomeAccepted, EventReconciliationEvidenceValidated,
		EventReconciliationResolved:
		allowed = actor == ActorSystem
	case EventAttemptOutcomeObserved:
		allowed = actor == ActorProvider || actor == ActorSystem
	case EventReconciliationStarted, EventReconciliationInconclusive:
		allowed = actor == ActorSystem || actor == ActorOperator
	case EventReconciliationObservationRecorded:
		allowed = actor == ActorProvider || actor == ActorSystem || actor == ActorOperator
	case EventOperatorResolutionRecorded:
		allowed = actor == ActorOperator
	default:
		return NewError(CodeIntegrityFailure, "unknown security-relevant event type", nil)
	}
	if !allowed {
		return NewError(CodeUnauthorized, "actor kind is not permitted for event type", nil)
	}
	return nil
}

func (e Event) Validate() error {
	if e.ID == "" || e.ActionID == "" || e.TenantID == "" || e.Sequence == 0 {
		return NewError(CodeIntegrityFailure, "event identity, tenant, and positive sequence are required", nil)
	}
	if e.SchemaVersion != SchemaVersionV2 {
		return NewError(CodeIntegrityFailure, fmt.Sprintf("unsupported event schema version %d", e.SchemaVersion), nil)
	}
	if err := e.Principal.Validate(); err != nil {
		return err
	}
	if err := e.IntentDigest.Validate(); err != nil {
		return err
	}
	if e.ActorRef == "" {
		return NewError(CodeIntegrityFailure, "event actor reference is required", nil)
	}
	if err := validateActorForEvent(e.Type, e.ActorKind); err != nil {
		return err
	}

	switch e.Type {
	case EventActionProposed:
		return e.IntentDigest.Validate()
	case EventActionAuthorized:
		if err := e.IntentDigest.Validate(); err != nil {
			return err
		}
		if e.DecisionRef == "" {
			return NewError(CodeIntegrityFailure, "authorization decision reference required", nil)
		}
	case EventActionDenied:
		if e.DecisionRef == "" && e.ReasonRef == "" {
			return NewError(CodeIntegrityFailure, "denial decision or reason reference required", nil)
		}
	case EventAttemptReserved:
		if err := e.validateDispatchBinding(); err != nil {
			return err
		}
	case EventFinalAuthorizationRevalidated:
		if err := e.validateDispatchBinding(); err != nil {
			return err
		}
		if e.DecisionRef == "" {
			return NewError(CodeIntegrityFailure, "fresh authorization decision reference required", nil)
		}
	case EventDispatchBoundaryCommitted:
		if err := e.validateDispatchBinding(); err != nil {
			return err
		}
	case EventAttemptOutcomeObserved:
		if e.AttemptID == "" || e.ObservationRef == "" {
			return NewError(CodeIntegrityFailure, "attempt and observation reference required", nil)
		}
	case EventAttemptOutcomeAccepted:
		if e.AttemptID == "" || e.EvidenceRef == "" {
			return NewError(CodeIntegrityFailure, "attempt and validated evidence reference required", nil)
		}
	case EventReconciliationStarted:
		if err := e.validateReconciliationBinding(); err != nil {
			return err
		}
	case EventReconciliationObservationRecorded:
		if err := e.validateReconciliationBinding(); err != nil {
			return err
		}
		if e.ObservationRef == "" {
			return NewError(CodeIntegrityFailure, "reconciliation raw observation reference required", nil)
		}
	case EventReconciliationEvidenceValidated:
		if err := e.validateReconciliationBinding(); err != nil {
			return err
		}
		if e.ObservationRef == "" || e.EvidenceRef == "" {
			return NewError(CodeIntegrityFailure, "reconciliation observation and validated evidence references required", nil)
		}
	case EventReconciliationInconclusive:
		if err := e.validateReconciliationBinding(); err != nil {
			return err
		}
		if e.ReasonRef == "" {
			return NewError(CodeIntegrityFailure, "reconciliation inconclusive reason required", nil)
		}
	case EventReconciliationResolved:
		if err := e.validateReconciliationBinding(); err != nil {
			return err
		}
		if e.EvidenceRef == "" {
			return NewError(CodeIntegrityFailure, "resolution requires validated evidence", nil)
		}
	case EventOperatorResolutionRecorded:
		if e.ActorKind != ActorOperator || e.ReasonRef == "" || e.EvidenceRef == "" {
			return NewError(CodeUnauthorized, "operator resolution requires operator actor, authority decision, rationale, and reviewed evidence", nil)
		}
		if err := e.validateReconciliationBinding(); err != nil {
			return NewError(CodeUnauthorized, "operator resolution lacks complete action, attempt, intent, provider, version, fence, or authority binding", err)
		}
	default:
		return NewError(CodeIntegrityFailure, "unknown security-relevant event type", nil)
	}
	return nil
}

// validateDispatchBinding requires the adapter/provider and concurrency scope
// at every reservation, revalidation, and dispatch boundary.
func (e Event) validateDispatchBinding() error {
	if e.AttemptID == "" || e.FencingGeneration == 0 ||
		e.ExpectedAggregateVersion == 0 || e.AdapterContractVersion == "" ||
		e.ProviderRef == "" {
		return NewError(CodeIntegrityFailure, "attempt, adapter/provider, expected aggregate version, and fencing generation required", nil)
	}
	return nil
}

// validateReconciliationBinding checks that a reconciliation event carries the
// complete ratified scope. It does not verify the authority decision, provider,
// adapter, observation, or evidence; those require trusted verifiers.
func (e Event) validateReconciliationBinding() error {
	if e.AttemptID == "" || e.ReconciliationID == "" ||
		e.AdapterContractVersion == "" || e.ProviderRef == "" ||
		e.ExpectedAggregateVersion == 0 || e.FencingGeneration == 0 ||
		e.DecisionRef == "" {
		return NewError(CodeIntegrityFailure, "reconciliation requires action/attempt scope, intent, adapter/provider, expected version, fencing generation, and authority decision", nil)
	}
	return nil
}

type AttemptOutcome string

const (
	OutcomeSucceeded           AttemptOutcome = "SUCCEEDED"
	OutcomeDefiniteNotExecuted AttemptOutcome = "DEFINITE_NOT_EXECUTED"
	OutcomeDefiniteFailure     AttemptOutcome = "DEFINITE_FAILURE"
	OutcomeUnknown             AttemptOutcome = "UNKNOWN"
)

type RetryAuthorization struct {
	ActionID                          ActionID
	TenantID                          TenantID
	Principal                         Principal
	IntentDigest                      IntentDigest
	AdapterContractVersion            AdapterContractVersion
	ProviderRef                       string
	ExpectedAggregateVersion          uint64
	FencingGeneration                 uint64
	PriorOutcome                      AttemptOutcome
	PreviousAttemptID                 AttemptID
	AuthoritativeNonExecutionEvidence EvidenceRef
	FreshDecision                     DecisionRef
	NewAttemptID                      AttemptID
}

func (r RetryAuthorization) Validate() error {
	if r.ActionID == "" || r.TenantID == "" || r.AdapterContractVersion == "" ||
		r.ProviderRef == "" || r.ExpectedAggregateVersion == 0 || r.FencingGeneration == 0 {
		return NewError(CodeIntegrityFailure, "retry requires action, tenant, adapter/provider, expected aggregate version, and fencing binding", nil)
	}
	if err := r.Principal.Validate(); err != nil {
		return err
	}
	if err := r.IntentDigest.Validate(); err != nil {
		return err
	}
	if r.PriorOutcome != OutcomeDefiniteNotExecuted ||
		r.PreviousAttemptID == "" ||
		r.AuthoritativeNonExecutionEvidence == "" ||
		r.FreshDecision == "" ||
		r.NewAttemptID == "" ||
		r.NewAttemptID == r.PreviousAttemptID {
		return NewError(CodeUnknownOutcome, "retry requires authoritative non-execution evidence, a fresh decision, and a distinct attempt ID", nil)
	}
	return nil
}

// ValidateDispatchOrder validates a complete, caller-supplied action event
// stream for local sequence continuity, uniqueness, immutable scope, and the
// reservation -> revalidation -> dispatch ordering. It is not a distributed
// fencing check, durable-integrity proof, or authorization decision.
func ValidateDispatchOrder(events []Event, action ActionID, attempt AttemptID, generation uint64) error {
	if action == "" || attempt == "" || generation == 0 {
		return NewError(CodeConflict, "action, attempt, and non-zero fencing generation are required", nil)
	}

	seenIDs := make(map[EventID]struct{}, len(events))
	var (
		expectedSequence uint64 = 1
		scopeSet         bool
		proposed         bool
		authorized       bool
		denied           bool
		tenant           TenantID
		principal        Principal
		intent           IntentDigest
		adapterVersion   AdapterContractVersion
		providerRef      string
		reserved         bool
		revalidated      bool
		dispatched       bool
	)
	for _, e := range events {
		if err := e.Validate(); err != nil {
			return NewError(CodeIntegrityFailure, "invalid event in supplied stream", err)
		}
		if _, exists := seenIDs[e.ID]; exists {
			return NewError(CodeIntegrityFailure, "duplicate event ID in supplied stream", nil)
		}
		seenIDs[e.ID] = struct{}{}
		if e.ActionID != action {
			continue
		}
		if e.Sequence != expectedSequence {
			return NewError(CodeIntegrityFailure, "action event sequence is not contiguous and ordered", nil)
		}
		expectedSequence++
		if !scopeSet {
			tenant, principal, intent = e.TenantID, e.Principal, e.IntentDigest
			scopeSet = true
		} else if e.TenantID != tenant || !e.Principal.SameIdentity(principal) || e.IntentDigest != intent {
			return NewError(CodeIntegrityFailure, "action event tenant, principal, or immutable intent binding changed", nil)
		}

		switch e.Type {
		case EventActionProposed:
			if proposed || authorized || denied {
				return NewError(CodeIntegrityFailure, "action proposal is duplicated or out of order", nil)
			}
			proposed = true
		case EventActionAuthorized:
			if !proposed || authorized || denied {
				return NewError(CodeUnauthorized, "action authorization must follow one proposal and precede denial", nil)
			}
			authorized = true
		case EventActionDenied:
			if !proposed || denied {
				return NewError(CodeIntegrityFailure, "action denial is duplicated or lacks proposal", nil)
			}
			denied = true
		}
		if e.AttemptID != attempt {
			continue
		}
		switch e.Type {
		case EventAttemptReserved:
			if !proposed || !authorized || denied {
				return NewError(CodeUnauthorized, "attempt reservation requires prior action authorization and no denial", nil)
			}
			if e.ExpectedAggregateVersion != e.Sequence {
				return NewError(CodeConflict, "reservation expected aggregate version must match its event sequence", nil)
			}
			if adapterVersion == "" {
				adapterVersion, providerRef = e.AdapterContractVersion, e.ProviderRef
			} else if adapterVersion != e.AdapterContractVersion || providerRef != e.ProviderRef {
				return NewError(CodeIntegrityFailure, "attempt adapter/provider binding changed across dispatch events", nil)
			}
			if reserved || revalidated || dispatched || e.FencingGeneration != generation {
				return NewError(CodeConflict, "duplicate, late, or mismatched attempt reservation", nil)
			}
			reserved = true
		case EventFinalAuthorizationRevalidated:
			if e.ExpectedAggregateVersion != e.Sequence {
				return NewError(CodeConflict, "revalidation expected aggregate version must match its event sequence", nil)
			}
			if adapterVersion != e.AdapterContractVersion || providerRef != e.ProviderRef {
				return NewError(CodeIntegrityFailure, "revalidation adapter/provider differs from reservation", nil)
			}
			if !reserved || revalidated || dispatched || e.FencingGeneration != generation {
				return NewError(CodeConflict, "final authorization revalidation must occur exactly once after reservation with the same fence", nil)
			}
			revalidated = true
		case EventDispatchBoundaryCommitted:
			if e.ExpectedAggregateVersion != e.Sequence {
				return NewError(CodeConflict, "dispatch expected aggregate version must match its event sequence", nil)
			}
			if adapterVersion != e.AdapterContractVersion || providerRef != e.ProviderRef {
				return NewError(CodeIntegrityFailure, "dispatch boundary adapter/provider differs from reservation", nil)
			}
			if !reserved || !revalidated || dispatched || e.FencingGeneration != generation {
				return NewError(CodeConflict, "dispatch boundary requires one matching reservation and revalidation", nil)
			}
			dispatched = true
		}
	}
	if !scopeSet || !proposed || !authorized || denied || !reserved || !revalidated || !dispatched {
		return NewError(CodeConflict, "complete action stream lacks matching reservation, final revalidation, or dispatch boundary", nil)
	}
	return nil
}

type ErrorCode string

const (
	CodeNotFound            ErrorCode = "NOT_FOUND"
	CodeConflict            ErrorCode = "CONFLICT"
	CodeIdempotencyConflict ErrorCode = "IDEMPOTENCY_CONFLICT"
	CodeUnavailable         ErrorCode = "UNAVAILABLE"
	CodeIntegrityFailure    ErrorCode = "INTEGRITY_FAILURE"
	CodeUnauthorized        ErrorCode = "UNAUTHORIZED"
	CodeStaleDecision       ErrorCode = "STALE_DECISION"
	CodeUnknownOutcome      ErrorCode = "UNKNOWN_OUTCOME"
)

type ContractError struct {
	Code    ErrorCode
	Message string
	Cause   error
}

func (e *ContractError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *ContractError) Unwrap() error { return e.Cause }

func (e *ContractError) Is(target error) bool {
	var other *ContractError
	return errors.As(target, &other) && e.Code == other.Code
}

func NewError(code ErrorCode, message string, cause error) error {
	return &ContractError{Code: code, Message: message, Cause: cause}
}

func IsCode(err error, code ErrorCode) bool {
	var ce *ContractError
	return errors.As(err, &ce) && ce.Code == code
}

// Interfaces describe future boundaries only. Implementations must prove
// their own atomicity, authorization, and concurrency guarantees.
type ActionRepository interface {
	CreateOrResolve(context.Context, IdempotencyScope, IntentDigest) (ActionID, error)
	LoadAction(context.Context, ActionID) ([]Event, error)
	AppendEvent(context.Context, ActionID, uint64, Event) error // atomic compare-and-append
	LoadEvents(context.Context, ActionID) ([]Event, error)      // immutable, sequence ordered
	VerifyProjectionIntegrity(context.Context, ActionID) error
}

type AttemptCoordinator interface {
	Reserve(context.Context, ActionID, AttemptID, uint64) (uint64, error)    // single winner; monotonic generation
	ValidateCurrentFence(context.Context, ActionID, AttemptID, uint64) error // checked at guarded boundary
}

type DecisionVerifier interface {
	VerifyDecision(context.Context, DecisionRef, Principal, TenantID, ActionID, IntentDigest) error
}

type EvidenceVerifier interface {
	VerifyEvidence(context.Context, EvidenceRef, ActionID, AttemptID, TenantID, Principal, IntentDigest, AdapterContractVersion) error
}

// ReconciliationBinding carries the immutable scope and concurrency/authority
// inputs required by every reconciliation command. Callers must still verify
// decisions and evidence through trusted implementations.
type ReconciliationBinding struct {
	ReconciliationID         ReconciliationID
	ActionID                 ActionID
	AttemptID                AttemptID
	TenantID                 TenantID
	Principal                Principal
	IntentDigest             IntentDigest
	AdapterContractVersion   AdapterContractVersion
	ProviderRef              string
	ExpectedAggregateVersion uint64
	FencingGeneration        uint64
	ActorKind                ActorKind
	ActorRef                 ActorRef
	AuthorityDecision        DecisionRef
}

func (b ReconciliationBinding) Validate() error {
	if b.ReconciliationID == "" || b.ActionID == "" || b.AttemptID == "" ||
		b.TenantID == "" || b.AdapterContractVersion == "" || b.ProviderRef == "" ||
		b.ExpectedAggregateVersion == 0 || b.FencingGeneration == 0 ||
		b.ActorRef == "" || b.AuthorityDecision == "" {
		return NewError(CodeIntegrityFailure, "reconciliation binding is incomplete", nil)
	}
	if b.ActorKind != ActorSystem && b.ActorKind != ActorOperator && b.ActorKind != ActorProvider {
		return NewError(CodeUnauthorized, "principal actors cannot issue reconciliation commands", nil)
	}
	if err := b.Principal.Validate(); err != nil {
		return err
	}
	return b.IntentDigest.Validate()
}

type ReconciliationObservationCommand struct {
	Binding        ReconciliationBinding
	ObservationRef ObservationRef
}

func (c ReconciliationObservationCommand) Validate() error {
	if err := c.Binding.Validate(); err != nil {
		return err
	}
	if c.ObservationRef == "" {
		return NewError(CodeIntegrityFailure, "raw observation reference is required", nil)
	}
	return nil
}

type ReconciliationEvidenceCommand struct {
	Binding        ReconciliationBinding
	ObservationRef ObservationRef
	EvidenceRef    EvidenceRef
}

func (c ReconciliationEvidenceCommand) Validate() error {
	if c.Binding.ActorKind != ActorSystem {
		return NewError(CodeUnauthorized, "validated evidence must be recorded by a trusted system actor", nil)
	}
	if err := c.Binding.Validate(); err != nil {
		return err
	}
	if c.ObservationRef == "" || c.EvidenceRef == "" {
		return NewError(CodeIntegrityFailure, "observation and validated evidence references are required", nil)
	}
	return nil
}

type ReconciliationResolutionCommand struct {
	Binding     ReconciliationBinding
	EvidenceRef EvidenceRef
}

func (c ReconciliationResolutionCommand) Validate() error {
	if c.Binding.ActorKind != ActorSystem {
		return NewError(CodeUnauthorized, "evidence-based resolution requires a trusted system actor", nil)
	}
	if err := c.Binding.Validate(); err != nil {
		return err
	}
	if c.EvidenceRef == "" {
		return NewError(CodeIntegrityFailure, "validated evidence reference is required", nil)
	}
	return nil
}

type OperatorResolutionCommand struct {
	Binding     ReconciliationBinding
	EvidenceRef EvidenceRef
	ReasonRef   string
}

func (c OperatorResolutionCommand) Validate() error {
	if c.Binding.ActorKind != ActorOperator {
		return NewError(CodeUnauthorized, "operator resolution requires an operator actor", nil)
	}
	if err := c.Binding.Validate(); err != nil {
		return err
	}
	if c.EvidenceRef == "" || c.ReasonRef == "" {
		return NewError(CodeIntegrityFailure, "operator resolution requires reviewed evidence and rationale", nil)
	}
	return nil
}

type ReconciliationRepository interface {
	RecordObservation(context.Context, ReconciliationObservationCommand) error     // append-only; expected-version and fence checked atomically
	RecordValidatedEvidence(context.Context, ReconciliationEvidenceCommand) error // observation/evidence binding checked atomically
	AcceptResolution(context.Context, ReconciliationResolutionCommand) error       // system acceptance from validated evidence only
	RecordOperatorResolution(context.Context, OperatorResolutionCommand) error      // separate authority-reviewed operator path
}
