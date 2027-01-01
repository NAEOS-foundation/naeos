# WP2 Persistence Repository Contract and Test Matrix v0.1

**Status:** RATIFIED DESIGN BASELINE — implementation and database changes remain separately gated  
**Ratified:** 2026-12-25  
**Authority:** Project-owner confirmation in the NAEOS engineering conversation  
**Base:** `main` at `0d99a48456191df5d3c28431159ce79af7d34418`  
**Related:** PRR #990; WP1 contract amendments v0.1; Action Ledger v3 outcome contract (PR #1002); existing Control Plane persistence contracts; production Action Ledger persistence proposal.

## 1. Scope and decision boundary

This document translates the ratified WP2 persistence architecture into repository-facing contracts and reproducible acceptance tests. It is a design baseline, not a SQL migration, production schema approval, runtime activation, or deployment authorization.

In scope:
- a durable invocation aggregate and append-only lifecycle event stream;
- scoped idempotency, transactional projection updates, expected-version concurrency, and fencing;
- repository interfaces and typed failure semantics;
- least-privilege database roles;
- local/CI ephemeral PostgreSQL verification.

Out of scope:
- shared staging or production database connections or mutations;
- schema migration execution, credential/role changes, or deployment;
- protected endpoint activation, provider execution, adapter dispatch, retries, or paid inference;
- replacing NAEOS native JWT identity with Supabase Auth;
- implementing a cryptographic reconciliation verifier before trust-anchor, key lifecycle, and authoritative evidence-source decisions are separately approved.

## 2. Existing repository baseline (do not duplicate)

At the ratified base commit:
- `internal/controlplane.PostgresLedger` persists the existing Control Plane ledger through PostgreSQL functions, serializes the ledger head, and verifies sequence/hash-chain/head integrity on load.
- `PostgresPolicyRepository`, `PostgresGrantRepository`, and `PostgresApprovalRepository` already provide PostgreSQL-backed repositories.
- `PostgresLedgerRepository.ClaimExecution` already performs an atomic policy/grant/approval fence and appends the existing `EXECUTION_STARTED` intent.
- `.github/workflows/control-plane-postgres-integration.yml` provisions disposable PostgreSQL 17.6 databases and separate runtime/admin connection strings for its integration job.
- `docs/architecture/production-action-ledger-persistence-contract.md` describes a proposed invocation aggregate, but it is not evidence that this aggregate or its idempotency table is implemented.
- The existing Control Plane ledger and its `EXECUTION_STARTED` event are not, by themselves, the WP1-C Action Ledger v3 invocation repository. Do not silently reuse the legacy decision-ledger identity or event semantics as the new invocation store.

Consequently, WP2 is an additive repository boundary and integration slice. It must reuse verified primitives where compatible, while preserving the distinct invocation identity, event contract, and tenant/principal idempotency scope.

## 3. Normative invariants

### 3.1 Invocation identity and idempotency

The server generates an immutable `invocation_id`. The idempotency binding is unique on:

`(tenant_id, principal_issuer, principal_subject, idempotency_key)`

The issuer and subject are taken from the verified NAEOS canonical principal, not request-body fields. Tenant membership is resolved through the approved identity/membership boundary. The idempotency key is opaque and must not be logged.

The record also binds:
- canonical request/intent digest;
- canonicalization version;
- action/tool and target digest;
- immutable authorization decision reference and policy/version provenance;
- creation time and current aggregate version.

Same scope + key + same digest/version returns the existing canonical invocation and current state. Same scope + key + different digest or canonicalization version returns a typed idempotency conflict. A uniqueness conflict followed by an unavailable or inconsistent lookup is an error, never permission to create a replacement. Idempotency claims do not expire through response-cache TTL.

The database uniqueness constraint is the cross-process serialization primitive; a preflight SELECT or process mutex is not sufficient.

### 3.2 Event stream and projection

The WP1-C event stream is authoritative. The invocation projection is a derived read model.

Every accepted transition must atomically:
1. lock or compare-and-set the invocation aggregate using expected version and fencing generation;
2. validate tenant, canonical principal, intent digest, event schema/version, transition, actor, and required references;
3. append exactly one immutable event with the next sequence;
4. update the projection, last sequence, and digest/version;
5. commit the event, projection, and idempotency binding together.

