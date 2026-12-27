# WP1a — Control Plane Role & Function Inventory

**Status:** Source-review inventory; implementation authorization is not implied.  
**Date:** 2026-12-01  
**Scope:** Current main-branch control-plane PostgreSQL migration and CI integration workflow.

## 1. Source baseline inspected

- `.github/workflows/control-plane-postgres-integration.yml`
- `supabase/migrations/20261111000100_production_control_plane.sql`
- `supabase/migrations/20261111000200_control_plane_ledger_head_reader.sql`
- `internal/controlplane/postgres_ledger_repository.go`
- `internal/controlplane/postgres_ledger_test.go`
- `internal/controlplane/postgres_repositories_integration_test.go`

This document is a static source inventory. PostgreSQL catalog queries, Go tests, migrations, and runtime behavior were not executed from this environment.

## 2. Current roles / principals

| Principal | Current state in migration/workflow | Desired WP1 target |
|---|---|---|
| `naeos_control_plane_runtime` | NOLOGIN group; INHERIT; NOBYPASSRLS; granted schema USAGE | Read-only table access where necessary + narrowly scoped function EXECUTE; no policy/grant/approval authoring |
| `naeos_control_plane_login` | Created only in CI; LOGIN INHERIT; member of runtime group | Dedicated test runtime login; no admin memberships, no DDL |
| `postgres` (CI) | CI administrative connection for setup and admin tests | Setup/migrator/admin test fixture only; never passed to runtime tests |
| `anon`, `authenticated`, `service_role` | CI-created compatibility roles; explicitly revoked from schema/tables/functions | Keep revoked and assert in catalog tests |
| Policy admin | Not present | Separate trusted principal/function surface |
| Grant admin | Not present | Separate trusted principal/function surface |
| Function owner | Migration owner implicit; not pinned to dedicated NOLOGIN least-privileged role | Dedicated NOLOGIN owner with minimum required privileges; ownership verified |
| Migrator | CI currently uses `postgres` to apply migrations | Dedicated migrator identity in test fixture; no runtime membership |

## 3. Tables and current runtime grants

| Object | Current runtime group privileges | RLS policy | Desired WP1 boundary |
|---|---|---|---|
| `policy_versions` | SELECT, INSERT | SELECT and INSERT policies | SELECT only; policy-admin writes via controlled surface |
| `active_policies` | SELECT, INSERT, UPDATE | FOR ALL | SELECT only; activation restricted to policy-admin |
| `grants` | SELECT, INSERT, UPDATE | FOR ALL | SELECT only; create/revoke restricted to grant-admin |
| `approvals` | SELECT, INSERT, UPDATE | FOR ALL | Scoped read plus exact consume function; approval issuance/admin separated |
| `ledger_head` | No direct table access | No runtime policy | No direct access; accessor/append functions only |
| `ledger_events` | SELECT | SELECT | Preserve SELECT if needed by verified runtime; no direct writes |
| `schema naeos_control_plane` | USAGE | N/A | USAGE only |

## 4. Current functions

| Function | Current signature / properties | Current execute access / observations | WP1 requirement |
|---|---|---|---|
| `reject_policy_version_mutation()` | Trigger function; PL/pgSQL; search_path pg_catalog | Trigger-only behavior; ownership not pinned | Inspect owner/ACL; should remain non-callable by untrusted principals |
| `reject_ledger_event_mutation()` | Trigger function; PL/pgSQL; search_path pg_catalog | Trigger-only behavior; ownership not pinned | Inspect owner/ACL; prevent direct execution where possible |
| `append_ledger_event(JSONB,TEXT,TEXT)` | SECURITY DEFINER; search_path pg_catalog; qualified table refs | PUBLIC/anon/authenticated/service_role revoked; runtime granted EXECUTE | Verify owner is dedicated NOLOGIN function owner; add input scope/tenant validation as protocol evolves; catalog assertions |
| `read_ledger_head()` | SECURITY DEFINER SQL; search_path pg_catalog | PUBLIC/anon/authenticated/service_role revoked; runtime granted EXECUTE | Verify owner and return-scope constraints; catalog assertions |

**Important SECURITY DEFINER ownership gap:** fixed `search_path` and explicit revokes are present, but the migrations do not explicitly assign functions to a dedicated least-privileged NOLOGIN owner. Ownership is therefore migration-executor dependent and must be verified, then made deterministic in a future forward migration.

## 5. CI baseline

