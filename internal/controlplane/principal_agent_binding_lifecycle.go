// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package controlplane

import (
	"errors"
	"math"
	"strings"
	"time"
)

type PrincipalAgentBindingStatus string

const (
	PrincipalAgentBindingActive   PrincipalAgentBindingStatus = "active"
	PrincipalAgentBindingDisabled PrincipalAgentBindingStatus = "disabled"
	PrincipalAgentBindingRevoked  PrincipalAgentBindingStatus = "revoked"
)

type PrincipalAgentBindingAction string

const (
	PrincipalAgentBindingCreate  PrincipalAgentBindingAction = "create"
	PrincipalAgentBindingEnable  PrincipalAgentBindingAction = "enable"
	PrincipalAgentBindingDisable PrincipalAgentBindingAction = "disable"
	PrincipalAgentBindingRevoke  PrincipalAgentBindingAction = "revoke"
)

var (
	ErrBindingLifecycleInvalid      = errors.New("principal-agent binding lifecycle request is invalid")
	ErrBindingLifecycleConflict     = errors.New("principal-agent binding lifecycle state conflict")
	ErrBindingLifecycleUnauthorized = errors.New("principal-agent binding lifecycle actor is invalid")
)

// PrincipalIdentity is the canonical, issuer-qualified identity of an actor.
// It must be constructed by a trusted authentication adapter from a verified
// token; this value type does not authenticate or authorize the actor.
type PrincipalIdentity struct {
	Issuer        string
	PrincipalKind string
	SubjectID     string
	ClientID      string
}

