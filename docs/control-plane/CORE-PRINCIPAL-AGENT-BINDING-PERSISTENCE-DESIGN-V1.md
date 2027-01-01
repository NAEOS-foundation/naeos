# Core Principal-to-Agent Binding — Persistence and Transaction Design v1

**Status:** RATIFIED DESIGN BASELINE (2027-01-01) — IMPLEMENTATION AND DATABASE CHANGES NOT AUTHORIZED  
**Scope:** Exact persistence model, repository/unit-of-work boundary, database privileges, migration strategy, rollback, and verification plan for the already-ratified principal-to-agent binding contract.  
**Depends on:** `docs/control-plane/CORE-PRINCIPAL-AGENT-BINDING-CONTRACT-V1.md`; Core Authorization API v1 ratification; WP2 persistence baseline; production Control Plane persistence ADR.  
**Target:** `NAEOS-foundation/naeos`

## 1. Decision boundary

This proposal translates the ratified binding contract into an implementation-ready design candidate. It does not implement code, prescribe an executable migration, inspect or connect to a live database, provision a binding, alter grants/roles/credentials, activate routes, or authorize staging/production access or deployment.

The ratified invariants remain controlling:

- canonical key is exactly `(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`;
- `profile_version` is provenance/context, not a seventh key component;
- active binding cardinality is one-to-one in both directions;
- historical disabled/revoked records are retained;
- rebinding creates a new identity/revision and evidence;
- reactivation is explicit, separately authorized, and audited;
- no legacy identity inference or fallback is allowed;
- `ALLOW` is not consumable before durable decision evidence commits;
- Operations independently controls runtime admission.

Where this proposal conflicts with a ratified contract, the ratified contract wins. Any semantic change requires a new owner decision.

### 1.1 Owner ratification — 2027-01-01

The owner ratifies this document as the Gate B persistence and transaction **design baseline**. On 2027-01-02 (WIB), the owner separately ratified all nine decisions recorded in Section 10. This document consolidates those decisions without authorizing implementation.

This ratification is deliberately limited:

- All nine Section 10 design decisions are resolved and ratified; they are no longer open design blockers.
- Ratification does **not** authorize code implementation, SQL/DDL/DML, database inspection or access, migrations, role/grant changes, provisioning, legacy mapping/backfill, credentials, route activation, staging/production access, deployment, or cutover.
- This PR remains a design-only documentation change and must not be merged or treated as an implementation authorization. Any subsequent implementation requires a separately bounded owner authorization and a separate implementation PR.


## 2. Repository findings that shape the design

The current repository has PostgreSQL repositories for policies, grants, approvals, and the decision ledger. The production runtime initializes those repositories and verifies the existing private schema and ledger. The production decision handler currently resolves a verified `api.CanonicalPrincipal`, checks `naeos:control-plane:decision:write`, then derives the internal agent value from `principal.BindingID()`. There is no principal-to-agent binding repository wired into that handler.

The existing `LedgerRepository.Append` contract returns after commit, and the current repository boundaries do not expose a shared transaction spanning binding/grant/policy/membership reads and the decision evidence append. Calling the existing binding lookup and ledger append independently would therefore leave a time-of-check/time-of-use gap and would not prove the required atomicity.

The production runtime already validates the dedicated runtime database role and the presence of the private `naeos_control_plane` schema. The existing migration and role model must be extended only after schema-owner review; this proposal does not assume that the live database matches repository migration history.

## 3. Proposed persistence model

Use two new logical relations in the existing private `naeos_control_plane` schema. Names below are proposed identifiers, not an approved DDL script.

### 3.1 Immutable binding revisions and current-state projection

Use immutable revision records as the authoritative binding history and a separate current-state projection for efficient active-state resolution. The logical names below are proposed identifiers, not an approved DDL script.

**Immutable revision relation** (proposed name: `principal_agent_binding_revisions`):