Workflow `.github/workflows/control-plane-postgres-integration.yml`:
- PostgreSQL 17.6 service with fresh DB `naeos_control_plane_test`.
- Applies migrations with CI `postgres` connection.
- Creates runtime LOGIN role and grants it runtime group membership.
- Runtime tests receive explicit `NAEOS_CONTROLPLANE_TEST_DATABASE_URL`.
- Admin test connection is explicit `NAEOS_CONTROLPLANE_ADMIN_TEST_DATABASE_URL`.
- Runs two opt-in tests: `TestPostgresLedgerIntegrationConcurrentAppendAndReload` and `TestPostgresRepositoriesIntegrationLifecycleAndSingleUse`.
- No generic `DATABASE_URL` fallback is configured in this workflow.

Current tests assert runtime direct access is denied for `ledger_head` and direct mutation of `ledger_events`; they also exercise runtime policy/grant/approval CRUD, lifecycle, concurrency, single-use approval consumption, restart reload, and integrity checks.

## 6. WP1 target principal model

1. `naeos_cp_runtime`: LOGIN test principal or group, no admin/function-owner/migrator memberships, no DDL, no direct policy/grant/approval writes.
2. `naeos_cp_policy_admin`: isolated test admin principal; policy version creation and activation only through narrow approved surface.
3. `naeos_cp_grant_admin`: isolated grant creation/revocation surface.
4. `naeos_cp_fn_owner`: NOLOGIN, NOSUPERUSER, NOCREATEDB, NOCREATEROLE, NOBYPASSRLS; owns only audited SECURITY DEFINER functions; least-privilege table/function permissions.
5. `naeos_cp_migrator`: explicit migration identity; never inherited by runtime.
6. CI bootstrap/admin: only for disposable database setup and assertions; no credentials exposed to runtime test process.

Role names are proposed, not yet provisioned. Function names/API are not finalized and must be reconciled with repository interface and protocol scope before implementation.

## 7. Required catalog/negative assertions

- Runtime login has no superuser, create-role, create-db, bypass-RLS or admin-role membership.
- Runtime DDL attempts fail for schema/table/function and extension creation.
- Runtime INSERT/UPDATE/DELETE/TRUNCATE/ALTER/DROP denied on policy versions, active pointer, grants, approvals, ledger head and ledger events.
- Runtime SELECT only on explicitly approved tables; no secret/unscoped records.
- Runtime EXECUTE only on allow-listed SECURITY DEFINER functions.
- SECURITY DEFINER function owner is dedicated NOLOGIN role; owner is not superuser, bypass-RLS, create-role/create-db.
- Function `proconfig` contains safe fixed search_path; function body references are schema-qualified; no unsafe dynamic SQL.
- PUBLIC, anon, authenticated, service_role EXECUTE revoked unless explicit design exception.
- Admin role separation is verified; runtime cannot SET ROLE or inherit admin.
- Migrations and cleanup refuse non-disposable targets; no fallback to `DATABASE_URL`.
- Egress is denied in test harness unless a test explicitly uses a local controlled stub.
- CI evidence records DB version, commit SHA, test names/results, role/ACL snapshots and safety guard; skipped/unexecuted tests remain BLOCKED.

## 8. Existing tests to preserve and refactor

- Ledger append serialization, contiguous sequence and restart reload.
- Ledger head and event table direct-access restrictions.
- Decision execution claim single-winner concurrency.
- Policy active/version checks and stale version conflict.
- Grant lifecycle, revoke and status read.
- Approval pending-to-approved-to-consumed single-use transition.
- Atomic approval consume + execution intent and rollback when claim fails.
- Tamper/integrity verification.

Refactor repository lifecycle tests to use separate admin fixture for policy/grant/approval setup, then runtime fixture for decision/execution operations. Preserve explicit admin test URL; do not let runtime tests receive it.

## 9. Sequencing and safety gates

- WP1a: inventory (this document) and exact test-fixture/API mapping.
- WP1b: isolated CI role fixtures, catalog assertions and fail-closed DB target guard.
- WP1c: forward-migration design for role/function ownership and removal of broad runtime DML.
- WP1d: role-split lifecycle, concurrency, atomicity and fault tests.
- WP1e: UNKNOWN and reconciliation tests plus recovery evidence.
- WP1f: independent review and complete CI evidence.

No migration, role provisioning, shared staging change, deployment, external dispatch or production activity is authorized by this inventory. Do not merge or claim test verification until executable CI evidence and security review satisfy the gates.

## 10. Evidence limitation

The source content was inspected through GitHub file access. The implementation/test environment was not available here, so Go tests, SQL execution, catalog assertions and security probes are **BLOCKED / NOT RUN**, not PASS.
