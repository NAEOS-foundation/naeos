# WP1 Security Boundary and PostgreSQL Test Matrix

**Status:** Proposed implementation design; not authorization to change deployed databases.
**Scope:** Remote Execution Protocol WP1, isolated disposable PostgreSQL only.
**Related:** PR #914 (architecture/protocol documentation), `REMOTE-EXECUTION-PRIVILEGE-AUDIT.md`.
**Decision:** Runtime credentials must not author policy, administer grants, or arbitrarily mutate approvals. All transitions that need privileged writes must be narrow, binding-checked operations.

## 1. Objective and guardrails

WP1 proves a durable, tenant/principal-scoped invocation ledger and its privilege boundary before any external execution integration.

- Test data synthetic only; no real customer data, provider credentials, or external dispatch.
- CI database must be disposable and explicitly identified. Reject any host/database that cannot be positively proven ephemeral. No fallback to `DATABASE_URL`, `DIRECT_URL`, Supabase URLs, staging or production variables.
- Network egress deny by default for integration test jobs. Tests needing a dependency use explicit local service allowlist only.
- Migration/test setup must never run against shared staging or production.
- Denied authorization: no dispatch attempt and no effect-producing callback/body.
- UNKNOWN: do not automatically retry side effects. Reconcile from authoritative evidence first.
- Unsupported protocol/schema/canonicalization versions fail closed.

## 2. Proposed database roles

| Role | Login | Responsibilities | Direct privileges |
|---|---|---|---|
| `naeos_cp_runtime` | Yes (test login) | runtime repository operations | SELECT policy/grants; approved narrow function EXECUTE; no policy/grant authoring, no DDL |
| `naeos_cp_policy_admin` | Separate admin identity | immutable policy creation + activation | constrained policy INSERT and active pointer changes; no execution/dispatch |
| `naeos_cp_grant_admin` | Separate admin identity | grant creation/revocation/expiry/maintenance | grant lifecycle only through reviewed interface; no dispatch |
| `naeos_cp_fn_owner` | NOLOGIN | own SECURITY DEFINER functions | least-privileged, only required tables/functions; non-superuser, no BYPASSRLS |
| `naeos_cp_migrator` | Separate identity | schema migrations | DDL only during controlled migration; no runtime use |

Runtime must not be a member of policy-admin, grant-admin, migrator, or function-owner roles. Admin and migrator logins are not provided to agent/runtime services.

## 3. SECURITY DEFINER contract

Every privileged function must meet all conditions before being granted to runtime:

1. Explicit owner `naeos_cp_fn_owner`; owner NOLOGIN, non-superuser, NOCREATEROLE, NOCREATEDB, NOBYPASSRLS.
2. Fixed safe `search_path` (prefer `pg_catalog` only) and schema-qualified objects.
3. No dynamic SQL unless parameterized and reviewed; no unsafe identifiers from caller input.
4. EXECUTE revoked from PUBLIC, anon, authenticated, service_role, and other unapproved roles.
5. Runtime EXECUTE only for functions listed in approved function inventory.
6. Functions validate tenant, principal, resource/action, digest, state, expiry, idempotency, and concurrency at the database boundary; do not trust caller claims.
7. Function behavior/side effects are atomic with the ledger events and state transition where applicable.
8. Tests inspect owner and grants via catalog queries and exercise function behavior with runtime identity.

Function inventory to be approved (names illustrative until reconciled with source API):
- `create_invocation_intent`
- `claim_dispatch`
- `append_invocation_transition`
- `consume_exact_approval`
- `read_invocation_status_scoped`
- `mark_invocation_unknown`
- `reconcile_invocation`
- `append_ledger_event` (existing capability; audit owner and grant)
- `read_ledger_head` (existing capability; audit owner and grant)

Do not introduce a function merely to bypass the privilege model. Keep an inventory with signature, owner, allowed caller, input validation, atomicity, output, and failure behavior.

## 4. Privilege matrix (required negative and positive tests)

