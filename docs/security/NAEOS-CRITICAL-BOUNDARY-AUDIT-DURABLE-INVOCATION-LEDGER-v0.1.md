# NAEOS Critical Boundary Audit — Durable Action Invocation Ledger v0.1

**Audit ID:** NAEOS-CBA-INVOCATION-001  
**Status:** Static source/design audit; no persistence or runtime changes  
**Date:** 2026-12-20  
**Repository:** NAEOS-foundation/naeos  
**Baseline:** main at inspection time

## 1. Executive result

**F-02 is confirmed, with an important qualification: NAEOS already has durable replay-claim primitives and a side-effect-free action lifecycle/reducer prototype. It does not yet have an integrated durable action invocation ledger.**

Three separate capabilities were found:

1. `internal/actionledger/model` validates lifecycle transitions and deterministically reduces caller-supplied events. Its README explicitly states that it has no persistence, authorization, identity resolution, policy evaluation, dispatch, provider reconciliation, concurrency, fencing or cryptographic integrity.
2. `internal/runtime/gateway/replay_store.go` provides an atomic `InvocationStore.Claim(invocationID)` abstraction, an in-memory implementation and a database-backed implementation. The durable implementation stores only invocation ID and consumed timestamp in a unique-key table.
3. The Control Plane has its own durable event ledger for control-plane decisions and execution reconciliation, but that is not the action lifecycle aggregate with intent, attempts, fencing, and end-to-end recovery.

These pieces must not be described as equivalent or conflated.

## 2. Evidence inspected

| Artifact | Evidence |
|---|---|
| `internal/actionledger/model/lifecycle.go` | Defines eight lifecycle states and validates a conservative transition graph. UNKNOWN can only enter RECONCILING; no direct retry/dispatch transition. |
| `internal/actionledger/model/reducer.go` | Defines version-1 events, action-state and attempt-outcome event types, and deterministic sequence-based reducer. Rejects duplicate event IDs, aggregate mismatch, sequence gaps, unknown schema/event types, invalid transitions and duplicate attempt outcomes. |
| `internal/actionledger/model/README.md` | Explicitly labels the package WP1-A pure-model implementation, not production/runtime integration. Lists missing persistence, atomic append/projection, concurrency, fencing, event authenticity, authorization and provider semantics. |
| `internal/runtime/gateway/replay_store.go` | Defines atomic claim interface; in-memory store is process-local. Database store persists only invocation_id and consumed_at, using unique key/insert-if-absent semantics. |
| `internal/runtime/gateway/replay_store_durable_test.go` | Test source covers store restart, concurrent shared claims, gateway instances sharing the store, and UNKNOWN after an ambiguous execution preventing replay after restart. These tests were not executed in this audit. |
| `docs/phase3/WP0-architecture-ratification-proposal.md` | Contains a project-owner ratification record dated 2026-11-30 for WP0-01 through WP0-12. It ratifies the architecture baseline, not schema changes, staging connectivity, provisioning, deployment or external dispatch. |
| `docs/phase3/WP1-durable-action-ledger-event-contract-proposal.md` | Defines proposed action/event records, append/projection invariants, idempotency, claims/fencing, crash matrix and reconciliation. The document remains DRAFT / NOT RATIFIED. |
| `docs/phase3/WP1-event-contract-review-findings.md` | Identifies unresolved semantics for action vs attempt outcomes, uncertainty boundary, reconciliation concurrency, projection rebuild, ambiguous write acknowledgement, event integrity/versioning and operator resolution. Recommends amendment before ratification. |
| `docs/architecture/CONTROL-PLANE-PERSISTENCE-CONTRACTS.md` | Requires durable execution intent/idempotency and PostgreSQL concurrency/recovery tests in its proposed persistence contract. It is not evidence that the action invocation ledger has been implemented. |

## 3. Current capability boundary

### 3.1 What the replay store guarantees

The database replay store:
- rejects an empty invocation ID;
- attempts an insert protected by a primary-key uniqueness constraint;
- reports whether this caller inserted the key;
- fails closed on database errors and unsupported Supabase REST mode;
- retains consumed IDs until explicitly purged.