- `binding_id` UUID NOT NULL: stable binding identity; remains stable across lifecycle changes to that binding.
- `revision` BIGINT NOT NULL: positive, monotonically increasing revision; unique with `binding_id`.
- `canonical_binding_id` TEXT NOT NULL: exact `naeos-principal:v2:` opaque canonical identity.
- `issuer`, `audience`, `token_profile_id`, `principal_kind`, `subject_id`: exact verified canonical tuple components.
- `client_id` TEXT NOT NULL DEFAULT '': empty string remains distinct from SQL NULL; NULL is not representable.
- `agent_id` TEXT NOT NULL: explicit NAEOS agent identity.
- `profile_version_at_bind` BIGINT NOT NULL: provenance, not part of the six-component key.
- `status` TEXT NOT NULL: `active`, `disabled`, or `revoked`.
- `effective_from` TIMESTAMPTZ NOT NULL; `expires_at` is NOT NULL for ordinary bindings and may be NULL only for a separately explicit policy-authorized non-expiring exception with auditable evidence.
- `revoked_at` TIMESTAMPTZ with state consistency checks.
- Exact immutable lifecycle `evidence_ref` and `evidence_digest`.
- Server-controlled creation timestamp and operation lineage.

Every lifecycle transition inserts a new revision. Existing revision rows and their evidence references/digests are never updated or deleted. A renewal also creates a new revision. Rebind/replace creates a distinct binding identity and its initial revision; it never repurposes the prior identity.

**Current-state projection** (proposed name: `principal_agent_bindings_current`):

- One projection row per binding identity, identifying its current revision and current status.
- Projection changes occur atomically with insertion of the new immutable revision, lifecycle event, evidence reference, and authoritative ledger event.
- The projection is derived state, not historical authority; it can be rebuilt from immutable revisions and committed lifecycle events.
- Partial unique constraints on active projection rows enforce one active binding per exact six-part canonical principal and one active binding per `agent_id`.
- Projection updates use expected-version CAS and the approved transaction lock discipline.

The repository must verify that `canonical_binding_id` recomputes from the exact tuple using the canonical v2 encoder. The six tuple columns must not be normalized at lookup time. No fallback lookup by subject, email, display name, or caller-supplied agent identity is allowed.

### 3.2 `principal_agent_binding_events`

Append-only lifecycle evidence index, one row per committed lifecycle operation:

