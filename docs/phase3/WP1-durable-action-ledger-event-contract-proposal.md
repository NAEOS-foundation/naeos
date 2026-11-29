<!-- Copyright 2026 NAEOS contributors -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Phase 3 WP1 — Durable Action Ledger Event Contract (Proposal)

**Status: DRAFT — NOT RATIFIED.** This document defines a reviewable contract proposal only. It does not authorize persistence, schema creation, database access, credentials, provisioning, deployment, endpoint activation, provider/tool dispatch, or production activity.

**Depends on:** Phase 3 implementation plan (PR #903), WP0 architecture ratification proposal, and the side-effect-free lifecycle prototype merged in PR #905.

## 1. Purpose and non-goals

WP1 specifies the logical contract that a future durable action ledger would have to satisfy. It is intended to make event semantics and failure behavior testable before any persistence implementation is authorized.

In scope:

- immutable action identity and event identity;
- append-only event semantics and aggregate ordering;
- lifecycle transition preconditions;
- idempotency and conflict behavior;
- concurrency and claim/fencing requirements;
- crash boundaries and UNKNOWN handling;
- reconciliation evidence references;
- logical atomicity and invariants;
- testable acceptance criteria.

Out of scope:

- selecting or provisioning a database;
- SQL migrations, tables, indexes, triggers, roles, or grants;
- connecting to Supabase or any staging/production database;
- implementing a repository, dispatcher, adapter, or provider integration;
- authorizing or executing real actions;
- deciding unresolved WP0 architecture items by implication.

## 2. Terminology

| Term | Meaning |
|---|---|
| Action | One immutable requested unit of work, identified by action_id |
| Intent | The immutable, typed request content to which identity, tenant, and policy decision are bound |
| Event | An immutable fact recording a lifecycle or audit occurrence |
| Aggregate | The action and its ordered event stream |
| Attempt | One uniquely identified possible external dispatch attempt |
| Claim | A temporary coordination right to perform a specific ledger operation |
| Fence | A monotonically increasing generation/token that makes stale claim holders unable to commit |
| Observation | Information obtained during reconciliation; not itself proof of authoritative outcome |
| UNKNOWN | Outcome cannot safely be determined; automatic redispatch is prohibited |

## 3. Proposed logical records

The following are logical records, not proposed SQL definitions. Field types and storage representation remain subject to WP0 ratification.

### 3.1 Action identity

An action record should reference:

- action_id: globally unique opaque identifier;
- tenant_id: trusted server-resolved tenant scope;
- principal_issuer and principal_subject: canonical authenticated identity;
- idempotency_key: caller-provided high-entropy key, scoped as ratified in WP0;
- intent_digest and intent_digest_version;
- created_at;
- current_state: a projection derived from the accepted event stream, never an independently authoritative mutable truth;
- aggregate_version: last accepted event sequence/version.

Do not store credentials, bearer tokens, raw secrets, or unnecessary raw argument payloads in the event envelope. Whether the complete normalized intent is retained requires a separate data-classification and retention decision.

### 3.2 Event envelope

A candidate event envelope contains:

| Field | Required | Semantics |
|---|---:|---|
| event_id | Yes | Unique immutable event identifier |
| action_id | Yes | Aggregate identifier |
| tenant_id | Yes | Trusted tenant scope; checked against action |
| sequence | Yes | Strictly increasing per action, starting at 1 |
| event_type | Yes | Versioned event kind |
| from_state | Conditional | Expected prior state; absent only for creation |
| to_state | Conditional | Resulting state where the event changes lifecycle |
| actor_type / actor_id | Yes | Authenticated human or service actor |
| occurred_at | Yes | Event occurrence time |
| recorded_at | Yes | Ledger acceptance time |
| schema_version | Yes | Envelope schema version |
| intent_digest / version | Conditional | Required where event relies on intent binding |
| decision_ref | Conditional | Reference to independently verifiable policy decision |
| attempt_id | Conditional | Required for dispatch-attempt lifecycle facts |
| evidence_ref / digest | Conditional | Reference and digest; never assume digest alone proves authority |
| correlation_id | Recommended | Cross-component trace correlation |
| causation_id | Recommended | Event or command that caused this event |
| metadata | Restricted | Allowlisted non-secret metadata only |
| integrity_metadata | Pending | Format and threat model not yet ratified |

Event types should be explicit and versioned, for example: ACTION_PROPOSED, ACTION_AUTHORIZED, ACTION_DENIED, DISPATCH_ATTEMPT_RECORDED, DISPATCH_OUTCOME_UNKNOWN, DISPATCH_SUCCEEDED, DISPATCH_FAILED, RECONCILIATION_STARTED, RECONCILIATION_INCONCLUSIVE, RECONCILIATION_RESOLVED, and OPERATOR_RESOLUTION_RECORDED.

The event type is not a substitute for validation. A writer must validate actor authority, aggregate scope, sequence, expected state, required references, and event-specific invariants.

## 4. Append and projection invariants

A future implementation must demonstrate all of the following:

1. **Append-only history:** accepted events are never updated or deleted by normal runtime, reconciliation, or operator paths.
2. **Single aggregate order:** one action has one unambiguous contiguous event sequence. Concurrent writers cannot both commit the same next sequence.
3. **Atomic append and projection:** acceptance of an event and advancement of its current-state projection/aggregate version are one logical atomic operation. A partial commit is not observable as success.
4. **Compare-and-append:** each command states the expected aggregate version and expected prior state. A stale command conflicts; it must reload and re-evaluate rather than overwrite.
5. **Tenant binding:** every read, append, idempotency lookup, claim, and evidence association is scoped to trusted tenant context. Caller-supplied tenant values are not authority.
6. **Intent binding:** events that authorize or attempt dispatch reference the exact immutable intent digest and version.
7. **Terminal immutability:** SUCCEEDED, FAILED, and DENIED cannot transition to another lifecycle state. Any later administrative correction is a separate audited record and cannot rewrite history.
8. **No implicit retry:** UNKNOWN cannot be transitioned directly to DISPATCHING. A reconciliation process must establish whether another attempt is safe under an explicitly reviewed adapter contract.
9. **No fabricated certainty:** absence of an error response is not success; a timeout or process crash after the uncertainty boundary is UNKNOWN unless authoritative evidence proves otherwise.
10. **No secret-bearing events:** event payloads and logs use allowlisted metadata and references, not credentials or unredacted sensitive arguments.

A hash chain, signed event, external anchor, or database-enforced append-only mechanism is not selected by this proposal. The threat model must state whether the system protects against compromised runtime credentials, database owners/superusers, backup operators, or only ordinary application writers before an integrity mechanism is chosen.

## 5. Lifecycle command contract

The current pure prototype defines the candidate states and transition graph. This table adds command preconditions but does not ratify them.

| Command | Expected prior state | Required checks | Candidate result |
|---|---|---|---|
| CreateAction | None | Trusted identity/tenant, validated immutable intent, idempotency resolution | PROPOSED |
| RecordAuthorization | PROPOSED | Decision verifiable and bound to exact action/intent/scope; decision fresh | AUTHORIZED |
| RecordDenial | PROPOSED or pre-dispatch AUTHORIZED | Explicit denial or failed final revalidation; no dispatch attempt exists | DENIED |
| BeginDispatch | AUTHORIZED | Last-boundary policy revalidation; durable attempt identity/marker; single-winner claim | DISPATCHING |
| RecordDefiniteSuccess | DISPATCHING | Adapter contract proves success for exact attempt and binding | SUCCEEDED |
| RecordDefiniteFailure | DISPATCHING | Adapter contract proves failure and proves external action did not succeed | FAILED |
| RecordUncertainOutcome | DISPATCHING | Timeout, crash, response loss, or otherwise ambiguous outcome | UNKNOWN |
| BeginReconciliation | UNKNOWN | Authorized reconciliation actor; action/attempt scope validated | RECONCILING |
| RecordInconclusive | RECONCILING | Evidence missing, stale, invalid, conflicting, or non-authoritative | UNKNOWN |
| RecordAuthoritativeOutcome | RECONCILING | Adapter-specific authoritative evidence bound to action, attempt, tenant, principal, intent digest, and provider | SUCCEEDED or FAILED |

A transition from AUTHORIZED to DENIED is valid only before a dispatch attempt may have occurred. After the uncertainty boundary, use UNKNOWN rather than retroactively denying the action.

The definition of the uncertainty boundary must be explicit per adapter. Conservatively, once the durable attempt marker is committed and control is about to cross into adapter code, a crash or lost response must be treated as potentially dispatched unless the implementation can prove the call did not begin.

## 6. Idempotency contract proposal

For a given ratified idempotency scope and key:

- First accepted request creates one action identity and immutable intent digest.
- A repeated request with the same canonical digest returns the existing action identity and its current state; it does not create a second action or dispatch attempt.
- A repeated request with a different digest returns a typed conflict; it must not overwrite the original intent.
- A concurrent first-writer race has exactly one winner. Losers reload the winner and apply the same-digest/same-key or different-digest conflict rule.
- An UNKNOWN action remains UNKNOWN on replay. Replay must not trigger dispatch or claim a new attempt.
- Retention of idempotency keys/tombstones is unresolved until WP0-10 is ratified; do not add a default retention window here.

Canonicalization details, digest version migration, key entropy requirements, and behavior across tenant membership changes remain WP0 decisions.

## 7. Concurrency, claims, and fencing

An in-process mutex is not sufficient evidence for multi-process correctness.

A future implementation must prove, using independent processes and independent database connections, that:

- only one writer can append a given aggregate version;
- only one dispatch attempt can be committed for a given authorized action under the applicable policy;
- stale claim holders cannot commit after a newer claim generation has been issued;
- claim expiry does not itself prove that an external dispatch did not occur;
- recovery after worker termination never automatically re-dispatches an ambiguous attempt;
- idempotency uniqueness conflicts are handled by reloading authoritative persisted state, not by blind retry.

Lease duration, claim storage, fencing-token generation, and database isolation level are unresolved implementation choices. A lease alone is insufficient if an expired worker can still perform an external side effect; the adapter boundary must enforce the fencing/ownership contract or remain unavailable.

## 8. Crash-point matrix

| Crash point | Required safe interpretation | Forbidden behavior |
|---|---|---|
| Before action is durably accepted | No action accepted; caller may retry same idempotency key | Claim that an action exists |
| After action acceptance, before authorization event | PROPOSED | Dispatch |
| After authorization, before attempt marker | AUTHORIZED; revalidate before any later dispatch | Assume prior authorization remains fresh indefinitely |
| After attempt marker, before adapter call | Conservative UNKNOWN on recovery unless implementation proves adapter call did not begin | Automatically create a new attempt |
| During adapter call | UNKNOWN unless authoritative result is available | Treat timeout as definite failure |
| Adapter succeeded, response lost | UNKNOWN until authoritative reconciliation | Redispatch because no receipt was persisted |
| Adapter returned definite failure, before ledger outcome append | Recover using adapter-specific reconciliation; otherwise UNKNOWN | Assume FAILED from process-local memory |
| During reconciliation before evidence append | Remain UNKNOWN/RECONCILING according to durable event history | Discard prior UNKNOWN or fabricate resolution |
| Evidence accepted but projection update fails | Atomicity must ensure either both accepted or neither | Expose a resolved state without its event |

This matrix intentionally favors safety over availability. The adapter-specific contract must identify which observations are authoritative and which are merely suggestive.

## 9. Reconciliation contract

Reconciliation is not a retry mechanism. It is a separate, authorized operation that gathers and validates evidence for an existing attempt.

Evidence validation must bind at minimum to:

- action_id and attempt_id;
- tenant_id and canonical principal scope;
- immutable intent digest and digest version;
- adapter/provider identity;
- observed outcome and provider-side reference where available;
- evidence freshness and replay protection;
- authority class and validation result.

A receipt, webhook, provider query, or status response is authoritative only if an adapter-specific review establishes its authenticity, freshness, scope binding, and semantics. A local timeout, missing record, generic HTTP response, or operator assertion is not automatically authoritative.

Operator resolution must be a separate explicitly authorized and audited event. It must preserve the original UNKNOWN history and identify the operator, rationale, evidence reviewed, and resolution authority. It must not be mislabeled as provider evidence.

## 10. Error taxonomy

A future API should distinguish at least:

- INVALID_INPUT: request fails structural validation;
- UNAUTHENTICATED: caller identity cannot be verified;
- UNAUTHORIZED: caller lacks permission for the requested ledger operation;
- TENANT_SCOPE_MISMATCH: trusted scope does not match action;
- IDEMPOTENCY_CONFLICT: same scope/key used with a different intent digest;
- VERSION_CONFLICT: aggregate version or expected state is stale;
- CLAIM_CONFLICT: another valid owner holds the operation;
- INVALID_TRANSITION: lifecycle precondition is not satisfied;
- DECISION_STALE_OR_INVALID: decision cannot be revalidated;
- EVIDENCE_INVALID_OR_NONAUTHORITATIVE: reconciliation evidence fails validation;
- OUTCOME_UNKNOWN: outcome cannot safely be established;
- STORAGE_UNAVAILABLE: durable acceptance cannot be confirmed.

An infrastructure timeout after a write request must not be reported as a definite write failure unless the caller can determine whether the commit occurred. Return a retry-safe ambiguity response and require lookup by the same idempotency key.

## 11. Acceptance test plan (no database required at this proposal stage)

The contract should be considered testable only when a later implementation can provide evidence for:

- exhaustive state-transition table tests, including all illegal state pairs;
- same-key/same-digest replay returns one action identity and no new attempt;
- same-key/different-digest returns conflict and preserves original intent;
- concurrent first-writer race yields one accepted action;
- concurrent aggregate append yields one winner per expected version;
- terminal state cannot be rewritten;
- UNKNOWN replay cannot dispatch;
- claim expiry and stale fencing token cannot authorize a second dispatch;
- crash injection at every row in the crash-point matrix;
- reconciliation rejects wrong action, attempt, tenant, principal, digest, provider, stale evidence, and replayed evidence;
- operator resolution is distinguishable from provider-authoritative evidence;
- tenant isolation tests cover lookup, replay, append, claim, and reconciliation;
- database privilege tests prove runtime cannot perform DDL or rewrite/delete event history (only after DB-role decisions and explicit staging authorization);
- multi-process tests use independent processes and connections, not a shared in-process mutex;
- all test evidence records exact commit, test command, environment, and outcome.

No acceptance criterion may be marked PASS without reproducible evidence. Missing infrastructure or untestable paths are BLOCKED, not PASS.

## 12. Decisions still open

This proposal intentionally does not settle:

1. WP0 canonicalization algorithm, typed intent fields, and digest migration.
2. Idempotency key entropy, exact scope, and tombstone retention.
3. Verified identity and tenant-membership freshness/revocation semantics.
4. Policy decision reference format, maximum age, and final revalidation protocol.
5. Whether lifecycle event types need additional pre-dispatch rejection or cancellation states.
6. Database technology, transaction isolation, schema layout, and atomic projection strategy.
7. Claim/lease/fencing implementation and adapter enforcement.
8. Event integrity mechanism and database superuser threat model.
9. Reconciliation authority per adapter and operator-resolution governance.
10. Retention, archive, erasure, and backup policies.
11. Runtime, migration, and reconciliation database privilege matrix.
12. Staging topology, outbound network controls, and separate staging approval.

## 13. Scope guard and next gate

Until WP0 is explicitly ratified, this document and the existing pure lifecycle model are review artifacts only. No persistence implementation or integration work is authorized.

After WP0 ratification, a separate WP1 implementation plan should identify a pure repository interface and test doubles first. Persistent storage, PostgreSQL integration, roles, and staging tests remain separately gated by the relevant WP2 acceptance and explicit staging authorization.

**Merge of this proposal, review approval, CI success, or silence does not constitute WP0 ratification.**
