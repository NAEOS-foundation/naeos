# NAEOS Phase 3 WP1 — Required Contract Amendments v0.1

**Status:** RATIFIED — WP1 contract amendments v0.1 (project-owner ratification recorded 2026-12-20)  
**Related:** WP0 architecture baseline (ratified 2026-11-30); WP1 event contract proposal; WP1 event-contract review findings; NAEOS-CBA-INVOCATION-001  
**Scope:** Resolve blocking semantics before any WP2 persistence implementation.

## 1. Decision boundary

WP0 is recorded as ratified for the architecture baseline. This does not authorize schema/role changes, database provisioning or access, staging deployment, endpoint activation, or external dispatch.

The original WP1 event-contract proposal and review memo remain historical design inputs. This amendment document is the ratified normative WP1 contract baseline. Ratification approves this contract for WP1-C implementation planning; it does not prove implementation or authorize WP2.

## 2. Amendment decisions

| Review finding | Required amendment | Proposed resolution | Required evidence |
|---|---|---|---|
| WP1-F01 Action vs attempt outcome | Separate action lifecycle from per-attempt outcome and retry eligibility | Action terminal state remains immutable. Attempt outcome is a separate fact. A new attempt requires a distinct CreateRetryAttempt command, explicit policy decision, unique attempt ID, and authoritative proof that prior attempt did not execute. UNKNOWN never makes an action retry-eligible. | Model transition tests for definite non-execution, definite failure, success, and ambiguity |
| WP1-F02 Uncertainty boundary | Record exact ordered facts and crash recovery | Persist ATTEMPT_RESERVED, then final revalidation reference, then DISPATCH_BOUNDARY_COMMITTED immediately before adapter invocation. If recovery cannot prove invocation did not begin after the boundary, mark/retain UNKNOWN. | Crash injection at each boundary and stale-worker tests |
| WP1-F03 Reconciliation concurrency | Give reconciliation its own identity and fencing | Every reconciliation command has reconciliation_id, actor, action ID, attempt ID, expected aggregate version and fencing generation. Raw observations are immutable evidence candidates; only validated evidence may resolve the aggregate. Conflicting observations remain unresolved and require explicit adjudication. | Concurrent reconciliation, stale fence, duplicate evidence and conflicting evidence tests |
| WP1-F04 Projection rebuild | Define authoritative event stream and projection validation | Event stream is authoritative. Projection stores last sequence and digest/version. Rebuild deterministically from genesis. Compare stored projection against rebuilt projection at defined verification points. Any mismatch, gap or unknown required event fails closed and quarantines the aggregate; never discard events to self-heal. | Replay-from-genesis and corruption tests |
| WP1-F05 Ambiguous acknowledgement | Define exact idempotent lookup/retry | Lookup scope is tenant + canonical principal issuer + subject + idempotency key. Same digest returns the same action and state. Different digest conflicts. If action/event/projection is missing or inconsistent, return integrity/unavailable error; never create a replacement. | Independent-connection race tests and commit-acknowledgement fault injection |

## 3. Proposed event vocabulary

The following is a logical vocabulary, not a SQL schema. Event payloads must be versioned and validated against aggregate state.

### Action and authorization
- ACTION_PROPOSED
- ACTION_AUTHORIZED
- ACTION_DENIED

### Dispatch attempt
- ATTEMPT_RESERVED
- FINAL_AUTHORIZATION_REVALIDATED
- DISPATCH_BOUNDARY_COMMITTED
- ATTEMPT_OUTCOME_OBSERVED
- ATTEMPT_OUTCOME_ACCEPTED

### Reconciliation
- RECONCILIATION_STARTED
- RECONCILIATION_OBSERVATION_RECORDED
- RECONCILIATION_EVIDENCE_VALIDATED
- RECONCILIATION_INCONCLUSIVE
- RECONCILIATION_RESOLVED
- OPERATOR_RESOLUTION_RECORDED

An event name is not authority. Every append must validate actor, scope, expected version, transition, references, and command-specific preconditions. Raw observations must not directly mutate the action projection.

