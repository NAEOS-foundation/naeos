# Control Plane Administrative Binding Lifecycle and Reconciliation Authorization Contract

**Status:** PROPOSED — NOT RATIFIED  
**Scope:** Repository contract and verification requirements only  
**Depends on:** Principal-agent binding resolver introduced by PR #927  
**Environment:** Staging-first design; production separately gated

## 1. Purpose and security boundary

This document defines two privileged operations not closed by the read-only principal-agent binding resolver:

1. Provisioning, disabling, and revoking issuer-qualified principal-to-agent bindings.
2. Authorizing and attributing execution reconciliation by a privileged operator.

The decision model remains: identity provider authenticates; policy evaluates authority; a trusted service executes; database constraints/functions enforce the final mutation boundary; observation records durable evidence. A proposal or accepted request is not proof of execution.

A verified JWT, client_id, agent binding, caller-supplied actor string, or provider scope alone is not sufficient authority.

This contract does not authorize a shared-database migration, credential creation, grant change, deployment, or production rollout.

## 2. Trust domains and identities

### 2.1 Principal identity

Every external actor is represented by the tuple:

**(issuer, principal_kind, subject_id, client_id)**

The tuple is derived from a verified token under an explicitly selected token profile. Preserve iss, sub, and client_id independently. Never substitute client_id for sub, infer human-versus-machine identity from client_id presence, or treat an empty client ID as a wildcard.

The token profile defines expected principal kind and required claims. Unsupported or ambiguous profiles fail closed.

**Current implementation boundary:** PR #927 currently persists and resolves only `(issuer, subject_id, client_id)`. It does not persist or resolve `principal_kind`; the four-part tuple above is the target contract, not a statement that the current binding schema already implements it. A future token-profile registry must derive `principal_kind` from an explicit trusted issuer/audience profile. It must never infer the kind from whether `client_id` is present.

### 2.2 Separate authority registries

These authorities are distinct:

- **Agent binding:** maps a principal tuple to an agent identity for agent-scoped authorization.
- **Binding-administration authority:** permits a principal to manage binding lifecycle within an explicitly bounded scope.
- **Reconciliation authority:** permits a principal to reconcile eligible executions and attributes the action to that operator.

An agent binding does not grant binding-administration or reconciliation authority. Reconciliation scope alone is not a persisted NAEOS operator-role binding.

### 2.3 Trusted workload identities

Ordinary agent runtime remains read-only for binding lifecycle records. It must not receive INSERT, UPDATE, or DELETE privileges on binding or administrative audit records.

A separately authenticated administrative workload performs binding lifecycle operations. A separately authenticated reconciliation workload/operator path performs reconciliation. Use distinct credentials and least-privilege roles; do not share credentials with ordinary runtime.

If the deployment cannot establish a trustworthy identity boundary between workloads, the operation remains unavailable. Caller-controlled session variables, headers, or request fields are not authenticated workload identity.

## 3. Binding lifecycle contract

### 3.1 Allowed transitions

- absent → active: create a new binding.
- active → disabled: temporarily suspend resolution.
- active → revoked: permanently revoke.
- disabled → active: re-enable only through a new authorized action with a recorded reason.
- disabled → revoked: permanently revoke.

Revoked is terminal. Re-creating an equivalent mapping creates a new binding identity and audit event; it never rewrites the revoked record.

Every mutation uses compare-and-set against expected current status/version. Reject stale updates, duplicate active mappings, ambiguous matches, expired validity windows, and invalid transitions.

### 3.2 Create requirements

A create request includes exact issuer, principal kind, subject ID, client ID, target agent ID, validity start/optional expiry, reason/change reference, idempotency key, authenticated administrator principal, and administrative authorization evidence.

Validate canonical forms, required fields, allowed issuer/token profile, validity interval, uniqueness, and administrator scope. Reject self-service elevation and any request granting authority to the administrator itself unless a separately ratified break-glass procedure explicitly permits it.

The target must be within the administrator's assigned scope. Authentication alone never permits arbitrary agent mapping.

### 3.3 Disable and revoke requirements

Disable/revoke requires binding ID, expected version/status, reason, idempotency key, and authenticated administrator identity. Reject stale state, unknown IDs, repeated terminal transitions, and out-of-scope operations.

