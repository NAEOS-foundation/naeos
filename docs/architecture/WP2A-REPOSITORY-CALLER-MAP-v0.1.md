# WP2A Repository and Caller Map v0.1

**Status:** Read-only source audit; findings for WP2 design  
**Audit base:** `main` at `0d99a48456191df5d3c28431159ce79af7d34418`  
**Related:** PR #1005 (WP2 persistence repository contract), PRR #990, WP1-C Action Ledger v3, #947/#972 execution-surface gates.

## 1. Executive result

WP2 requires a dedicated durable invocation repository. The repository currently contains three related but non-equivalent persistence/contract surfaces:

1. `internal/controlplane.PostgresLedger` and `PostgresLedgerRepository`: durable Control Plane decision/evidence ledger and a transactional approval/policy/grant execution-claim path.
2. `internal/runtime/gateway.InvocationStore`: atomic replay claim by invocation ID, with in-memory and database-backed implementations.
3. `internal/actionledger/contract`: pure Action Ledger v3 lifecycle contract, including dispatch/outcome/reconciliation semantics.

The source survey did **not** identify an existing PostgreSQL repository that persists the complete WP1-C invocation aggregate and lifecycle event stream with scoped idempotency, projection atomicity, expected-version CAS, fencing, replay/recovery, and role-separated privileges.

Do not conflate these three surfaces or replace one with another without a separate compatibility design.

## 2. Repository map

| Surface | Source | Observed responsibility | WP2 disposition |
|---|---|---|---|
| Control Plane ledger | `internal/controlplane/postgres_ledger.go` | PostgreSQL append-only Control Plane ledger; chain/head verification on load | Reuse only compatible primitives; not invocation store |
| Control Plane repository | `internal/controlplane/postgres_ledger_repository.go` | `Append`, atomic `ClaimExecution`, reconciliation repository behavior | Existing decision/approval transaction; not WP1-C lifecycle persistence |
| Control Plane composition | `internal/controlplane/production_runtime.go`, `production_auth.go` | Opens DB, checks runtime role/schema, loads ledger, wires JWT validator, decision gateway and reconciler | Decision/reconciliation API path; no WP1-C invocation repository wired |
| Runtime replay contract | `internal/runtime/gateway/replay_store.go` | `InvocationStore.Claim(invocationID)` | Too narrow for WP2 repository contract |
| Runtime replay DB implementation | same file: `DatabaseInvocationStore` | Inserts globally unique invocation ID and consumed timestamp | Replay guard only; lacks tenant/principal/idempotency digest and event/projection |
| Runtime gateway | `internal/runtime/gateway/gateway.go` | Policy evaluation, optional decision revalidation, replay claim, sandbox execution and observation | Final controllable execution boundary; fencing-generation contract not represented by current `InvocationStore` |
| Action Ledger v3 contract | `internal/actionledger/contract/outcome_v3.go`, `types.go` | Typed lifecycle events and v3 outcome/reconciliation validation | Normative lifecycle contract; no persistence adapter found |
| Runtime CLI composition | `cmd/naeos/agent_request_cmd.go` | Enables replay protection and required revalidation; replay store selected by `--replay-db` | Default may be process-local; configuration must be audited per deployment |
| Runtime bridge composition | `cmd/naeos/runtime_bridge_cmd.go` | Enables replay protection and required revalidation | Nil replay store falls back to in-memory store |
| CrewAI integrations | `docs/experiments/NAEOS-CrewAI-Source-Path-Inventory-v2.md` | Multiple adapter paths include direct invocation/bypass findings | Separate execution-surface gate; must not assume all traffic reaches Go gateway |

## 3. Confirmed source findings

### 3.1 Control Plane ledger is not the invocation lifecycle repository

`PostgresLedgerRepository.ClaimExecution` validates active policy, grant, and optional single-use approval under a PostgreSQL transaction, then appends `EXECUTION_STARTED`. The transaction protects that existing Control Plane claim.

The production composition configures:
- JWKS identity validation;
- `RepositoryDecisionGateway`;
- `PostgresLedgerRepository` as the reconciliation repository;
- decision and reconciliation HTTP handlers.

The inspected `ProductionHandler` exposes `POST /api/control-plane/decision` and `POST /api/control-plane/executions/{executionID}/reconcile`. This is not evidence that Action Ledger v3 invocation creation, dispatch attempts, outcome acceptance, or WP1-C reconciliation events are persisted through a dedicated repository.

The reconciliation handler derives the actor from the validated token subject and checks a reconciliation scope. The inspected path does not, by itself, prove a separate durable operator-authority decision or the complete canonical tenant/principal binding required by WP2. Keep the related F-09 gate open until its authority contract is independently satisfied.

### 3.2 Replay store is only a consumed-ID guard

The current interface is:

`Claim(invocationID string) (bool, error)`

The database implementation writes only:
- `invocation_id` (primary key);
- `consumed_at`.