Legend: A=allowed; D=denied; F=allowed only through narrowly scoped function with binding checks; M=admin/migrator only.

| Operation | Runtime | Policy admin | Grant admin | Migrator |
|---|---:|---:|---:|---:|
| SELECT policy versions / active policy | A | A | A | A |
| INSERT policy version | D | A | D | M |
| UPDATE/DELETE policy version | D | D (immutable) | D | M only if approved migration |
| change active policy pointer | D | A | D | M |
| SELECT grants | A | A | A | A |
| create/revoke/update grant | D/F | D | A/F | M |
| SELECT approvals (scoped) | A | A | A | A |
| create/alter approval | D | D | D (unless separately defined) | M |
| exact approval consumption | F | D | D | M |
| direct ledger event INSERT/UPDATE/DELETE | D | D | D | M (maintenance only, tightly controlled) |
| ledger head read/write | D/F-read | D | D | M |
| invoke lifecycle repository functions | F | D | D | M |
| DDL | D | D | D | M |
| dispatch provider / external effects | D (outside WP1) | D | D | D (outside WP1) |

Function privileges should be more restrictive than this table if existing interfaces permit.

## 5. Test matrix

All cases run with the actual runtime login (not a superuser/admin connection) against isolated PostgreSQL 17.x. Each case records command, test name, database identity, commit SHA, workflow run, and outcome.

### Identity, roles, function ownership
- R-01: runtime role attributes: LOGIN for dedicated test login only; effective runtime group NOLOGIN, non-superuser, no CREATEDB/CREATEROLE/BYPASSRLS.
- R-02: runtime is not member of admin, migrator, or function-owner roles.
- R-03: SECURITY DEFINER function owner is exact dedicated NOLOGIN role; attributes are constrained.
- R-04: PUBLIC/anon/authenticated/service_role cannot EXECUTE privileged functions.
- R-05: runtime can EXECUTE only approved inventory functions; unlisted functions denied.
- R-06: every function has fixed search_path and schema-qualified objects; catalog inspection plus adversarial behavior test.

### Policy and grants
- P-01: runtime direct INSERT policy version denied.
- P-02: runtime direct active policy INSERT/UPDATE/DELETE denied.
- P-03: policy-admin can insert immutable version and activate valid version; cannot edit snapshot after insertion.
- P-04: runtime direct grant INSERT/UPDATE/DELETE denied.
- P-05: grant-admin can execute approved grant lifecycle; invalid tenant/principal/scope rejected.
- P-06: runtime policy/grant SELECT remains scoped and cannot read cross-tenant rows.

### Approval
- A-01: runtime cannot directly create, approve, reject, alter or revoke approval artifacts.
- A-02: exact approval consume function succeeds only for matching invocation digest, tenant, subject, action/resource, policy/grant version, expiry and single-use state.
- A-03: wrong digest/scope, expired, revoked, already consumed, or concurrent replay denied.
- A-04: approval consumption and invocation claim transaction atomic; rollback leaves both unconsumed/unclaimed.
- A-05: approval rows and decision evidence cannot be modified after immutable decision state unless defined state transition function authorizes it.

### Ledger/invocation atomicity and races
- L-01: concurrent identical scoped idempotency requests produce one canonical invocation.
- L-02: same key with different canonical digest returns conflict; no second intent.
- L-03: tenant or principal scope mismatch does not reveal another invocation; returns safe denial/not-found.
- L-04: dispatch claim is single winner and durable attempt recorded before boundary.
- L-05: state transitions use compare-and-swap; stale transition fails and event remains unchanged.
- L-06: event append and state update commit/rollback together.
- L-07: crash after claim/dispatch intent produces recoverable state; no unsafe retry.
- L-08: commit ambiguity is marked UNKNOWN; reconciliation required, not retry.
- L-09: reconciliation is idempotent, authoritative, provenance-bound, and resolves UNKNOWN only with sufficient evidence.
- L-10: concurrent reconciliation cannot produce contradictory terminal outcomes.
- L-11: event chain/head tampering or invalid digest is detected; verifier fails closed.
- L-12: restart/reload recovers durable state and event chain.
- L-13: unsupported event/protocol version rejected without mutation.
- L-14: fault injection at transaction boundaries proves rollback/no orphan event/no orphan attempt.