Revocation takes effect at the authoritative commit point. Cache invalidation and resolver behavior must be specified and tested so cached active state cannot remain usable beyond a documented propagation bound. If cache coherence cannot be proven, do not cache authorization-bearing binding state.

### 3.4 Atomic audit evidence

Each successful lifecycle mutation and its audit event commit atomically. Audit evidence captures at minimum:

- event ID and monotonic sequence or equivalent ordering evidence;
- binding ID and lifecycle transition;
- canonical administrator issuer/principal kind/subject/client ID;
- prior and resulting status/version;
- reason, change reference, idempotency key;
- server timestamp and request correlation ID;
- policy/authorization decision reference and schema version.

Do not report success unless state transition and audit event both commit. If commit outcome is unknown, return explicit UNKNOWN and reconcile by authoritative idempotency/audit lookup; never blindly retry.

Audit records are append-only. Ordinary runtime and administrative application roles cannot update or delete them. Define retention, export, and tamper-evidence requirements before production.

## 4. Administrative authorization

The administrative endpoint must:

1. Validate signature, issuer, audience, expiry, not-before, and explicit token profile.
2. Resolve canonical issuer-qualified administrator identity.
3. Resolve active administrative authority scoped to operation and target.
4. Check a dedicated capability such as naeos:control-plane:bindings:write. Provider scope is necessary but not sufficient without persisted NAEOS authority mapping.
5. Reject missing, disabled, expired, ambiguous, or out-of-scope authority.
6. Canonicalize and validate the requested transition.
7. Revalidate authorization at the final mutation boundary.
8. Execute mutation and append audit event atomically.
9. Return a receipt with operation ID, binding ID, resulting version/status, audit event ID, and commit outcome.

The request body cannot supply effective administrator identity; derive it only from verified authentication and trusted authority resolution.

First-administrator provisioning is a bootstrap problem. Do not solve it with an unauthenticated public endpoint, default account, or self-grant. Before implementation, define an out-of-band bootstrap ceremony with named accountable owners, dual control, credential custody, expiry, and verifiable audit receipt. Until then, no administrative writer is enabled.

## 5. Reconciliation authorization and attribution

Reconciliation is a separate privileged operation, not an extension of an agent binding.

**Current runtime state:** PR #927 deliberately returns `503 Service Unavailable` from the production reconciliation route until a persisted operator-authority resolver and canonical operator attribution are implemented. Do not re-enable the route based only on JWT scope, verified evidence, or `sub`.

Before reconciliation, verify:

- signed token and explicit operator token profile;
- canonical issuer-qualified operator identity;
- provider scope naeos:execution:reconcile;
- active persisted reconciliation authority for that exact operator tuple;
- status, validity interval, allowed environment, and execution/tenant scope;
- execution is eligible and not already terminal;
- authoritative evidence independently verifies the proposed outcome.

The ledger records canonical issuer-qualified operator identity, including principal kind and client ID where applicable, not a bare sub. The request body cannot override attribution.

Reconciliation authority is separate from agent bindings and binding-administration authority. It supports disable/revoke, expiry, bounded scope, and append-only administrative audit.

Preserve atomicity: authoritative evidence validation, eligibility check, state transition, and durable reconciliation event must be bound to the repository's controlled transaction/function boundary. Provider scope or successful evidence lookup alone does not authorize a state transition.

If identity, operator authority, evidence, execution state, or durable commit cannot be established, fail closed. Ambiguous commit is UNKNOWN and requires authoritative reconciliation; never automatically retry a potentially committed operation.

## 6. Database and privilege design constraints

The eventual implementation may use narrowly scoped database functions or an isolated trusted writer service, but must satisfy all of the following:

- Ordinary runtime has no direct INSERT/UPDATE/DELETE on binding, administrator-authority, reconciliation-authority, or audit tables.
- Administrative and reconciliation roles are separate from ordinary runtime and from each other unless a reviewed operational requirement proves otherwise.
- Application roles cannot own privileged functions, create roles, bypass RLS, or alter schemas.
- SECURITY DEFINER functions use a dedicated NOLOGIN, NOINHERIT, non-superuser, non-BYPASSRLS owner; fixed safe search_path; schema-qualified references; strict input validation; explicit EXECUTE ACL; and catalog assertions.
- SECURITY DEFINER is not proof of caller authorization. Authorization evidence must come from a trusted boundary the caller cannot forge.
- No caller-settable GUC, arbitrary session variable, untrusted JWT claim, or user-controlled request field is authenticated database identity.
- Audit append and state mutation are atomic; audit update/delete is denied.
- Uniqueness and concurrency invariants are enforced by database constraints/locking, not application checks alone.
- RLS supplements grants; permissive policies are not authorization boundaries.