This is useful for duplicate suppression. It does not record:
- tenant + issuer + subject + idempotency key scope;
- canonical intent digest and digest version;
- action aggregate identity or lifecycle state;
- authorization decision/policy/grant/approval references;
- dispatch attempt ID, attempt ownership or fencing generation;
- observed external result or reconciliation evidence;
- event sequence, projection version or append-only lifecycle history.

The current database table is created by the runtime store's initialization path. This audit does not recommend using that runtime DDL path as the future action ledger migration model.

### 3.2 What the pure model guarantees

The reducer provides a deterministic projection from an ordered in-memory event slice. It validates aggregate identity, sequence continuity, schema version, supported event type, legal state transition, and one outcome fact per attempt ID.

Its event envelope is intentionally much smaller than the WP1 proposal: it does not itself bind tenant, principal, intent digest, decision, actor, timestamps, evidence, correlation, or integrity metadata. It cannot authenticate event provenance or prove the event stream was durably and atomically appended.

### 3.3 Why the combination is not yet an invocation ledger

The replay store and reducer do not share one durable aggregate or transaction:
- a replay claim may be consumed without a corresponding action lifecycle event;
- a lifecycle event slice can be reduced without any persisted source of truth;
- no atomic append-and-projection repository is shown for action lifecycle;
- no transaction binds idempotency scope/digest, action creation, event sequence and projection;
- no durable dispatch-attempt claim/fencing protocol binds the final guarded gateway invocation;
- no durable recovery worker or reconciliation workflow joins an UNKNOWN attempt to authoritative evidence.

Consequently, NAEOS has durable replay protection as a separate primitive, but not an end-to-end durable action invocation ledger.

## 4. Existing design governance

The WP0 proposal contains a project-owner ratification record dated 2026-11-30. The approved baseline includes:
- canonical versioned intent digest;
- tenant + verified issuer + subject + idempotency key scope;
- server-derived identity and tenant membership;
- durable policy-decision binding and final-boundary revalidation;
- append-only lifecycle with UNKNOWN/reconciliation semantics;
- dispatch only through the guarded runtime gateway;
- durable attempt marker before adapter invocation;
- separate operator-authorized reconciliation;
- least-privilege migration/runtime/reconciliation DB roles;
- isolated staging and ephemeral PostgreSQL CI.

This ratification is architecture-only. It does not authorize WP2 persistence, database migrations/roles, staging access, provisioning, deployment or external dispatch.

WP1 remains draft/not ratified and has blocking review findings. Therefore implementation of persistence is still gated on an amended WP1 contract and its explicit ratification.

## 5. Critical design gaps to resolve before persistence

### F02-A — Atomic idempotent action creation

Implement the ratified scope as a single authoritative operation:
- derive tenant and canonical principal from trusted server context;
- accept a high-entropy idempotency key;
- compute versioned canonical intent digest on the server;
- same scope/key + same digest returns existing action and authoritative state;
- same scope/key + different digest returns typed conflict;
- ambiguous write acknowledgement resolves by looking up the same scope/key, never by creating a second action.

### F02-B — Atomic event append and projection

The repository must compare expected aggregate version/state, append exactly one event, and advance projection/version in one database transaction. Readers must detect projection/event-stream divergence. Unknown schema/event versions and sequence gaps fail closed.

### F02-C — Attempt identity and uncertainty boundary

A durable dispatch attempt needs a unique attempt ID and ordered durable facts. At minimum distinguish:
1. attempt reservation/claim;
2. final authorization revalidation;
3. durable call-boundary marker;
4. adapter invocation;
5. adapter outcome observation;
6. accepted outcome event.

If a crash occurs after the point where invocation may have begun, recovery must treat the outcome as UNKNOWN unless the adapter contract proves non-execution. Lease expiry alone is not proof of non-execution.

### F02-D — Fencing and guarded dispatch

A database fencing token alone does not stop a stale worker from invoking an external adapter after losing its lease. The final adapter/gateway boundary must validate the current ownership generation immediately before invocation, or the design must prevent such workers from reaching the adapter. Do not introduce a parallel dispatch path that bypasses the guarded runtime gateway.

### F02-E — Action vs attempt outcome semantics