It does not persist:
- tenant ID;
- verified principal issuer and subject;
- idempotency key and canonical request/intent digest;
- invocation aggregate/version;
- lifecycle event sequence and immutable event payload;
- projection;
- dispatch attempt and fencing generation;
- outcome/evidence/reconciliation binding.

It cannot implement the WP2 repository contract by itself.

### 3.3 Runtime DDL and privilege-boundary conflict

`DatabaseInvocationStore.ensureTable()` executes `CREATE TABLE IF NOT EXISTS naeos_invocation_replay` during runtime initialization/claim. This conflicts with the ratified WP2 role model, under which runtime cannot perform DDL.

Do not extend or reuse this initialization pattern for the WP2 invocation repository. Schema creation must be migration-owned, while runtime receives only reviewed grants/functions. This is a design finding; no role or database was changed.

### 3.4 In-memory fallback remains possible

- `cmd/naeos/agent_request_cmd.go`: replay store is selected from `--replay-db`; the flag description says omission is for local/test in-memory replay.
- `cmd/naeos/runtime_bridge_cmd.go`: nil replay store is replaced by `NewInMemoryInvocationStore()`.

The in-memory store explicitly does not provide restart or cross-replica protection. These paths must be classified by deployment profile and configuration before any production guarantee is claimed.

### 3.5 Runtime gateway boundary lacks the WP2 fencing contract

`ExecutionGateway` optionally revalidates decisions, claims replay identity, and invokes the sandbox. Current `InvocationStore` has no tenant-scoped ownership generation, expected aggregate version, or final-boundary fencing check.

A durable database claim alone cannot prove that a stale worker cannot reach an external adapter after losing ownership. The final controllable gateway/adapter boundary must receive and validate the current fencing generation before dispatch; until then, the corresponding runtime path remains gated.

### 3.6 Identity and tenant binding gap to resolve in WP2B

The production authorization handler validates a JWT against configured issuer/audience/JWKS and derives the requesting agent from `claims.Sub`; it overwrites caller-supplied agent identity and removes caller-supplied policy/grant/context authority.

That is a useful trusted-subject boundary, but the inspected handler does not establish the full WP2 canonical principal tuple and tenant membership binding on the invocation repository path. WP2B must consume a verified principal object from the approved NAEOS identity adapter and a server-resolved tenant membership. Do not accept issuer, subject, or tenant authority from request-body fields.

## 4. Existing design-document conflict requiring reconciliation

`docs/architecture/production-action-ledger-persistence-contract.md` proposes unique scope `(tenant_id, principal_id, idempotency_key)`.

The newly ratified WP2 baseline requires `(tenant_id, principal_issuer, principal_subject, idempotency_key)`.

These are not interchangeable without an explicit mapping contract. WP2B must decide whether a stable internal principal ID is a canonical, immutable, issuer-bound identity key and prove its lifecycle/uniqueness semantics. Until then, implement the ratified issuer+subject scope; do not silently downgrade to `principal_id` or create two competing uniqueness definitions. Update/supersede the older proposal through a separately reviewed documentation change.

## 5. Caller/composition-root coverage and limits

The current survey confirms relevant composition points in:
- production Control Plane HTTP runtime;
- CLI agent request;
- CLI runtime bridge;
- generic runtime gateway;
- CrewAI integration/adapter paths.

This is a targeted source survey, not a complete repository-wide call graph. It does not establish that every provider, third-party SDK, workflow, plugin, or downstream integration reaches the guarded Go gateway. PRR #947 (full execution surface inventory) and #972 (adapter/composition-root inventory and CrewAI integration) remain separate gates.

## 6. WP2B design consequences

Before writing implementation code, finalize:

1. **Canonical identity input:** verified issuer + subject from NAEOS JWT validation, server-resolved tenant membership, immutable principal binding.
2. **Repository ownership:** dedicated WP1-C invocation repository; keep Control Plane decision ledger and replay guard as distinct components until a reviewed migration/compatibility plan exists.
3. **Replay transition:** replace the notion of one-time consumed-ID claim with durable invocation aggregate/event lifecycle; no parallel replay store may independently authorize dispatch.
4. **Transaction boundary:** idempotency binding, initial event, and projection commit atomically; later transitions use expected-version CAS and fencing.
5. **Final dispatch fence:** gateway/adapter must reject stale generation immediately before external invocation.
6. **Role topology:** migration-owned DDL; runtime/reconciliation least-privilege operations; no runtime table creation.
7. **Compatibility:** map all current gateway and CLI callers; retain explicit local-only in-memory behavior, but prevent it from being represented as production durability.

## 7. Audit status and non-authorization

This document records source inspection only. No source code, tests, workflow, SQL, migration, database, credential, deployment, endpoint, or provider state was changed or executed during WP2A.

WP2A identifies a clear implementation boundary but does not close any production-readiness gate. Production remains **NO-GO**. WP2B contract/API design and caller-level compatibility review are the next safe work items; implementation and shared database changes remain separately gated.
