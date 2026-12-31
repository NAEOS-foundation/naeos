<!-- Copyright 2026 NAEOS contributors -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Phase 3 WP1-C — Pure Contract and Interface Implementation Plan v0.1

**Status:** AUDIT REMEDIATION IMPLEMENTED IN PR #982 — CI AND INDEPENDENT REVIEW PENDING  
**Contract authority:** `docs/security/NAEOS-PHASE3-WP1-CONTRACT-AMENDMENTS-v0.1.md` v0.1, ratified 2026-12-20  
**Implementation evidence:** `internal/actionledger/contract/types.go`, `lifecycle.go`, `types_test.go`, and `lifecycle_test.go` in PR #982. This remains a side-effect-free contract implementation; CI, independent review, and runtime/persistence acceptance are separate gates.  
**Scope:** Pure Go types, validation, deterministic model, repository/verifier interfaces, and unit tests only.

## 1. Purpose and boundaries

WP1-C translates the ratified WP1 contract into a compile-time Go API and side-effect-free model. It must not introduce persistence or runtime execution.

Allowed:
- typed command, actor, principal, event, action, attempt, reconciliation, and evidence-reference values;
- typed error codes and error wrapping;
- deterministic event validation and projection/replay;
- interfaces describing future repository, policy-decision verification, evidence verification, and fencing boundaries;
- unit and fuzz tests using in-memory values only.

Forbidden in WP1-C:
- SQL, migrations, DDL, database drivers or database connectivity;
- credentials, secrets, staging configuration or production configuration;
- network calls, provider SDKs, adapter invocation, tool execution or dispatch;
- background workers, timers, leases that claim distributed guarantees, or filesystem locks presented as distributed coordination;
- retry execution or any behavior that turns UNKNOWN into dispatch permission.

WP1-C interfaces describe required guarantees; an interface declaration is not evidence that an implementation satisfies them.

## 2. Current source baseline and compatibility rule

The current `internal/actionledger/model` package contains:
- eight lifecycle states and a conservative transition graph in `lifecycle.go`;
- schema version 1 in `reducer.go`;
- two event types: `ACTION_STATE_CHANGED` and `ATTEMPT_OUTCOME_RECORDED`;
- deterministic sequence replay and rejection of duplicate event IDs, sequence gaps, unsupported schema versions/types, aggregate mismatch, invalid transitions and duplicate attempt outcomes;
- no persistence, actor/tenant authority, event authenticity, fencing, provider evidence verification or dispatch.

WP1-C must not silently reinterpret schema-v1 events as the ratified expanded event vocabulary. Preserve the existing v1 reducer and its fixtures. Introduce an explicitly versioned v2 contract in a separate package or a clearly isolated API, with explicit conversion only where semantics are lossless. Historical events must retain their original schema and meaning.

## 3. Proposed package boundary

Proposed package: `internal/actionledger/contract`.

Responsibilities:
- immutable value types and typed commands;
- validation of required fields and local invariants;
- typed errors;
- repository and verifier interfaces;
- no stateful implementation and no external dependencies beyond the Go standard library.

The existing `internal/actionledger/model` remains the pure lifecycle reducer. WP1-C may add a versioned reducer extension only after tests establish compatibility and the event semantics are mapped to the ratified contract.

## 4. Core value types

### 4.1 Canonical identity and idempotency

Define:
- `Principal`: issuer and subject, both non-empty and compared as an issuer-qualified pair;
- `TenantID`: opaque trusted tenant identifier;
- `IdempotencyScope`: tenant, canonical principal, and idempotency key;
- `IntentDigest`: digest bytes/value plus explicit digest algorithm/canonicalization version.

The API must distinguish caller-provided request fields from trusted server-resolved identity. A caller-supplied tenant or principal is data, never authority. No normalization or canonicalization algorithm may be invented in WP1-C; the value must carry an explicit version and be produced by a separately approved canonicalization boundary.

### 4.2 Actor and event envelope

Every event carries:
- event ID, action ID, tenant ID and contiguous aggregate sequence;
- event type and schema version;
- actor kind and actor reference;
- event-specific attempt/reconciliation IDs where required;
- intent digest/version where the event depends on the immutable intent;
- references to decision, evidence, causation and correlation records where required;
- occurrence and acceptance timestamps with explicit source semantics.

Sequence, not wall-clock time, determines event order. Raw tokens, credentials, secret values and unredacted arguments are prohibited from the envelope.

### 4.3 Action and attempt

Keep action lifecycle and attempt outcome as separate dimensions.