Preserve the distinction between:
- action lifecycle (PROPOSED/AUTHORIZED/DISPATCHING/SUCCEEDED/FAILED/DENIED/UNKNOWN/RECONCILING); and
- per-attempt outcome (SUCCEEDED/DEFINITE_NOT_EXECUTED/DEFINITE_FAILURE/UNKNOWN).

The current model's attempt outcomes are not sufficient to authorize retries. A safe retry, if ever supported, must be a separate explicit command, with policy authorization, a new attempt ID and adapter-specific proof that prior execution did not occur. Never infer retry eligibility from timeout, lease expiry or absent provider record.

### F02-F — Reconciliation concurrency and authority

Each reconciliation operation needs a unique reconciliation ID, actor, start event, and binding to action + attempt. Raw observation, validated evidence and accepted resolution must be distinct. Concurrent workers require single-winner or deterministic conflict semantics with fencing. Operator resolution must be separately authorized and audited, and cannot manufacture provider evidence or erase prior UNKNOWN history.

### F02-G — Retention and integrity

Implement the ratified design targets only after legal/security/operations validation of retention, archive, deletion and backup requirements. Define event integrity threat model and key custody before claiming tamper evidence. Do not treat a hash/digest alone as proof of actor authority or external outcome.

## 6. Recommended implementation decomposition

| Work package | Deliverable | Gate |
|---|---|---|
| WP1 amendment | Resolve all blocking WP1 review findings; ratify event semantics and API contract | Explicit design ratification |
| WP1-C pure contract | Typed repository interfaces, command validation, error taxonomy and model/contract tests; no database or external side effects | Code review + tests |
| WP2-A persistence | PostgreSQL repository, schema/migrations, append/projection transaction, unique idempotency scope | Separate WP2 approval |
| WP2-B concurrency/recovery | Independent connections/processes, fencing, crash injection, restart recovery and ambiguous-ack tests | Ephemeral PostgreSQL CI evidence |
| WP3 integration | Coordinator calls only guarded runtime gateway; synthetic adapter only | Identity and runtime boundary gates |
| WP4 staging | Isolated staging roles/topology and synthetic-only validation | Explicit staging approval |
| External dispatch | Adapter-specific provider semantics and reconciliation evidence | Separate explicit approval |

Do not combine the design amendment, DB provisioning, staging deployment and real provider dispatch in one change.

## 7. Required acceptance tests

1. Same idempotency scope/key + same digest concurrently creates exactly one action; every loser returns the same action ID and state.
2. Same scope/key + different digest returns conflict before any side effect.
3. Ambiguous create/append acknowledgement resolves to existing action or explicit integrity/unavailable error; never duplicate create.
4. Independent DB connections/processes cannot commit the same aggregate sequence.
5. Append and projection are atomic under transaction failure at every write boundary.
6. Projection rebuild from genesis equals stored projection; sequence gap, tampering and unsupported schema fail closed.
7. Duplicate attempt reservation is rejected; stale fencing generation cannot append or reach dispatch.
8. Crash before call-boundary marker remains safely pre-dispatch; crash after possible invocation becomes UNKNOWN.
9. UNKNOWN cannot dispatch or create another attempt through ordinary replay.
10. Adapter-authoritative reconciliation binds action, attempt, tenant, canonical principal, intent digest and provider.
11. Concurrent reconciliation cannot commit conflicting outcomes; stale reconciliation worker is rejected.
12. Evidence persistence failure after side effect never triggers blind redispatch.
13. Runtime role cannot mutate/delete historical events or perform schema DDL; migration role is separate.
14. Restart and multi-replica tests run against ephemeral PostgreSQL, not only in-memory fakes.

Test source presence is not execution evidence. Every passing result must identify exact commit, command, database engine/version and CI run.

## 8. Change boundary

No source code, SQL schema, migration, role, database, credentials, staging project, deployment, endpoint or provider integration was modified. No tests or CI workflows were executed in this audit. This is a static source/design audit.

## 9. Acceptance decision

**F-02 remains OPEN (P0).** The replay store and pure lifecycle prototype are useful foundations, but they do not satisfy the durable action invocation ledger contract as a unified system.

Next safe step: amend WP1 in documentation to resolve the review memo's blocking findings, then prepare a separately scoped pure contract/model change. Do not begin WP2 database persistence or staging operations without their own explicit gate and approval.