### Harness safety
- H-01: absent test DB URL fails before connection or migration.
- H-02: production-like hostname, Supabase host, or non-ephemeral database name is rejected.
- H-03: malformed URL/URL with unsupported schemes rejected.
- H-04: explicit allowlisted disposable CI service accepted.
- H-05: no fallback env variable is consulted.
- H-06: integration job has network egress blocked except required local DB service.
- H-07: no provider credentials, real customer fixtures, or dispatch adapter loaded.
- H-08: test setup and teardown can only operate on the verified ephemeral database.

## 6. Transaction semantics (target invariants)

- `CreateIntent`: tenant/principal scoped idempotency uniqueness plus canonical digest; insert intent and first event in same transaction.
- `ClaimDispatch`: state precondition, revalidation snapshot/digest, unique attempt and durable dispatch intent, plus event in one transaction. External effect occurs only after transaction commits, and outside WP1.
- `AppendTransition`: CAS state version + append event + update event head in one transaction.
- `ConsumeApproval`: exact digest/scope/expiry/revocation/single-use validation; consumption atomic with claim.
- `MarkUnknown`: durable UNKNOWN transition and event; no automatic dispatch retry.
- `Reconcile`: idempotent update from authoritative provider/executor evidence; record evidence provenance, timestamps, observation authority and digest linkage. WP1 uses synthetic evidence only.

Unique constraints and CAS must provide correctness; application-level locks or process memory are not sufficient as the source of truth.

## 7. CI execution requirements

1. Use explicit PostgreSQL service version and health checks.
2. Use distinct migration/admin and runtime login connections; no test runs as superuser.
3. Verify DB host/database identity before migrations and before destructive cleanup.
4. CI selection explicitly includes new test cases; no reliance on incidental test discovery.
5. Fail closed if guard cannot determine target safely.
6. Capture SQL privilege snapshots/catalog output in CI artifact (redacted of secrets).
7. Report separate test groups for role/privilege, atomicity/races, reconciliation, harness safety.
8. Never mark not-run tests PASS. Unexecuted acceptance tests are BLOCKED.
9. No staging/production secrets or DB URLs available to the workflow.

## 8. Implementation sequencing

WP1a — role/function inventory and schema design; review migration ownership and RLS.
WP1b — isolated test harness target guard and privilege catalog assertions.
WP1c — least-privilege role/function migration design, with no alteration of applied migration history; forward migration only after review.
WP1d — lifecycle transaction methods and tests for idempotency, CAS, crash/commit ambiguity.
WP1e — reconciliation tests, integrity verification, CI evidence.
WP1f — independent security review; staging gate remains separate.

Each implementation phase should be a separate PR or a tightly scoped series, with explicit migration rollback/forward-only policy and DCO. This design doc does not authorize applying migrations.

## 9. Acceptance and evidence

WP1 is not PASS until all required tests are actually executed on the current commit in disposable PostgreSQL and all relevant CI jobs are green. Source review, planned tests, or earlier workflow success is not runtime proof.

Evidence bundle must include:
- repository + commit SHA;
- workflow/run IDs and Postgres version;
- test names/commands and outcomes (PASS/FAIL/BLOCKED);
- privilege catalog snapshots and role membership;
- target-safety guard result;
- fault-injection and reconciliation evidence;
- independent verifier result.

## 10. Current disposition

This is a proposal to make the WP1 implementation path testable and explicit. No schema, role, credential, staging, production, deployment, or external dispatch change was made. Code implementation requires an executable repository workspace and isolated PostgreSQL test environment; remote source editing alone cannot provide trustworthy runtime verification.