// PrincipalAgentBindingRecord is the immutable identity mapping plus its
// lifecycle state. Persistence adapters must enforce uniqueness and CAS.
type PrincipalAgentBindingRecord struct {
	BindingID  string
	Principal  PrincipalIdentity
	AgentID    string
	Status     PrincipalAgentBindingStatus
	ValidFrom  time.Time
	ValidUntil *time.Time
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// PrincipalAgentBindingLifecycleRequest describes one requested transition.
// Actor is attribution data supplied by a trusted caller, not proof of authority.
type PrincipalAgentBindingLifecycleRequest struct {
	Action          PrincipalAgentBindingAction
	ExpectedVersion int64
	BindingID       string
	Principal       PrincipalIdentity
	AgentID         string
	ValidFrom       time.Time
	ValidUntil      *time.Time
	Reason          string
	ChangeReference string
	IdempotencyKey  string
	Actor           PrincipalIdentity
}

// PrincipalAgentBindingLifecycleEvent is the audit payload that must be
// committed atomically with the corresponding record mutation.
type PrincipalAgentBindingLifecycleEvent struct {
	BindingID       string
	Action          PrincipalAgentBindingAction
	FromStatus      PrincipalAgentBindingStatus
	ToStatus        PrincipalAgentBindingStatus
	FromVersion     int64
	ToVersion       int64
	Actor           PrincipalIdentity
	Reason          string
	ChangeReference string
	IdempotencyKey  string
	OccurredAt      time.Time
}

// ApplyPrincipalAgentBindingLifecycle validates a single state transition.
// It is deliberately side-effect free: callers must persist the returned
// record and event atomically using a trusted, separately authorized boundary.
func ApplyPrincipalAgentBindingLifecycle(
	current *PrincipalAgentBindingRecord,
	request PrincipalAgentBindingLifecycleRequest,
	now time.Time,
) (PrincipalAgentBindingRecord, PrincipalAgentBindingLifecycleEvent, error) {
	if err := validateLifecycleRequest(request, now); err != nil {
		return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, err
	}

	if current == nil {
		if request.Action != PrincipalAgentBindingCreate || request.ExpectedVersion != 0 {
			return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleConflict
		}
		if !canonicalNonEmpty(request.BindingID) ||
			!canonicalNonEmpty(request.AgentID) ||
			!validPrincipalIdentity(request.Principal) ||
			request.ValidFrom.IsZero() ||
			(request.ValidUntil != nil && !request.ValidUntil.After(request.ValidFrom)) {
			return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleInvalid
		}
		record := PrincipalAgentBindingRecord{
			BindingID:  request.BindingID,
			Principal:  request.Principal,
			AgentID:    request.AgentID,
			Status:     PrincipalAgentBindingActive,
			ValidFrom:  request.ValidFrom.UTC(),
			ValidUntil: cloneBindingTime(request.ValidUntil),
			Version:    1,
			CreatedAt:  now.UTC(),
			UpdatedAt:  now.UTC(),
		}
		event := newBindingLifecycleEvent(request, "", PrincipalAgentBindingActive, 0, 1, now)
		return record, event, nil
	}

	// Reject corrupt persisted state before evaluating request conflicts so
	// malformed records cannot be misreported as ordinary stale/CAS conflicts.
	if !validPersistedBindingRecord(*current) {
		return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleInvalid
	}
	if request.Action == PrincipalAgentBindingCreate ||
		request.ExpectedVersion != current.Version ||
		current.Version == math.MaxInt64 ||
		request.BindingID != current.BindingID {
		return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleConflict
	}
	// Lifecycle timestamps must be monotonic relative to the persisted record.
	if !current.UpdatedAt.IsZero() && now.Before(current.UpdatedAt) {
		return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleConflict
	}
	// Existing identity fields are immutable. Update requests must not smuggle
	// a new principal, agent, or validity interval through lifecycle transitions.
	if request.Principal != (PrincipalIdentity{}) ||
		request.AgentID != "" ||
		!request.ValidFrom.IsZero() ||
		request.ValidUntil != nil {
		return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleInvalid
	}

	nextStatus := PrincipalAgentBindingStatus("")
	switch request.Action {
	case PrincipalAgentBindingEnable:
		if current.Status != PrincipalAgentBindingDisabled ||
			now.Before(current.ValidFrom) ||
			(current.ValidUntil != nil && !now.Before(*current.ValidUntil)) {
			return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleConflict
		}
		nextStatus = PrincipalAgentBindingActive
	case PrincipalAgentBindingDisable:
		if current.Status != PrincipalAgentBindingActive {
			return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleConflict
		}
		nextStatus = PrincipalAgentBindingDisabled
	case PrincipalAgentBindingRevoke:
		if current.Status != PrincipalAgentBindingActive && current.Status != PrincipalAgentBindingDisabled {
			return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleConflict
		}
		nextStatus = PrincipalAgentBindingRevoked
	default:
		return PrincipalAgentBindingRecord{}, PrincipalAgentBindingLifecycleEvent{}, ErrBindingLifecycleInvalid
	}

	record := *current
	record.ValidUntil = cloneBindingTime(current.ValidUntil)
	record.Status = nextStatus
	record.Version++
	record.UpdatedAt = now.UTC()
	event := newBindingLifecycleEvent(request, current.Status, nextStatus, current.Version, record.Version, now)
	return record, event, nil
}

func validPersistedBindingRecord(record PrincipalAgentBindingRecord) bool {
	if !canonicalNonEmpty(record.BindingID) ||
		!validPrincipalIdentity(record.Principal) ||
		!canonicalNonEmpty(record.AgentID) ||
		record.ValidFrom.IsZero() ||
		record.Version < 1 {
		return false
	}
	switch record.Status {
	case PrincipalAgentBindingActive, PrincipalAgentBindingDisabled, PrincipalAgentBindingRevoked:
	default:
		return false
	}
	return record.ValidUntil == nil || record.ValidUntil.After(record.ValidFrom)
}

func validateLifecycleRequest(request PrincipalAgentBindingLifecycleRequest, now time.Time) error {
	if now.IsZero() || !canonicalNonEmpty(request.Reason) ||
		!canonicalNonEmpty(request.IdempotencyKey) {
		return ErrBindingLifecycleInvalid
	}
	if !validPrincipalIdentity(request.Actor) {
		return ErrBindingLifecycleUnauthorized
	}
	return nil
}

func canonicalNonEmpty(value string) bool {
	return value != "" && value == strings.TrimSpace(value)
}

func validPrincipalIdentity(identity PrincipalIdentity) bool {
	return canonicalNonEmpty(identity.Issuer) &&
		canonicalNonEmpty(identity.PrincipalKind) &&
		canonicalNonEmpty(identity.SubjectID) &&
		identity.ClientID == strings.TrimSpace(identity.ClientID)
}

func cloneBindingTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := value.UTC()
	return &cloned
}

func newBindingLifecycleEvent(
	request PrincipalAgentBindingLifecycleRequest,
	fromStatus, toStatus PrincipalAgentBindingStatus,
	fromVersion, toVersion int64,
	now time.Time,
) PrincipalAgentBindingLifecycleEvent {
	return PrincipalAgentBindingLifecycleEvent{
		BindingID:       request.BindingID,
		Action:          request.Action,
		FromStatus:      fromStatus,
		ToStatus:        toStatus,
		FromVersion:     fromVersion,
		ToVersion:       toVersion,
		Actor:           request.Actor,
		Reason:          strings.TrimSpace(request.Reason),
		ChangeReference: strings.TrimSpace(request.ChangeReference),
		IdempotencyKey:  strings.TrimSpace(request.IdempotencyKey),
		OccurredAt:      now.UTC(),
	}
}
