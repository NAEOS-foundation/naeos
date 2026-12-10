# Control Plane Mutation Authorization Contract

**Status:** PROPOSED — design gate only; not ratified and not executable.
**Scope:** Policy publication/activation, grant creation/revocation, approval issue/decision, and the existing atomic execution-claim boundary.
**Safety:** This document authorizes no database, role, grant, RLS, credential, deployment, staging, or production change.

## 1. Decision summary

The current repository proves useful state-transition logic, but it does not yet prove an authenticated actor at the durable mutation boundary. Do not replace direct table DML with SECURITY DEFINER functions until the caller identity and authorization contract is established and tested.

The database must not infer a human identity from a caller-supplied `approver`, `actor_id`, `reconciler_id`, or freely settable session variable. A SECURITY DEFINER function that accepts arbitrary actor strings and trusts them would preserve the privilege escalation behind a narrower SQL API.

## 2. Source evidence

Reviewed on `main` at baseline commit `52618329eb1d7ee0efe75d26f89456945c04d2a4`; subsequent main advancement through `b47ffab098296dfd753e1d7ec99824ef32cddd0f` contains the unrelated WP1-B reducer reliability change.

- `internal/controlplane/gateway.go`
- `internal/controlplane/approval.go`
- `internal/controlplane/postgres_repositories.go`
- `internal/controlplane/repository.go`
- `docs/architecture/REMOTE-EXECUTION-WP1D-SOURCE-AUDIT-GAP-REGISTER.md`
- `supabase/migrations/20261111000100_production_control_plane.sql`
- `supabase/migrations/20261201000100_control_plane_function_owner.sql`
- `supabase/migrations/20261122000100_atomic_execution_reconciliation.sql`

### 2.1 Approval actor is not established at the gateway API

- `DecisionGateway.RequestApproval(result, approver, expiresAt)` accepts an approver string supplied by its caller.
- `DecisionGateway.Approve(approvalID, reason, artifactHash, now)` and `Reject(approvalID, reason, now)` accept no principal or authorization context.
- `ApprovalStore.Approve` and `Reject` perform lifecycle, expiry and artifact checks, but do not establish who invoked the operation or enforce actor/approver separation.
- `PostgresApprovalRepository.Create` persists the approver label; `Transition` performs compare-and-set and expiry checks but has no actor parameter.
- The PostgreSQL repository interface therefore cannot prove that the current caller is the recorded approver.

### 2.2 Production persistence and demo gateway are not interchangeable

The P2 runtime integration contract states that `DecisionGateway` currently depends on in-memory `*Ledger` and `*ApprovalStore`, while PostgreSQL ledger methods have context-aware signatures and separate atomic claim/reconciliation operations. The current gateway's in-memory approval consumption must not be treated as proof that durable PostgreSQL approval consumption is wired end-to-end.

### 2.3 Existing atomic execution claim is a protected invariant

`AtomicExecutionClaimRepository.ClaimExecution` is documented to commit approval consumption and the durable `EXECUTION_STARTED` event in one database transaction. Preserve that transaction boundary, policy/grant row locks, single-use semantics, and rollback behavior. Do not split approval consumption from execution intent.

### 2.4 Existing SECURITY DEFINER ownership is a pattern, not blanket authorization

PR #921 pins ledger functions to a dedicated NOLOGIN, NOINHERIT, NOBYPASSRLS owner with restricted table privileges. New mutation functions must follow equivalent ownership, fixed search_path, explicit EXECUTE ACLs, input validation, and catalog tests. The owner role must never be granted to runtime.

## 3. Required trust model before function design

The implementation must select and document one of these models for each mutation:

1. **Trusted service authorization:** an authenticated API/service verifies the principal, tenant, role/capability, actor/approver separation and policy before invoking a narrowly scoped database function. The function accepts a structured, validated authorization context for audit attribution, but that context is not independently cryptographic proof against a compromised service credential. The service boundary is explicitly part of the trusted computing base.
2. **Database-verifiable principal:** the database independently verifies a signed, audience-bound, short-lived authorization assertion or derives identity from a distinct authenticated database principal. Signature/key rotation, issuer, audience, expiry, replay, revocation and claim canonicalization must be specified and tested before use.

Do not treat arbitrary `SET app.actor_id`, user-settable GUC values, function arguments, or the stored `approver` column as authentication evidence. Do not claim that a shared runtime DB login can distinguish end users unless an independently verified mechanism establishes that distinction.