Action lifecycle states remain the existing conservative set:
`PROPOSED`, `AUTHORIZED`, `DISPATCHING`, `SUCCEEDED`, `FAILED`, `DENIED`, `UNKNOWN`, `RECONCILING`.

Attempt outcomes remain:
`SUCCEEDED`, `DEFINITE_NOT_EXECUTED`, `DEFINITE_FAILURE`, `UNKNOWN`.

An attempt has a unique ID and immutable association with action, tenant, principal, intent digest/version and adapter contract. An attempt outcome does not itself authorize a retry.

### 4.4 Reconciliation

A reconciliation record has its own ID and binds:
- action ID and attempt ID;
- tenant and canonical principal;
- expected aggregate version and fencing generation;
- actor and authority-decision reference;
- immutable raw-observation references;
- separately validated evidence references;
- accepted resolution, if any.

Observation, validated evidence and accepted resolution are distinct types. Operator resolution is a separate actor/event path and must never be encoded as provider evidence.

## 5. Event vocabulary and validation map

Implement explicit, versioned event constants for the ratified logical vocabulary:

| Event | Required local binding |
|---|---|
| ACTION_PROPOSED | action, tenant, principal, immutable intent digest/version |
| ACTION_AUTHORIZED | action, exact intent, decision reference |
| ACTION_DENIED | action, actor and denial/decision reference; pre-dispatch only |
| ATTEMPT_RESERVED | action, unique attempt, expected aggregate version, fence generation |
| FINAL_AUTHORIZATION_REVALIDATED | action, attempt, current decision reference, intent binding |
| DISPATCH_BOUNDARY_COMMITTED | action, attempt, fence generation; follows reservation and revalidation |
| ATTEMPT_OUTCOME_OBSERVED | action, attempt, observation reference and source |
| ATTEMPT_OUTCOME_ACCEPTED | action, attempt, validated outcome/evidence reference |
| RECONCILIATION_STARTED | reconciliation, action, attempt, actor and fence generation |
| RECONCILIATION_OBSERVATION_RECORDED | reconciliation and immutable raw-observation reference |
| RECONCILIATION_EVIDENCE_VALIDATED | reconciliation, observation and validation reference |
| RECONCILIATION_INCONCLUSIVE | reconciliation and reason/reference; action remains UNKNOWN |
| RECONCILIATION_RESOLVED | reconciliation, attempt, accepted validated evidence and resulting action state |
| OPERATOR_RESOLUTION_RECORDED | operator actor, authority reference, rationale and evidence-reviewed references |

The reducer validates structure, sequence, version, event ordering, aggregate binding and legal state transitions. It does not authenticate actors, establish tenant membership, verify policy decisions, validate provider signatures, or prove external outcomes. Those are explicit verifier/repository responsibilities.

Unknown security-relevant event types and unsupported schema versions fail closed.

## 6. Typed errors

Expose stable error codes:
- `NOT_FOUND`
- `CONFLICT`
- `IDEMPOTENCY_CONFLICT`
- `UNAVAILABLE`
- `INTEGRITY_FAILURE`
- `UNAUTHORIZED`
- `STALE_DECISION`
- `UNKNOWN_OUTCOME`

Errors should carry safe machine-readable context and support `errors.Is`/wrapping. They must not embed secrets, bearer tokens or raw sensitive payloads.

Critical mapping:
- same idempotency scope/key + same digest: return the existing action;
- same scope/key + different digest: `IDEMPOTENCY_CONFLICT`;
- expected aggregate version/fence lost: `CONFLICT` or a dedicated stale-fence classification mapped to conflict;
- unsupported event/schema, sequence gap or projection mismatch: `INTEGRITY_FAILURE`;
- inability to establish authoritative state: `UNAVAILABLE`;
- dispatch may have begun but result cannot be proven: `UNKNOWN_OUTCOME`.

`UNAVAILABLE`, `INTEGRITY_FAILURE` and `UNKNOWN_OUTCOME` must never be converted into empty success, a new action, or permission to dispatch.

## 7. Interface contracts (declarations only)

The implementation should define narrow interfaces with Go `context.Context`:
- `ActionRepository`: create-or-resolve by complete idempotency scope and digest; load action; append one event using expected aggregate version; load ordered events; return projection-integrity status.
- `AttemptCoordinator`: reserve a unique attempt and return a monotonically increasing fencing generation; validate the current generation immediately before the guarded boundary. It must not invoke an adapter.
- `DecisionVerifier`: verify that a decision reference is authentic, current, and bound to actor, tenant, principal, action and exact intent digest/version.
- `EvidenceVerifier`: verify evidence authenticity, freshness, source, attempt/action/tenant/principal/intent binding and adapter-contract version.
- `ReconciliationRepository`: record immutable observations, validated evidence references and one accepted resolution under expected version/fence.