## 4. Attempt and retry semantics

Action state and attempt outcome are different dimensions:

| Action state | Attempt outcome | Meaning |
|---|---|---|
| DISPATCHING | none yet | Durable attempt boundary has been recorded; adapter may be invoked |
| UNKNOWN | UNKNOWN | External result cannot safely be determined |
| RECONCILING | UNKNOWN | Authorized reconciliation is active; no dispatch is allowed |
| FAILED | DEFINITE_FAILURE | Action has a terminal failure under the reviewed contract |
| FAILED | DEFINITE_NOT_EXECUTED | Action is terminal only if policy decides no retry; this must not be silently interpreted as retry eligibility |
| SUCCEEDED | SUCCEEDED | Authoritative success established |

If retry is supported, it must not be an automatic transition from FAILED or UNKNOWN. The retry command must:
1. verify authoritative non-execution for the prior attempt;
2. check that the action is not already successful or otherwise terminal;
3. evaluate current policy and approval at the final boundary;
4. create a new unique attempt ID and append a retry authorization event;
5. preserve all prior attempt history;
6. remain subject to the same idempotency action identity.

The initial synthetic integration milestone should not implement provider retry or real external dispatch.

## 5. Fencing and dispatch protocol

A lease is a coordination hint, not proof that the old worker stopped. A fencing generation must be monotonic and checked at the final controllable adapter boundary.

Required ordering:
1. claim action aggregate with expected version and fencing generation;
2. validate current canonical principal, tenant membership and policy decision;
3. append durable attempt reservation;
4. append final authorization revalidation reference;
5. append durable dispatch-boundary marker;
6. check current fencing generation at the guarded gateway/adapter boundary;
7. invoke only through the existing guarded runtime gateway;
8. append observed outcome, or leave UNKNOWN if outcome cannot be established.

No database transaction should be held open across an arbitrary external side effect. If a stale worker can still invoke after losing its fence, the adapter integration is not safe to activate.

## 6. Reconciliation contract

A reconciliation operation is a separate authorized command, not a retry.

Each operation must bind reconciliation_id, action ID and attempt ID, tenant and canonical principal, immutable intent digest/version, adapter/provider identity, expected aggregate version and fencing generation, and actor authority decision/approval reference when required.

Separate three concepts:
- **Observation:** raw provider/local information, immutable and not authoritative by itself.
- **Validated evidence:** evidence whose authenticity, freshness, scope and attempt binding have been verified under adapter-specific rules.
- **Accepted resolution:** a durable lifecycle decision made only from validated evidence or a separately authorized operator-resolution path.

Operator resolution must not be represented as provider evidence and must not rewrite earlier UNKNOWN events.

## 7. Event stream and projection integrity

The event stream is the authoritative history. The projection is a derived read model.

Every accepted append must atomically compare expected aggregate sequence/state; validate tenant/action/principal and intent binding; validate event schema/type and transition; append one immutable event; advance projection and last sequence; and commit all changes together.

Projection verification must compare at least action ID, state, last sequence and digest/version against deterministic replay. Unknown security-relevant events, unsupported versions, sequence gaps, duplicate IDs, invalid transitions and projection mismatch must fail closed.

The cryptographic integrity mechanism remains a separate threat-model decision. Do not claim tamper evidence solely because the event stream is append-only at the application layer.

## 8. Error taxonomy

Repository and coordinator errors must distinguish:
- NOT_FOUND: authoritative lookup completed; record does not exist;
- CONFLICT: expected version/state or uniqueness constraint lost;
- IDEMPOTENCY_CONFLICT: same idempotency scope/key but different digest;
- UNAVAILABLE: database/dependency cannot establish authoritative state;
- INTEGRITY_FAILURE: event stream/projection/schema/reference mismatch;
- UNAUTHORIZED: actor lacks current authority;
- STALE_DECISION: policy/approval/identity binding expired or revoked;
- UNKNOWN_OUTCOME: dispatch may have occurred but authoritative result is unavailable.