This document specifies no executable SQL or migration. Any schema/function/role design requires a separate implementation PR with disposable PostgreSQL tests and explicit review.

## 7. Required verification matrix

Tests run only against disposable PostgreSQL instances with distinct admin/migrator, ordinary runtime, binding-administration, and reconciliation credentials. Shared Supabase staging and production are not test fixtures.

| Area | Positive case | Negative case / invariant |
|---|---|---|
| Identity | exact issuer + profile + subject + client tuple resolves | wrong issuer/subject/client/profile, missing claim, ambiguous tuple denied |
| Binding create | authorized admin creates within scope | no admin, expired/disabled admin, self-grant, out-of-scope target, duplicate active tuple denied |
| Lifecycle | valid disable/revoke and permitted re-enable | stale version, invalid transition, revoked reactivation, duplicate/replay denied |
| Audit | successful mutation has exactly one committed event | mutation cannot commit without audit; audit update/delete denied |
| Runtime isolation | runtime resolves through approved read path | runtime direct INSERT/UPDATE/DELETE denied; zero side effects confirmed |
| Admin isolation | admin mutates only approved binding lifecycle | admin cannot mutate policy/grant/approval/ledger or reconciliation authority without separate grant |
| Reconciliation | authorized operator reconciles eligible execution with verified evidence | missing scope/mapping, disabled/expired mapping, wrong environment, invalid evidence, terminal execution denied |
| Attribution | ledger stores canonical issuer-qualified operator | caller actor ignored/rejected; bare-sub attribution insufficient |
| Concurrency | concurrent transitions serialize to one valid state | stale CAS/replay cannot create duplicate transitions or audit events |
| Unknown outcome | authoritative lookup resolves committed/not-committed outcome | no blind retry after timeout/connection loss |
| Bootstrap | out-of-band bootstrap yields auditable first admin | unauthenticated endpoint/default admin/self-grant impossible |

For every denied request, assert expected denial and zero state/audit side effects. An unexecuted or skipped security test is BLOCKED, not PASS.

## 8. Implementation sequence and release gates

1. Ratify this contract and name accountable owners for bootstrap, binding administration, reconciliation operations, and audit retention.
2. Specify administrative/reconciliation authority schemas and exact principal/token profiles.
3. Implement isolated repositories/functions and trusted service boundaries in a separate code PR; no shared DB migration.
4. Add disposable PostgreSQL role/privilege tests and the verification matrix.
5. Prove runtime cannot mutate administrative/audit records and every denial has zero side effects.
6. Prove reconciliation authorization and canonical attribution end-to-end while preserving UNKNOWN/reconciliation semantics.
7. Review threat model, migration/rollback, break-glass operations, monitoring, and audit export.
8. Obtain explicit staging approval before applying any migration to shared staging.
9. Keep production blocked until separate production ADR, credentials/roles, backup/restore plan, independent security review, and explicit production authorization are approved.

## 9. Explicit non-goals and unresolved decisions

This contract does not implement endpoints, schemas, migrations, roles, credentials, or deployments. It does not close the six direct-DML privilege findings from the runtime denial harness; make the in-memory approval store durable or authenticate approval actors; prove row-level isolation for runtime table-level SELECT on principal bindings; or prove persisted operator-role authorization in the current reconciliation handler.

Open decisions requiring named owners and ratification:

- administrator and reconciliation authority owners and scope model;
- out-of-band first-admin bootstrap and dual-control process;
- human/service token profiles and canonical principal-kind registry;
- audit retention, export, tamper evidence, and incident response;
- revocation propagation bound and cache policy;
- whether administrative and reconciliation services use separate database projects or independently isolated roles/functions.

Until these decisions and tests are complete, binding lifecycle writes and production reconciliation remain disabled.
