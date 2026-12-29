# Control Plane Privilege and SECURITY DEFINER Audit (Source Review)

**Review basis:** `main` source fetched on 2026-12-01; review is source-only, not executed.
**Scope:** migrations `20261111000100_production_control_plane.sql`, `20261111000200_control_plane_ledger_head_reader.sql`, `internal/controlplane/postgres_ledger_repository.go`, and `.github/workflows/control-plane-postgres-integration.yml`.
**Status:** Partial audit. Findings are not a substitute for PostgreSQL runtime privilege tests.

## Executive result

The migrations correctly establish a NOLOGIN runtime group with non-superuser, non-creator and NOBYPASSRLS attributes, revoke broad privileges from Supabase roles, make policy snapshots immutable via trigger, and keep ledger-event mutation behind append functions. However, the runtime group has direct write authority over policy-version insertion, active policy selection, grants, and approvals. This combines runtime execution with policy/grant administration and is a high-priority least-privilege concern.

## Findings

### F-CP-PRIV-01 — Runtime role can author policy snapshots and select active policy (High; design concern)

The runtime group receives `INSERT` on `policy_versions` and `INSERT, UPDATE` on `active_policies`. RLS policies explicitly allow those operations. The immutable trigger prevents update/delete of existing policy snapshots but does not prevent inserting new versions or activating a different version. Source review therefore shows runtime can create policy content and change the authoritative active pointer.

**Risk:** compromised runtime credentials or an application-path defect may alter authorization policy or activate an attacker-controlled version. This is separation-of-duties failure.

**Recommendation:** split policy authoring/activation into a separately authenticated control-plane administration role or narrowly reviewed privileged API; runtime should be SELECT-only for policy data. Add tests asserting runtime INSERT/UPDATE/DELETE denial and administration path positive controls. Do not modify existing migration history in this audit PR.

### F-CP-PRIV-02 — Runtime role can mutate grants and approval records (High; design concern)

Runtime group receives SELECT/INSERT/UPDATE for `grants` and `approvals`, with FOR ALL RLS policies. Approval consumption is needed for execution-claim atomicity, but this permission set is broader than a narrowly scoped consume/revoke/update capability.

**Risk:** runtime can potentially mint, modify, revoke, or alter approval state outside intended atomic claim flows. Grant lifecycle mutations may bypass the intended authorization/administrative boundary.

**Recommendation:** consider separate authoring/admin roles plus narrow SECURITY DEFINER functions for grant creation/revocation and approval state transitions (consume only under exact binding checks). Validate function ownership, fixed search_path, schema qualification, EXECUTE grants, and audit event linkage. Positive/negative privilege tests must prove restrictions.

### F-CP-PRIV-03 — SECURITY DEFINER trust boundary requires owner and EXECUTE verification (Medium; evidence gap)

Migration defines `append_ledger_event` and `read_ledger_head` as SECURITY DEFINER with `SET search_path = pg_catalog` and schema-qualified table references. Public and Supabase role EXECUTE privileges are revoked; runtime is explicitly granted EXECUTE. These are good controls.

The migrations do not explicitly assign ownership to a dedicated non-login, least-privileged function owner. Ownership therefore depends on migration execution role. The source CI applies migrations as postgres, making the test environment's owner potentially superuser. Source does not prove production/staging ownership configuration or function-owner privilege constraints.

**Recommendation:** define an explicit dedicated NOLOGIN function-owner role with only required table privileges; set function ownership and test owner attributes/privileges. In test, assert PUBLIC/anon/authenticated/service_role cannot execute and runtime can only execute approved functions.

### F-CP-PRIV-04 — RLS does not establish operation-specific least privilege (High; design concern)

Policies grant runtime SELECT/INSERT on policy versions, FOR ALL on active policies/grants/approvals, and SELECT-only on ledger events. Table grants also provide INSERT/UPDATE. RLS is permissive and mirrors broad grants; it does not narrow the runtime role to domain-specific lifecycle transitions.

**Recommendation:** align grants and RLS to separate operational and administrative roles, then test each table operation from the actual runtime login (not superuser/admin connection). Include negative tests for direct policy activation, grant mutation, approval approval/rejection, event writes, and ledger-head reads.