For every mutation record, define: authenticated issuer and subject, actor type, tenant/scope, requested operation, target resource, authorization decision/policy version, correlation/idempotency key, timestamp, and durable outcome evidence. Reject missing, malformed, expired, wrong-audience, replayed, or unsupported-version context.

## 4. Proposed narrow operation contracts

These are interface requirements, not SQL signatures or authorization to implement functions yet.

| Operation | Required state invariants | Required authorization evidence |
|---|---|---|
| Publish/activate policy | Immutable snapshot; canonical payload equality for an existing version; monotonic active version; per-policy serialization; atomic snapshot + active pointer | Policy-administrator capability scoped to policy/tenant; explicit version and payload digest |
| Create grant | Valid active policy/version; no agent privilege escalation; one active grant per agent under concurrency; expiry and capability validation | Grant-issuer capability scoped to agent/tenant/policy; separation from target agent identity |
| Revoke grant | Lock current row; only valid active-to-revoked transition; preserve reason/time/payload consistency; serialize against execution claim | Revoker capability and resource scope; actor attribution; explicit reason |
| Issue approval | Decision exists and is pending; bind decision, agent, capability, policy version and artifact hash; expiry valid; idempotent creation semantics | Requester identity plus approver identity/eligibility; requester/approver separation |
| Approve/reject | Compare-and-set from pending; expiry and artifact binding; only one terminal decision; immutable actor/reason evidence | Authenticated approver subject; approver authorized for scope; cannot self-approve |
| Consume approval | Single-use CAS; bind to canonical execution intent; expiry; atomic with `EXECUTION_STARTED` | Runtime execution authorization; must remain inside `ClaimExecution` transaction |

No generic "mutate arbitrary row" function. Each operation must be explicit, least-privilege and auditable.

## 5. Required verification before revoking direct DML

Run only against disposable PostgreSQL 17.6 with separate admin/migrator and runtime credentials.

- **Positive paths:** each authorized operation succeeds via its narrow API/function while runtime has no direct table mutation privilege.
- **Principal tests:** missing identity, spoofed actor argument, self-approval, unauthorized approver, wrong tenant/scope, wrong issuer/audience, expired/replayed assertion, revoked principal and unsupported claim version are denied.
- **State tests:** immutable policy snapshots; monotonic activation; grant uniqueness under concurrent create; revoke versus claim serialization; approval expiry and artifact binding; one consume winner.
- **Atomicity tests:** forced error after approval update but before ledger append rolls back both; no side effect is invoked if intent cannot be committed; duplicate claim is rejected.
- **Zero-side-effect tests:** after every denied or injected-failure operation, compare seeded rows, active pointers, grant payloads, approval state, ledger head, event count and hash.
- **Catalog tests:** function owner, role flags/memberships, fixed search_path, EXECUTE ACL, table ACL, RLS policy and trigger state are asserted by the disposable admin connection.
- **Runtime identity tests:** all positive repository lifecycle and atomic claim tests use the actual least-privilege runtime login, never the migration/admin URL.

A test path that cannot be exercised is **BLOCKED**, not PASS. If a tool body or state mutation occurs when policy requires denial, the test is **FAIL**.

## 6. Implementation sequence

1. Trace every production HTTP/service call site from token validation to policy, grant and approval mutations. Identify issuer, subject, tenant, role/capability and actor/approver separation.
2. Define the trusted computing base and choose one principal trust model per operation.
3. Add typed service interfaces that require an immutable verified-principal context; remove caller-controlled identity strings from authorization decisions.
4. Build narrow SQL operations and owner/ACL design only after steps 1–3 are reviewed.
5. Add disposable PostgreSQL positive, negative, concurrency, rollback and catalog tests.
6. Verify the complete service-to-database call path under runtime credentials.
7. In a separate reviewed migration, incrementally revoke direct runtime DML only after all positive paths pass.
8. Keep shared staging and production untouched until a separate explicit authorization and rollout plan.

## 7. Current disposition

- Direct DML privilege gap: **CONFIRMED** by migration and CI probes.
- Gateway approval methods carrying verified principal: **NOT PRESENT in reviewed API**.
- Durable PostgreSQL approval path integrated end-to-end with production gateway: **NOT PROVEN**.
- Authenticated production call-site/principal propagation audit: **BLOCKED / NEXT REQUIRED WORK**.
- Replacement mutation functions: **NOT IMPLEMENTED**.
- Direct DML revocation: **NOT AUTHORIZED**.
- Shared staging/production verification: **NOT RUN; NOT AUTHORIZED**.

This proposal is documentation-only. It contains no executable SQL and changes no database, role, grant, RLS policy, credential, service, or deployment.