- `event_id` UUID primary key;
- `operation_id` UUID NOT NULL, unique for idempotent operation replay;
- `binding_id` UUID NOT NULL (the binding identity whose lifecycle event is being recorded);
- `binding_revision` BIGINT NOT NULL (the resulting revision for the event's subject binding);
- `operation_type` constrained to provision, disable, revoke, rebind/replace, or reactivate;
- `prior_status` and `resulting_status`;
- `prior_binding_id` UUID NULL only when no prior binding exists (initial provision);
- `prior_binding_revision` BIGINT NULL only when no prior binding exists (initial provision);
- `resulting_binding_id` UUID NOT NULL for every operation;
- `resulting_binding_revision` BIGINT NOT NULL for every operation;
- exact `canonical_binding_id`, `agent_id`, and actor/verifier/approver principal evidence references;
- `policy_version` / operation-specific scope version;
- `reason`, server timestamp, immutable evidence reference and digest;
- canonical event payload or a reference to the authoritative ledger event.

For initial provision, both prior fields MUST be NULL and the resulting pair MUST identify the newly created binding at its initial revision. For disable, revoke, and reactivate, the prior pair identifies the immediately preceding revision of the same binding and the resulting pair identifies the new revision of that binding. For rebind/replace, both prior fields are required and identify the exact old binding identity and revision; the resulting pair is required and identifies the newly created binding identity and its initial revision. A rebind MUST NOT reuse the old binding ID or revision. Partial prior pairs are invalid. Enforce these rules with database CHECK constraints and transaction-level validation; operation type alone must not be used to infer lineage from mutable current state.

The relation is an index/projection of lifecycle evidence, not an alternative mutable audit log. The authoritative event must also be represented in the append-only Control Plane ledger under the same transaction. Runtime must not have UPDATE or DELETE privileges on lifecycle event rows.

### 3.3 Constraints and indexes

The migration candidate must enforce these invariants in PostgreSQL, not only in application prechecks:

1. Immutable revision relation primary key is `(binding_id, revision)`; `revision > 0` and `profile_version_at_bind > 0` (or the exact version domain accepted by the trusted registry).
2. Current-state projection has one row per `binding_id` and references an existing immutable revision.
3. Status CHECK is limited to `active`, `disabled`, `revoked` in both revision and projection representations.
4. Revoked state requires `revoked_at IS NOT NULL`; active/disabled states require `revoked_at IS NULL`.
5. `effective_from` is required; `expires_at` is required except for an explicit policy-authorized non-expiring exception; when present, require `expires_at > effective_from`.
6. Evidence digest format CHECK: prefix `sha256:` and exactly 64 lowercase hex characters after the prefix.
7. Partial unique index on the current-state projection over the exact six canonical tuple columns WHERE status = 'active'. This includes `client_id` as NOT NULL text, preserving empty-string equality.
8. Partial unique index on the current-state projection over `agent_id` WHERE status = 'active', enforcing the ratified one-to-one agent side.
9. Unique `operation_id` on lifecycle events; an operation replay with a different canonical payload must be a conflict.
10. Unique `(binding_id, binding_revision)` for lifecycle revision evidence; each event must reference the exact immutable resulting revision.
11. Foreign-key/consistency constraints between lifecycle event, immutable revision, and projection where compatible with immutable history. Do not use cascading delete.
12. No UPDATE/DELETE path for committed immutable revisions, lifecycle events, or evidence; restrict privileges and add defensive triggers only if the existing schema's threat model requires them.

Do not add uniqueness on `profile_version_at_bind`. Do not use SQL NULL for empty `client_id`. Do not add a fallback lookup by `sub`, `agent_id`, email, or display name.

## 4. Repository and transaction architecture

### 4.1 Narrow read contract

The binding lookup remains narrow and accepts only an opaque verified principal:

```go
type PrincipalAgentBindingRepository interface {
    ResolveActive(
        ctx context.Context,
        principal api.CanonicalPrincipal,
        now time.Time,
    ) (PrincipalAgentBinding, error)
    GetByID(ctx context.Context, bindingID string) (PrincipalAgentBinding, error)
}
```

The implementation derives all six key components from `api.CanonicalPrincipal`; callers cannot supply or override the tuple. It returns the resolved `agent_id`, binding ID/revision, canonical binding ID, profile-version provenance, validity interval, and evidence reference/digest. It must distinguish not found, disabled, revoked, expired, not-yet-effective, conflict, integrity, and unavailable outcomes exactly as specified by the binding contract.

### 4.2 Decision unit of work

Do not implement the production path as `ResolveActive()` followed by the existing standalone `Ledger.Append()`. Those calls may use different transactions and allow revocation or grant/policy state to change between resolution and durable decision evidence.

Introduce a transaction-aware decision unit of work. Names are illustrative:

```go
type AuthorizationDecisionUnitOfWork interface {
    EvaluateAndCommit(
        ctx context.Context,
        input VerifiedDecisionInput,
    ) (CommittedDecision, error)
}
```

The transaction implementation must:

1. Begin a bounded PostgreSQL transaction at **SERIALIZABLE** isolation.
2. Acquire locks in this deterministic order: (a) principal-agent binding, (b) membership authority, (c) grant, (d) active policy/version, (e) approval/idempotency record, and (f) ledger head. Any additional lock must be documented and must not invert this order.
3. Recheck the exact canonical tuple, canonical ID integrity, binding status, effective interval, evidence digest, and binding revision. Derive the repository-resolved `agent_id` exclusively from this authoritative binding.
4. Validate every supplied caller `agent_id` hint (request-level and action-level) as an exact match against the repository-resolved `agent_id`. A mismatch MUST abort the unit of work and return 403 **before** grant/policy evaluation, approval consumption, decision-evidence construction, or ledger append. Omitted hints are allowed and never become an identity source. This check is part of the transaction-aware unit of work; the handler MUST NOT defer it until after `EvaluateAndCommit` returns.
5. Resolve membership under the ratified membership contract, including the 60-second snapshot maximum age. For an authority whose membership rows share this PostgreSQL transaction, lock and validate the authoritative membership row in the same transaction. For an external authority, acquire the linearizable decision-fence reservation described in Section 4.2.1 **before** opening the PostgreSQL transaction; inside the transaction validate the signed reservation and persist its authority revision and fencing generation in decision evidence. A snapshot alone is insufficient.
6. Resolve grant and active policy/version from authoritative persisted state; do not accept caller-supplied authority.
7. Evaluate policy using a pure in-transaction decision function. No network call, adapter dispatch, or runtime execution occurs while the transaction is open.
8. Append immutable decision evidence through a transaction-bound ledger writer using the same database transaction/connection.
9. Commit. Only after confirmed commit may the handler return a usable `ALLOW` and its evidence reference/digest.
10. On serialization failure, deadlock, or expected-version conflict, retry from authoritative reads within a bounded retry budget; on exhaustion return `INDETERMINATE`. Never reuse an earlier candidate `ALLOW`.
11. If commit outcome is unknown, return `INDETERMINATE`; reconcile by stable operation/idempotency identity and never issue a fresh allow on guesswork.

The existing pool-level ledger append API is not sufficient to establish this atomic boundary by itself. The implementation must expose a transaction-scoped append operation or a database function invoked inside the same transaction. The function must append the event and advance the ledger head atomically, preserving the existing hash-chain invariants.

The successful transaction commit containing the authoritative state checks and decision evidence is the authorization linearization point. Revocation/disable must lock and update the same binding row and append its lifecycle evidence atomically. If revocation commits first, a subsequent decision denies. If decision evidence commits first, that decision is ordered before the later revocation; all subsequent decisions after revocation commit must observe the new state. Do not hold a transaction open across Operations runtime admission or execution.

### 4.2.1 External membership authority — decision-fence handshake

A PostgreSQL SERIALIZABLE transaction cannot serialize a revocation performed by an authority whose authoritative membership state is outside this database. The adapter boundary MUST therefore expose one of two explicit modes; an implementation must declare which mode applies to each tenant-scoped membership authority and must not silently downgrade between them.

**Mode A — transactionally lockable authority.** The authoritative membership row is stored in this PostgreSQL database and is changed by the same transaction domain. Decision evaluation locks that exact tenant/principal membership row and reads its current revision/status. Revocation takes the conflicting lock and updates the same row plus its revocation evidence in one transaction. The database commit order is the linearization order.

**Mode B — external authority with a decision-fence reservation.** Before opening the decision database transaction, the adapter obtains a durable, linearizable reservation from the external authority, scoped to the exact tenant, canonical principal, membership revision, and stable decision/idempotency identity. The reservation returns a signed fence token containing at minimum the authority identifier, tenant/principal binding, membership revision, monotonically increasing fencing generation, reservation/decision identity, and validity/terminal-state information. The authority MUST serialize reservation acquisition and revocation for that membership subject:

- If revocation is authoritatively committed first, reservation acquisition is denied and the decision fails closed.
- If the reservation is granted first, the authority MUST NOT report the revocation as authoritatively committed/confirmed until that reservation reaches a terminal state. Revocation may be pending, but the pending request must not be represented as completed revocation.
- The decision transaction validates the token's signature, exact tenant/principal/decision binding, revision, generation, and validity using trusted local verification; it persists the verified authority revision, fencing generation, and reservation identity in the immutable decision evidence. No network call to the authority occurs while the PostgreSQL transaction is open.
- After a confirmed database commit, the adapter marks the reservation committed/released. After a confirmed database rollback, it aborts/releases the reservation. If the database commit outcome is unknown, the reservation MUST remain fenced while the system reconciles the stable decision identity against durable idempotency and ledger state; it must not be released on timeout or guesswork.
- The authority may complete a pending revocation only after all earlier reservations for that subject have reached terminal state. Any later reservation must then observe the new revoked revision and be denied.
- A missing, stale, expired, malformed, unverifiable, mismatched, or unavailable reservation; a revision/generation regression; an unhealthy invalidation channel; or an inability to establish reservation terminal state yields DENY or INDETERMINATE as appropriate, never ALLOW.

The reservation is a serialization fence, not a cache lease. Its lifecycle must be durable and recoverable across adapter/process restart. Automatic expiry MUST NOT allow a decision transaction to commit after the authority has treated its reservation as expired or after a revocation has been confirmed. If bounded reservation expiry is used, the authority and adapter must prove that expiry fences late commits and must reconcile any uncertain database commit before releasing the reservation. Otherwise the authority must retain the reservation until explicit commit/abort reconciliation. This requirement prevents a check-then-commit gap; a best-effort invalidation notification or a second unprotected read is not sufficient.

The resulting ordering guarantee is precise: a revocation confirmed before reservation acquisition prevents the decision; a reservation acquired before revocation prevents that revocation from being confirmed until the decision commits or is conclusively aborted. Therefore every decision-evidence commit is ordered either before the confirmed revocation or after the decision has been denied. All subsequent authorization decisions after authoritative revocation confirmation must observe the revoked revision and deny. The 60-second membership snapshot maximum age remains an independent upper bound and does not replace this fence.

### 4.3 Idempotency

The decision unit of work must integrate with the ratified idempotency/replay contract:

- uniqueness scope is `tenant + issuer + subject + key`, consistent with WP2;
- bind the idempotency key to a canonical request hash;
- exact committed terminal replay by the same verified principal and same canonical request returns the original terminal decision and evidence reference/digest;
- reuse of the same scoped key with a different canonical request hash is conflict;
- in-progress matching request does not start a second evaluation or approval consumption;
- unknown/inconsistent idempotency state is `INDETERMINATE`;
- idempotency claim, approval consumption (if any), binding/authority checks, decision evidence, and terminal result must be committed atomically or by an explicitly recoverable protocol that prevents double consumption.

The design must reconcile this with the repository's existing WP2 idempotency baseline (tenant + issuer + subject + key). It must not silently weaken or replace that baseline.

## 5. Handler integration

The production decision handler order is:

1. Verify bearer token signature and registered claims using the selected trusted profile.
2. Resolve valid `api.CanonicalPrincipal`.
3. Enforce `naeos:control-plane:decision:write`.
4. Pass any request-level and action-level `agent_id` values to the transaction-aware unit of work strictly as untrusted optional hints; do not use them to resolve identity or populate trusted fields.
5. Inside the unit of work, resolve and lock the authoritative binding, derive its `agent_id`, and reject every supplied hint that is not an exact match with 403 **before** policy evaluation or any durable decision/evidence side effect. A mismatch must not persist an `ALLOW`, consume approval, or append decision evidence.
6. Populate internal agent fields only from the resolved binding. Never use `principal.BindingID()` as `agent_id`.
7. Discard caller-supplied grant, policy, and trusted authorization context.
8. Return `ALLOW` only after the decision evidence transaction commits; repository, evidence, or commit uncertainty returns `INDETERMINATE` / unavailable.
9. Operations independently performs runtime admission.

No unbound request may reach the decision gateway. Initial implementation should perform authoritative binding reads for every decision. Any cache requires a separately ratified revocation-visibility and invalidation design.

## 6. Least-privilege database roles

Retain the existing environment-specific database target and private schema boundary. This design does not authorize creating roles or changing grants.

The approved privilege boundary is:

| Role | Purpose | Binding privileges |
|---|---|---|
| Dedicated migration owner | Apply separately reviewed schema changes only | DDL in `naeos_control_plane`; never used by the running service |
| Binding read role | Resolve binding state | Only required SELECT access to the current-state projection and immutable revisions/evidence metadata |
| Decision transaction role | Execute the approved decision unit of work | Execute only explicitly approved transaction-bound decision/evidence functions; no direct lifecycle table writes |
| Browser-facing roles (`anon`, `authenticated`, `service_role` as applicable) | Browser/API-facing access | No direct access to private binding or lifecycle relations |

No runtime role receives DDL, schema ownership, superuser, role administration, or `BYPASSRLS` privileges. No direct lifecycle write grants are permitted on binding revision, projection, or lifecycle-event relations. All lifecycle changes must pass through a controlled transaction interface; lifecycle write APIs and administrative scopes remain outside this design's implementation authorization.

The transaction-bound decision/evidence function must preserve the same transaction, ledger, evidence, and lock invariants defined in Sections 4 and 5. RLS is defense in depth, not a replacement for repository-level principal scoping and least privilege.

## 7. Migration and rollout plan

No live database inspection or migration is part of this proposal. A future implementation must be staged as follows:

| Phase | Scope | Exit evidence |
|---|---|---|
| D0 — Design review | Ratify exact table representation, indexes, constraints, transaction isolation/lock order, role grants, evidence integration | Owner approval plus independent schema/security review |
| D1 — Local implementation | Domain types, repository contract, memory fake, transaction-aware PostgreSQL adapter and migration file | Unit tests; no external DB connection |
| D2 — Ephemeral PostgreSQL verification | Apply migration to disposable PostgreSQL; run integration/concurrency/failure tests using independent connections/processes | Full test report, privilege assertions, ledger integrity checks |
| D3 — Staging authorization | Separately authorize exact staging target, role, migration SHA and rollback | Explicit environment identity preflight, backup/restore proof, migration receipt, tests after restart |
| D4 — Production readiness review | Review staged evidence, least-privilege grants, operational and rollback evidence | Explicit owner approval for production migration and cutover |
| D5 — Production migration/cutover | Separate authorization only | Reviewed backup/restore, migration receipt, deployment/health evidence, rollback readiness |

Migration must be additive and forward-compatible. It must not rewrite grants, historical ledger events, membership records, or legacy identities. Do not seed guessed principal-agent mappings. Do not backfill from `sub`, `client_id`, existing `agent_id`, email, or display name. Any legacy mapping requires the separate F-01 evidence and approval process.

Each migration must have a unique, immutable version identifier and an immutable checksum recorded in migration history. An applied migration must never be edited in place; every correction is a new forward migration with a new version and checksum. Startup/deployment compatibility gates must verify the applied version and checksum against the application's supported migration set and verify schema compatibility before route or runtime activation. Any missing, mismatched, or incompatible version/checksum/schema state fails closed and rejects deployment/activation. Before any separately authorized environment migration, verify the expected environment and database target, dedicated migration identity, schema ownership, current schema version, backup/restore evidence, and exact migration checksum. Production and staging credentials/targets must never be shared. Do not use the runtime role for DDL.

## 8. Rollback and recovery

Rollback is application-code rollback with an additive schema retained; it is not destructive down-migration.

- Keep new tables and constraints after application rollback unless a separately reviewed data-retention decision authorizes removal.
- Never delete or rewrite lifecycle events, decision evidence, or ledger events to roll back code.
- The old handler must not be re-enabled if it would interpret `principal.BindingID()` as an agent identity and thereby bypass the binding contract. If no safe compatible application version exists, fail closed and keep the decision route unavailable rather than falling back.
- If migration partially fails, use a reviewed forward repair or restore procedure. Do not improvise destructive cleanup.
- If a decision commit outcome is unknown, reconcile using its stable idempotency/operation identity and durable ledger state; do not issue a second authorization evaluation or duplicate approval consumption.
- Record the last known-good application artifact and migration checksum before any separately approved rollout.

## 9. Required verification plan

### Unit / contract tests

- Exact six-field canonical match resolves exactly one agent.
- Each of issuer, audience, profile ID, principal kind, subject ID, and client ID mismatch independently fails to match.
- Empty client ID matches only empty client ID; NULL is rejected/not representable.
- Profile version is retained as provenance but excluded from the canonical key.
- Invalid canonical principal is rejected before repository access.
- Missing binding never falls back to subject, caller agent ID, email, or legacy IDs.
- Typed not-found/disabled/revoked/expired/not-effective/conflict/integrity/unavailable outcomes map to the correct fail-closed API semantics.
- Caller-supplied agent hints are optional; matching hints do not bypass lookup and mismatches are forbidden.
- Every supplied request-level or action-level `agent_id` hint is checked against the authoritative binding-resolved `agent_id` inside the decision unit of work, before policy evaluation, approval consumption, decision-evidence construction, or ledger append. A mismatch returns 403 and aborts without a persisted `ALLOW` or decision-evidence append. The handler must never validate the hint after `EvaluateAndCommit` has completed.
- No ordinary agent path can acquire `sys_admin`.

### PostgreSQL integration and concurrency tests

Use ephemeral PostgreSQL, independent connections, and separate processes where practical:

1. Concurrent creation of the same active canonical principal: exactly one succeeds.
2. Concurrent creation for the same active `agent_id` under different principals: exactly one succeeds.
3. Rebind/replacement preserves old immutable identity and lifecycle evidence; the event contains the exact prior binding ID/revision and resulting binding ID/revision, with no partial prior pair.
4. PostgreSQL constraints reject missing resulting lineage, partial prior lineage, and invalid prior/resulting pairs; a valid rebind event resolves the old binding to the new binding identity and revision.
5. Rebind state change, new binding row, prior-binding deactivation, lineage event, and authoritative ledger evidence commit atomically. Injected failure at each write/append boundary must roll back all effects; no half-rebind or orphan lineage event is visible.
6. Concurrent lifecycle revisions use row lock plus expected revision/CAS; stale writers conflict.
5. Revocation racing with authorization proves the documented commit order and linearization semantics.
6. For each caller-supplied agent hint (request-level and action-level), exact matches proceed using only the repository-resolved identity; mismatches return 403 before policy evaluation and leave no persisted `ALLOW`, approval consumption, decision evidence, or ledger append. Test both hints independently and together, including a mismatched hint paired with an otherwise-ALLOW policy input.
7. A decision never returns usable `ALLOW` if binding, membership, grant, policy, evidence, or commit fails.
7. Decision evidence and ledger head/event commit atomically; rollback leaves neither a visible event nor a usable allow.
8. Hash-chain verification succeeds after concurrent appends and restart; no fork, gap, or duplicate event identity.
9. Evidence reference must identify the exact immutable revision; digest mismatch, missing object, unsupported schema, malformed canonical JSON, or revision mismatch yields integrity failure / `INDETERMINATE`.
10. Exact idempotent replay returns original decision/evidence without re-consuming approval; conflicting replay fails.
11. Serialization/deadlock retry restarts from authoritative reads; retry exhaustion returns `INDETERMINATE`.
12. Role tests prove runtime cannot DDL, administer roles, mutate/delete lifecycle evidence, or access unrelated schemas.
13. Cross-tenant membership absence, stale snapshot, revocation, organization/workspace mismatch remain independently denied.
14. Runtime startup/readiness fails closed when the required binding schema/version or trusted evidence dependency is unavailable.
15. External membership-authority race tests exercise both serial orders: (a) revocation commits before reservation acquisition and the decision is denied; (b) reservation is acquired before revocation, revocation remains pending, decision evidence commits (or conclusively aborts), and only then can revocation complete. Tests also cover stale/missing/expired/mismatched fence tokens, generation regression, unhealthy invalidation, process restart, unknown database commit outcome, and proof that no late decision can commit after reservation expiry/revocation confirmation.
16. DCO and all required CI checks pass on the exact PR head SHA.

### Provisioning governance tests (separate future scope)

If lifecycle write APIs are later proposed, tests must additionally reject self-provisioning, initiator self-verification, initiator self-approval, verifier-as-approver, principal aliases/multiple credentials controlled by one principal, missing durable approval evidence, and activation before independent approval. The three distinct authenticated administrative principals required for initial provisioning remain mandatory.

## 10. Ratified owner decisions — 2027-01-02

All nine Gate B design decisions below were explicitly ratified by the owner on 2027-01-02 (WIB). They are resolved design decisions, not implementation authorization.

1. **Audience representation:** persist `audience` as one canonical string exactly matching the validated trusted token profile audience and the audience component used by `CanonicalPrincipal.BindingID()`. Multi-audience tokens remain rejected by the current validator. The six-part canonical key is unchanged.
2. **Binding history:** use immutable revision records and a separate current-state projection. Every lifecycle transition creates a new revision. Update the projection atomically with the lifecycle event and related evidence. Never update or delete revision history.
3. **Isolation and lock order:** use PostgreSQL `SERIALIZABLE` for cross-authority decision transactions. Deterministic lock order: binding, membership, grant, active policy, approval/idempotency, ledger head. Use bounded serialization retries, expected-version CAS, and fencing generation. Do not hold a transaction during adapter dispatch or runtime execution.
4. **Ledger append:** expose append only through a transaction-bound append interface inside the active decision transaction. Binding changes, lifecycle event, projection, evidence, and ledger append share the required atomic transaction. Ledger implementation owns hash-chain calculation and verification; lock ledger head before append. Callers cannot directly write ledger tables or alter hashes/sequences.
5. **Evidence integrity:** evidence is immutable and tied to exact `binding_id` and revision. Canonicalize payloads using RFC 8785; calculate and store SHA-256 over the canonical payload; verify digest before use. Application paths cannot overwrite/delete evidence. References identify exact revisions.
6. **Idempotency:** unique scope is `tenant + issuer + subject + key`, aligned with WP2. Bind key to canonical request hash; different payload under the same scoped key is conflict. Identical retries return the stored decision result. Retention follows an explicit, auditable policy-defined audit-retention period, not cache TTL alone.
7. **Binding expiry:** explicit expiry is required by default. Renewal creates a new immutable revision. Non-expiring bindings are permitted only as explicit policy-authorized exceptions with auditable evidence.
8. **Database privileges:** separate read-only binding access from decision-transaction access. Read role receives only required read privileges; decision role executes only approved transaction functions. No DDL, schema ownership, superuser, or `BYPASSRLS`; no direct lifecycle write grants. Lifecycle changes use the controlled transaction interface.
9. **Migration compatibility:** every migration has a unique version and immutable checksum. Applied migrations cannot be edited; changes require a new migration. Startup/deployment gates verify version, checksum, and schema compatibility before activation. Mismatch or incompatibility fails closed. Rollback uses a compatible application version and never deletes revision history or evidence.

No implementation should begin solely on the basis of these ratifications. A separate bounded implementation authorization remains mandatory.

## 11. Acceptance and exclusions

This proposal is ready for owner/security/schema review only. It is not an authorization to:

- write or execute SQL/DDL/DML against any live database;
- inspect staging/production schemas, credentials, grants, or data;
- create roles, grants, or principal-agent bindings;
- map or backfill legacy identities;
- add lifecycle write endpoints or administrative scopes;
- change runtime behavior, activate routes, deploy, or cut over;
- change Agent Platform, Operations, or Intelligence repositories.

**Ratified disposition:** This document records the owner-ratified Gate B design baseline and all nine resolved Section 10 decisions. The design is ready for consistency/security/schema review. Implementation, database changes, migration, grants, provisioning, activation, deployment, and cutover remain unauthorized and require a separately bounded owner authorization and separate implementation PR.