A projection must be reproducible from genesis. Sequence gaps, duplicate event identity, unsupported required event versions, invalid transitions, digest mismatch, or projection/replay disagreement fail closed and quarantine the aggregate. Do not repair by deleting or rewriting events.

The event vocabulary and outcome semantics remain those of the ratified WP1 contract and PR #1002. Persistence must not invent alternate terminal states or reinterpret `UNKNOWN` as retry eligibility.

### 3.3 Concurrency and fencing

- Every transition carries an expected aggregate version (CAS).
- Every worker/reconciliation ownership generation is monotonically increasing.
- A stale generation cannot append a transition or pass the final guarded adapter-boundary check.
- A lease is coordination metadata, not proof that an expired worker stopped.
- A duplicate dispatch claim is rejected by a durable invariant, not local memory.
- No database transaction remains open across arbitrary adapter/provider dispatch.

If the current adapter boundary cannot check the current fencing generation immediately before invocation, runtime dispatch remains disabled.

### 3.4 Error semantics

Repository methods are context-aware and return typed errors distinguishing at least:
- not found;
- idempotency conflict;
- expected-version/state conflict;
- stale fencing generation;
- unavailable/timeout;
- integrity failure/quarantine;
- unauthorized/stale decision;
- unsupported schema or canonicalization version.

Unavailable, integrity, stale-decision, and unknown-outcome errors must never be converted to an empty result, a new invocation, DENY-as-if-authoritative, success, or permission to dispatch/retry. An authoritative policy DENY is distinct from infrastructure failure.

### 3.5 Transaction and dispatch boundary

The repository may persist an intent and reserve an attempt before dispatch. The service must commit those facts before crossing the external side-effect boundary. It must not hold a PostgreSQL transaction open while calling an adapter/provider.

After dispatch may have begun, a lost acknowledgement or process crash maps to the WP1-defined UNKNOWN path unless authoritative evidence proves otherwise. Recovery performs lookup/reconciliation; it does not redispatch. Retry remains outside the initial synthetic-only integration milestone.

## 4. Repository contract (conceptual API, not exported Go API approval)

The implementation should expose a narrow context-aware repository boundary for:
- create-or-get canonical invocation by scoped idempotency key;
- get invocation under tenant scope;
- append a validated lifecycle event with expected version and fencing generation;
- claim/reserve a dispatch attempt without invoking it;
- record observation/accepted outcome through the WP1 event contract;
- read ordered events and verify/rebuild projection;
- reconcile only through the separately authorized reconciliation workflow.

Exact package placement, Go type names, and method signatures require a caller inventory before implementation. Do not modify the legacy `Ledger` or existing public gateway APIs in place without compatibility analysis.

## 5. Database role model

| Role | Allowed responsibility | Explicitly prohibited |
|---|---|---|
| Migrator/owner | Apply reviewed DDL and controlled schema changes in an isolated target | Runtime dispatch; routine application traffic |
| Runtime | Minimum invocation reads, idempotency claim, approved transition/projection operations through narrow grants/functions | DDL; direct UPDATE/DELETE of event history; policy authoring; grant administration; arbitrary event rewrite |
| Reconciliation | Narrowly read the target invocation/evidence and append an authorized reconciliation decision | Dispatch/retry; rewriting prior UNKNOWN or evidence |
| CI admin | Create/drop disposable databases, roles, migrations, fixtures, and inspect catalogs | Any shared environment credentials or data |
| CI runtime | Exercise repository methods using the same privilege boundary intended for runtime | DDL, admin cleanup, direct history mutation |

Use separate disposable admin/migrator and runtime credentials in tests. Catalog assertions and cleanup use the admin identity; repository lifecycle and atomic-claim tests use the runtime identity. Do not infer least privilege from a test run performed only as database superuser.

Runtime must not receive direct UPDATE/DELETE rights on append-only lifecycle events. Where narrowly scoped database functions are required, verify owner, SECURITY DEFINER status, fixed search_path, execute grants, and absence of role-membership escalation.

## 6. Acceptance test matrix

All PostgreSQL tests run only against an ephemeral isolated PostgreSQL instance/database. Concurrency tests use independent pools/connections and, where practical, independent processes.

