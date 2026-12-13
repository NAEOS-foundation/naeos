# WP1b Disposable PostgreSQL Harness — Implementation Contract

**Status:** implementation contract; executable work and database verification remain BLOCKED until a repository checkout and disposable CI runner are available.
**Scope:** CI-only PostgreSQL harness and privilege/catalog assertions. This document does not authorize staging or production access, schema changes outside isolated test execution, credential provisioning, deployment, or provider dispatch.

## 1. Safety invariant

The integration test process must fail closed before opening a database connection unless the target can be positively established as disposable CI PostgreSQL. A missing, malformed, ambiguous, or unsafe target is a hard failure. Tests must never fall back to generic `DATABASE_URL`, developer-local defaults, shared staging, or production.

- Use explicit test variables only: `NAEOS_CONTROLPLANE_TEST_DATABASE_URL` and a separate admin-only `NAEOS_CONTROLPLANE_ADMIN_TEST_DATABASE_URL` for fixture setup.
- Require CI environment identity and a test-database marker / expected database name, plus host/service allow-list or runner-network evidence.
- Reject known production/staging names, non-test hostnames, cloud/shared endpoints, unexpected port, and any URL with absent or invalid database identity.
- Require the CI disposable Postgres service to be declared in the workflow and its service health to be verified.
- Test outbound network policy/egress deny at runner or job boundary; do not treat application-level assertions as a substitute.
- Synthetic data only. Never import snapshots or user/production data.

## 2. Connection roles and fixture design

| Fixture | Connection | Use | Forbidden |
|---|---|---|---|
| Admin fixture | explicit admin test URL | create roles/schema, apply test migrations, inspect catalogs, teardown disposable DB | use by runtime repository tests or runtime application code |
| Runtime fixture | explicit runtime test URL | repository and service integration tests | DDL, role management, elevated privileges, admin URL fallback |
| Policy/grant administration fixture (if needed) | distinct scoped test role | only the documented administration operations | runtime credential reuse or implicit role escalation |

Fixtures must keep credentials scoped and must not print connection strings, passwords, tokens, or DSNs in failure output. Admin fixture setup and runtime test execution should be separated, and runtime tests must receive only runtime credentials. Cleanup is allowed only for the explicitly verified disposable database.

## 3. Catalog assertions (positive and negative)

Run catalog checks through the admin-only connection and assert exact expected state, not broad “permission exists” checks:

- Runtime role is NOLOGIN when it is a group role, NOBYPASSRLS, and not superuser; runtime login membership is only the intended test login.
- Runtime has only required schema USAGE and narrowly specified table/function privileges. Assert exact grants for `policy_versions`, `active_policies`, `grants`, `approvals`, `ledger_head`, and `ledger_events`.
- Runtime direct access to ledger head writes and event mutations is denied; direct event SELECT remains only if required by documented repository behavior.
- SECURITY DEFINER functions have pinned safe search_path, schema-qualified object references, a dedicated least-privileged NOLOGIN owner, no PUBLIC/compatibility-role EXECUTE grants, and only explicit required runtime EXECUTE grants.
- Trigger functions and trigger bindings are present and enforce append-only / immutable constraints.
- Migrator role is distinct from runtime; runtime has no migration/DDL permissions. Migrator permissions are explicitly bounded.
- RLS enabled/forced state and policies are verified for each relevant table; catalog assertions check policy expressions and command scope where feasible.
- No privilege inherited from unexpected role memberships. Assert membership graph, not only direct ACLs.

Any unexpected privilege, missing constraint, role owner, policy, or function ACL fails the suite.

## 4. Runtime-negative probes

Using the runtime connection, test direct operations that must be rejected (and confirm they fail with permission/RLS errors without modifying data):

1. Direct ledger-head INSERT/UPDATE/DELETE.
2. Ledger event UPDATE/DELETE/INSERT bypassing the approved append function.
3. DDL and role-management attempts (CREATE/ALTER/DROP, GRANT/REVOKE).
4. Execute unapproved SECURITY DEFINER functions and functions with unsafe signatures.
5. Access unrelated schemas/tables or attempt role escalation.
6. Write to policy/grant/approval objects beyond the documented runtime contract.

Each negative probe must verify no side effect: compare row counts, immutable hash/head, and relevant event count before/after. A rejected command alone is insufficient evidence.

## 5. Existing integration-test refactor

Preserve current coverage while enforcing connection separation:

- concurrent ledger append / reload and integrity verification;
- repository lifecycle and single-use approval;
- rollback and transaction atomicity;
- runtime-denied direct access;
- concurrency/race behavior and CAS state transition behavior where implemented.

Setup/migrations/catalog queries use the admin fixture. Repository lifecycle, ledger append/read through approved functions, and negative privilege probes use the runtime fixture. Tests requiring elevated setup must not silently switch runtime connection to admin. Tests are explicitly skipped only when the disposable CI service is unavailable, and such skips must be visible and not treated as security acceptance.

## 6. CI workflow requirements

- Use an ephemeral pinned PostgreSQL major/minor service with health checks; avoid reusable/shared databases.
- Run test DB setup with explicit admin test URL and runtime tests with the runtime URL.
- Pass only required secrets; preferably CI ephemeral credentials, no repository/environment long-lived DB secrets.
- Fail if the test job detects generic `DATABASE_URL` fallback or staging/production target.
- Run formatting, static checks, unit tests, focused PostgreSQL integration tests, and coverage/security gates as distinct steps.
- Preserve test output and a sanitized verification summary (no DSNs or secrets).
- Workflow should make database target identity and safety guard evidence visible in logs.

## 7. Acceptance checklist

- [ ] Unsafe or absent database target fails before connection.
- [ ] Explicit disposable CI target passes guard.
- [ ] Staging/production and generic fallback targets rejected.
- [ ] Admin and runtime credentials are isolated in fixtures and test phases.
- [ ] Runtime has no DDL, superuser, BYPASSRLS, or unexpected role membership.
- [ ] Catalog assertions cover table ACLs, function ACLs/owners/search_path, trigger bindings, RLS policies, and role membership.
- [ ] Negative probes fail closed and prove no side effects.
- [ ] Existing lifecycle, ledger, approval, concurrency, rollback, and integrity coverage remains.
- [ ] CI workflow uses only disposable PostgreSQL, health-checks, synthetic data, and no outbound dispatch.
- [ ] CI results attached to the implementation PR and all checks pass on the exact head.
- [ ] Independent review confirms the safety guard cannot be bypassed by environment-variable precedence or test skip.

## 8. Implementation sequencing and non-goals

1. Implement the guard and unit tests first; no database connection until guard passes.
2. Add fixtures with credential separation and prove runtime fixture cannot obtain admin URL.
3. Add catalog assertions and role-membership/ACL exactness.
4. Add runtime-negative probes and side-effect assertions.
5. Refactor current integration tests to explicit fixtures.
6. Update CI workflow and run focused integration/security checks on the PR head.
7. Review results and create a separate forward migration proposal only if privilege changes are necessary.

This contract is not evidence that the guard, role split, migration, or integration tests have been implemented or executed. Those items remain **BLOCKED / NOT RUN** pending a runnable checkout and isolated CI evidence. No merge or environment changes are authorized by this document.

## References

- WP0 protocol proposal: PR #914
- WP1 security boundary/test matrix: PR #915
- WP1a role/function inventory: PR #916