### F-CP-PRIV-05 — CI DB target safety guard and network egress isolation are not evidenced (Medium; test gap)

Workflow provisions a disposable PostgreSQL 17.6 service and separate database. Tests use explicit `NAEOS_CONTROLPLANE_TEST_DATABASE_URL` and admin URL. Workflow source does not show a host/database safety guard rejecting non-local or non-ephemeral targets, nor explicit network egress-deny controls.

**Recommendation:** test harness should validate the target host, database name, and ephemeral CI context before any migration or destructive test setup. Synthetic-only data and outbound-deny-by-default should be explicit/verified. Never use fallback `DATABASE_URL`, `DIRECT_URL`, or Supabase credentials.

### F-CP-PRIV-06 — Integration workflow selection is narrow (Medium; test coverage gap)

Workflow runs exactly:
`TestPostgresLedgerIntegrationConcurrentAppendAndReload` and `TestPostgresRepositoriesIntegrationLifecycleAndSingleUse`.

The repository implementation also contains reconciliation logic, but this workflow selection does not demonstrate execution of reconciliation tests or the broader privilege matrix. Workflow run success must not be interpreted as proof of those paths.

**Recommendation:** add targeted integration test names and CI selection for reconciliation idempotency/races, privilege restrictions, fault/commit ambiguity, and integrity failure; record actual run evidence by SHA.

## Controls observed

- Runtime group is NOLOGIN, non-superuser, NOCREATEDB, NOCREATEROLE, NOBYPASSRLS.
- Schema privileges revoked from PUBLIC, anon, authenticated, service_role; runtime receives USAGE.
- Ledger events: runtime SELECT-only; immutable trigger blocks UPDATE/DELETE.
- Append and head-read SECURITY DEFINER functions set search_path to pg_catalog and qualify schema references.
- Explicit function EXECUTE granted to runtime; broad EXECUTE revoked from PUBLIC and Supabase roles.
- CI creates ephemeral PostgreSQL service/database and distinct runtime login/group membership.

## Proposed role boundary (not implemented)

| Role | Responsibilities | Direct access |
|---|---|---|
| Runtime login/group | Read policy/grant/approval; execute guarded lifecycle | SELECT-only policy; narrowly scoped consume/claim/reconcile functions; no direct policy/grant authoring |
| Policy administrator | Create immutable policy versions and activation pointer | Explicit policy INSERT/activation only; separately authenticated/audited |
| Grant administrator | Create/revoke/update grants | Narrow lifecycle functions or scoped DML; audited |
| Function owner | Own SECURITY DEFINER functions | NOLOGIN, non-superuser; only required table/function privileges |
| Migrator | Schema DDL | Separate identity, absent from runtime |

This role matrix is a proposal for follow-up WP1 implementation, not a ratified change or migration instruction.

## Required tests before implementation acceptance

1. Runtime cannot INSERT policy versions or change active policy pointer.
2. Runtime cannot create/update/revoke grants except through approved narrowly scoped API; unauthorized direct DML denied.
3. Runtime cannot approve/reject/alter approval artifacts; exact single-use consume operation succeeds under binding checks only.
4. Runtime cannot INSERT/UPDATE/DELETE ledger events or read/update ledger head directly.
5. PUBLIC, anon, authenticated, service_role cannot EXECUTE privileged functions.
6. Function owner is explicit NOLOGIN and non-superuser; function search_path fixed; no unexpected owner privileges.
7. RLS and grants tested using runtime login, not admin/superuser.
8. CI guard rejects non-disposable database target and avoids production/staging credentials.
9. Reconciliation and crash/commit-ambiguity scenarios are explicitly selected and observed in CI.
10. No side effects occur on denied authorization; UNKNOWN remains non-retryable without authoritative reconciliation.

## Disposition

Keep PR #914 draft and docs-only. Findings should be addressed in a separately scoped WP1 implementation PR with isolated PostgreSQL tests, security review, and CI evidence. No migration, staging, production, deployment, or dispatch action was performed by this audit.