The interfaces must document atomicity and single-winner requirements as postconditions. Do not add a default in-memory implementation that could be mistaken for durable or distributed correctness. Test fakes must be named and documented as test-only.

No interface may accept a caller-asserted actor as sufficient proof of authority. No repository method may expose event update/delete operations.

## 8. Command validation

Pure validators should reject:
- empty IDs, tenant, issuer, subject, idempotency key, digest or unsupported versions;
- missing attempt/reconciliation IDs on event types that require them;
- mismatched action/tenant/principal/intent references;
- invalid event ordering or state transitions;
- attempt outcome duplication;
- retry command without authoritative non-execution evidence, fresh decision reference and new attempt ID;
- operator resolution without explicit authority-decision reference and rationale;
- unsupported event/schema versions.

Validation must not call external systems. A valid command is only structurally valid; it is not thereby authorized.

## 9. Required unit and fuzz tests

| Test | Required assertion |
|---|---|
| Identity scope | issuer+subject pair is treated as canonical identity; missing component rejected |
| Idempotency | same scope/key/digest resolves same action; changed digest conflicts |
| Schema compatibility | v1 fixtures remain stable; v2 rejects unsupported/unknown security event types |
| Event ordering | sequence controls replay regardless of timestamps |
| Action/attempt separation | attempt outcome cannot independently change action state or authorize retry |
| Dispatch boundary | boundary requires reservation and final revalidation in correct order |
| UNKNOWN | no ordinary command transitions UNKNOWN to dispatch |
| Retry validation | requires prior authoritative non-execution, distinct policy decision and new attempt ID |
| Reconciliation | raw observation cannot resolve action; only validated evidence can be accepted |
| Operator resolution | cannot be represented as provider evidence |
| Fencing | stale generation rejected by pure command validator/model; distributed enforcement remains unproven |
| Projection | replay from genesis is deterministic; gaps, duplicate IDs, bad bindings and unsupported versions fail closed |
| Errors | typed codes are stable and wrapping preserves classification |
| Mutation | reducer does not mutate caller-owned event slices/maps |

Fuzz tests should target malformed event envelopes, unsupported versions, duplicate IDs, sequence gaps and illegal event ordering. Fuzzing does not replace persistence/concurrency tests.

## 10. Implementation sequence and gates

1. Add contract package types, error codes and validators only.
2. Add table-driven unit tests and fuzz targets.
3. Add the v2 event/reducer mapping without changing v1 behavior.
4. Add interface declarations and contract comments; no production implementation.
5. Run `gofmt`, targeted `go test ./internal/actionledger/...`, full `go test ./...` where repository CI permits, and static/security checks.
6. Review diff for accidental database/runtime/provider imports and forbidden side effects.
7. Record exact commit, toolchain, command and CI run evidence.

Acceptance for WP1-C requires reproducible passing pure-model/unit tests and code review. It does not close F-02 and does not authorize WP2.

## 11. Explicit deferred gates

The following remain outside this plan:
- PostgreSQL schema, migrations, DB roles, append/projection transactions and durable idempotency;
- independent-process concurrency, transaction atomicity and crash-injection against ephemeral PostgreSQL;
- production-grade fencing at the final adapter boundary;
- cryptographic event integrity and key custody;
- provider-specific evidence semantics;
- staging, production, endpoint activation and external dispatch.

Each requires a separate proposal, security review, test plan and explicit project-owner approval.


## 12. Independent review remediation — AL-001 through AL-004

The independent review identified four lifecycle-validator gaps. The remediation
in the current PR branch adds:

- reconciliation-level immutable binding to attempt, provider, adapter contract
  version, and fencing generation;
- exact equality between the evidence reference validated by the lifecycle and
  the evidence reference consumed by evidence-based resolution;
- attempt-level terminal resolution state, preventing another reconciliation
  from resolving the same attempt after a terminal decision;
- expected aggregate version checks against the contiguous lifecycle sequence
  for dispatch and reconciliation events that require this field.

Regression tests cover reconciliation scope drift, mismatched validated evidence,
post-terminal reconciliation, and aggregate-version mismatch. These changes
remain pure Go contract/test/documentation work. They do not authenticate
evidence, enforce distributed fencing, add persistence, or authorize WP2.
CI and independent review of the remediation commit remain pending.