| ID | Test | Required result |
|---|---|---|
| WP2-P01 | Same scope/key/digest, concurrent create | Exactly one invocation; all callers resolve the same canonical ID/state |
| WP2-P02 | Same scope/key, different digest/version | Typed idempotency conflict; original binding unchanged |
| WP2-P03 | Different tenant or verified issuer/subject, same key | Independent namespace; no cross-scope disclosure |
| WP2-P04 | Conflict followed by DB outage | Unavailable/indeterminate; no replacement invocation |
| WP2-P05 | Event + projection + idempotency atomicity | Injected failure rolls back all three; no partial visibility |
| WP2-P06 | Concurrent append with same expected version | One winner; losers receive conflict; no duplicate sequence |
| WP2-P07 | Stale expected version | Rejected without event or projection mutation |
| WP2-P08 | Stale fencing generation | Rejected at repository and final guarded-boundary contract |
| WP2-P09 | Event history mutation attempt | Runtime UPDATE/DELETE denied; history remains unchanged |
| WP2-P10 | Replay from genesis | Rebuilt projection exactly matches stored state, sequence, and digest |
| WP2-P11 | Gap, duplicate ID, invalid transition, unsupported version | Integrity failure and aggregate quarantine; no dispatch |
| WP2-P12 | Restart after committed append | Fresh process/pool recovers same event stream and projection |
| WP2-P13 | Crash before durable dispatch boundary | No dispatch claim; safe recovery |
| WP2-P14 | Crash/lost acknowledgement after boundary | UNKNOWN; no automatic redispatch |
| WP2-P15 | Reconciliation duplicate/conflicting evidence | At most one accepted resolution; conflicting observations remain unresolved |
| WP2-P16 | Cross-tenant read/append/evidence association | Denied without leaking existence or data |
| WP2-P17 | Runtime privilege audit | No DDL, event rewrite/delete, admin role inheritance, or direct bypass of guarded functions |
| WP2-P18 | Unavailable DB / timeout | Fail closed; no fabricated state or external side effect |
| WP2-P19 | Transaction rollback and commit-ack ambiguity | Either fully committed and discoverable, or explicit indeterminate lookup; never replacement |
| WP2-P20 | Adapter boundary without current fence | Dispatch path remains disabled/rejected |

Unit/model tests remain useful but do not substitute for PostgreSQL integration tests. Race detector, fuzzing of event/state validation, and independent security review remain required.

## 7. Required implementation evidence

Before WP2 implementation is considered complete, PR evidence must include:
- exact base/head commit and DCO;
- repository caller/composition-root inventory showing no legacy API bypass;
- repository contract tests shared by memory and PostgreSQL adapters;
- ephemeral PostgreSQL workflow logs and test names for P01–P20;
- proof that runtime and reconciliation use their intended non-admin credentials;
- catalog/ACL assertions for all roles and security-definer functions;
- fault-injection evidence for atomicity, restart, and ambiguous acknowledgement;
- race/fuzz/regression results;
- projection replay and quarantine evidence;
- residual-risk record for fencing at the final controllable adapter boundary;
- independent security review before any production-readiness promotion.

## 8. Sequenced work packages

1. **WP2A — Repository/caller map:** map existing PostgresLedger, repositories, Action Ledger v3 contract, invocation callers, schema ownership, and bypass surfaces. Read-only.
2. **WP2B — Contract adapter design:** finalize exact Go interfaces, canonical principal scope, typed errors, and compatibility strategy. No DDL.
3. **WP2C — Ephemeral test harness:** prove role-separated local/CI PostgreSQL test setup and reusable repository contract suite. No shared DB.
4. **WP2D — Local implementation:** only after contract review; add the invocation repository and local-only tests. No remote connection or migration execution.
5. **WP2E — Security/operational evidence:** privilege review, concurrency/fault/recovery tests, backup/restore and retention design.
6. **Separate change approval:** produce a migration plan and target-specific review. Staging connection/mutation and production actions require distinct explicit approval.

## 9. Explicit non-authorization

This ratification approves the design baseline only. It does not authorize:
- schema or migration changes or execution;
- connection to or mutation of shared staging/production databases;
- credentials, role, environment-variable, or Railway/Supabase changes;
- deployment, endpoint activation, provider execution, dispatch, or retry;
- promotion of any PRR gate to PASS without reproducible evidence.

NAEOS production disposition remains **NO-GO** until all applicable PRR gates pass and release approval is separately recorded.