UNAVAILABLE, INTEGRITY_FAILURE, and UNKNOWN_OUTCOME must never be converted to an empty result, a fresh action, or permission to redispatch.

## 9. Minimum WP1 acceptance matrix

| Test family | Required assertion |
|---|---|
| Idempotency | Same scope/key/digest returns one action; different digest conflicts |
| Ambiguous acknowledgement | Retry lookup resolves existing action or explicit integrity/unavailable error |
| Aggregate concurrency | Independent processes/connections cannot append the same sequence |
| Atomicity | Event and projection commit together or neither is visible |
| Projection | Replay from genesis equals stored projection |
| Attempt identity | Duplicate attempt reservation rejected |
| Fencing | Stale worker cannot append or invoke at final boundary |
| Crash recovery | Every crash point maps to pre-dispatch, definite outcome, or UNKNOWN; no blind retry |
| Reconciliation | One accepted resolution; duplicate/conflicting/stale evidence rejected |
| Tenant isolation | Cross-tenant reads, claims, append and evidence association denied |
| Authority | Scope-only or caller-asserted actor cannot authorize operator resolution |
| DB privilege | Runtime role cannot perform DDL or rewrite/delete historical events |

All concurrency and persistence tests must use ephemeral PostgreSQL with independent connections/processes. In-memory model tests are necessary but insufficient.

## 10. Ratification checklist

Before WP2 persistence begins, the project owner and designated reviewers must explicitly record:
- [x] WP1-F01 through WP1-F05 amendments accepted as written.
- [x] Event vocabulary accepted; schema-version compatibility must preserve v1 semantics and introduce explicit versioning for expanded events.
- [x] Retry semantics accepted; retries remain excluded from the first synthetic-only integration milestone.
- [x] Fencing and final adapter-boundary enforcement accepted as mandatory contract requirements.
- [x] Reconciliation operation identity/concurrency/authority accepted.
- [x] Projection integrity and fail-closed quarantine behavior accepted.
- [x] Error taxonomy and ambiguous acknowledgement semantics accepted.
- [x] Test matrix and synthetic-only initial integration scope accepted.
- [x] This amendment is the dated project-owner decision record; the original proposal remains historical and is superseded where inconsistent.

**This checklist is ratified as recorded in Section 11. WP1-C pure-model/interface work may proceed within the limits above. WP2 persistence, database changes, staging access and external dispatch remain separately gated.**


## 11. Project-owner ratification record

**Decision:** RATIFIED  
**Date:** 2026-12-20  
**Authority:** Project owner instruction in the project conversation: “Ratifikasi dulu wp1.”  
**Ratified artifact:** This WP1 contract amendment document, version v0.1.

The project owner ratifies the five required amendments WP1-F01 through WP1-F05, the event vocabulary, action/attempt separation, conservative retry semantics, dispatch-boundary and fencing requirements, reconciliation contract, authoritative event-stream/projection rules, error taxonomy, and minimum acceptance matrix as the governing WP1 contract baseline.

### Scope and conditions

1. Ratification establishes the contract baseline for WP1 design and implementation planning; it is not evidence that implementation or tests are complete.
2. Retry remains prohibited unless authoritative non-execution is established and a distinct retry authorization is recorded. UNKNOWN is never retry permission.
3. The first integration milestone remains synthetic-only. No real provider dispatch is authorized by this ratification.
4. No database schema/role changes, database provisioning/access, staging deployment, production deployment, endpoint activation, or external side effects are authorized.
5. WP2 persistence requires a separate design proposal, security review, test plan, and explicit project-owner approval.
6. Cryptographic event-integrity mechanism and threat model remain a separately documented design decision before any production-grade tamper-evidence claim.
7. Any change to these ratified semantics requires a versioned amendment and explicit approval; implementation must fail closed on unsupported versions or unresolved ambiguity.

**Ratification meaning:** accepted as the normative WP1 contract baseline, subject to the explicit scope limits above. Implementation status, CI status, and operational readiness must be reported independently.
