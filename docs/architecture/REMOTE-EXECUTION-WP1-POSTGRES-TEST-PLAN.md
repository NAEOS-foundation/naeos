# WP1 — PostgreSQL Invocation Store Proof Plan

**Status:** Implementation planning only; test-only slice, no database/schema or runtime changes authorized.  
**Architecture baseline:** WP0-01..12 ratified 2026-11-30.  
**Current base reviewed:** `b36702e33a53b668328e801a6bdec66987d9e2b6`.

## 1. Existing test infrastructure audit

The repository already has an isolated PostgreSQL integration workflow:

- `.github/workflows/control-plane-postgres-integration.yml`
- Tests use `NAEOS_CONTROLPLANE_TEST_DATABASE_URL` for the ephemeral CI database.
- The workflow provisions disposable PostgreSQL, applies existing control-plane migration(s), configures dedicated login/runtime roles, and runs selected integration tests.
- Existing integration coverage includes PostgreSQL ledger append/concurrency/reload/tamper checks and repository lifecycle/single-use behavior.
- Existing test source comments explicitly state disposable database use and no truncation/rewriting of ledger data.

This is a viable CI integration point for WP1 test-only proofs, subject to inspecting and extending the workflow safely. It is **not** permission to connect to any user staging Supabase/PostgreSQL instance.

## 2. Scope boundaries

WP1 proof is limited to an isolated CI PostgreSQL service or disposable ephemeral instance:
- synthetic test identities, tenants, tool actions and candidate payloads only;
- no provider/external side-effect adapter is invoked;
- outbound network denied by default for the test execution job, except explicitly required CI service connectivity;
- database target identity must be verified before test code runs;
- tests must never read `DATABASE_URL`, `DIRECT_URL`, `SUPABASE_URL`, or generic production/staging variables as fallback;
- if the isolated target variable is missing or identity is not verified, integration tests skip/fail safely rather than guess;
- tests must not issue TRUNCATE, DROP, broad cleanup, or schema/role operations against shared/staging/production targets;
- any test migrations run only against disposable CI PostgreSQL provisioned in the workflow, not the main app migration command or shared Supabase project.

## 3. WP1 repository design target

Design the invocation aggregate/repository API before writing schema:
- immutable invocation binding: invocation ID, tenant/principal scope, idempotency key, canonicalization version, request digest, action/tool/adapter version, environment, capability/grant/approval/decision references;
- lifecycle state and monotonic state version;
- dispatch attempt identifier and attempt evidence references;
- append-only lifecycle event records, sequence, event type, actor, timestamp, previous-event/integrity reference where approved, and schema version;
- evidence/receipt reference with no secret values or raw sensitive arguments;
- typed error outcomes for not-found, scope denied, idempotency digest conflict, state conflict, integrity failure, unsupported version and database unavailable.

Reuse existing control-plane policy/ledger components only where contract and privilege boundaries match; do not repurpose HTTP response idempotency, message outbox, or replay-only store as the invocation lifecycle authority.

## 4. Atomic repository operations

Minimum transaction contracts:
1. `CreateIntent`: scoped idempotency claim + immutable invocation + initial event are atomic.
2. `ClaimDispatch`: final-state precondition + stable attempt claim + lifecycle event are atomic; expected state/version CAS.
3. `AppendTransition`: transition event and current state/version update commit together; illegal transitions reject.
4. `GetByScopedIdempotency`: scope tenant/principal and return digest/version; same digest maps to canonical invocation; mismatch yields typed conflict.
5. `GetStatus`: tenant/principal-scoped; invocation ID is not a bearer capability.
6. `MarkUnknown`: conservative after ambiguous dispatch; must not create retry permission.
7. `Reconcile`: separate repository contract, evidence reference only; outcome must be verified outside caller payload and transition is idempotent.

Avoid preflight SELECT-only claims: PostgreSQL uniqueness and transactional behavior are the linearization point. In-process mutexes are not concurrency proof.

## 5. PostgreSQL test matrix

| Test | Required setup | Assertion |
|---|---|---|
| Same-key concurrent create | Independent pools/connections, same scope + digest | One canonical invocation; one initial event |
| Digest conflict | Same scoped key, changed digest/version | Typed conflict; original immutable binding unchanged |
| Scope isolation | Tenant or principal differs | Separate claims; status cannot cross scope |
| Transaction fault | Inject failure after claim/row but before initial event commit | Rollback leaves no partial intent/event |
| Commit ambiguity | Simulate client connection loss around commit; recover via scoped idempotency lookup | No duplicate canonical intent |
| Concurrent dispatch claim | Independent processes/connections, same invocation/version | Single winner and unique stable attempt |
| State CAS race | Multiple competing valid transitions | Exactly one succeeds; matching event/state version |
| Crash after dispatch boundary | Inject crash/timeout with dispatch marker committed | UNKNOWN/reconciliation required; no blind retry |
| Event immutability | Runtime role attempts UPDATE/DELETE | Denied |
| Least privilege | Runtime role tries DDL, policy/grant administration and cross-tenant reads | Denied |
| Integrity failure | Corrupt/alter event or sequence/head fixture in disposable DB | Integrity verifier fails closed |
| Unsupported version | Unsupported schema/canonicalization/state version | Rejected; no execution permission |
| Restart recovery | Close pool/process; reconnect to same ephemeral DB | Durable state, event order and idempotency binding preserved |

All concurrency cases must use real PostgreSQL and separate pools/connections. Mocks may supplement but do not satisfy this matrix.

## 6. Evidence required for a WP1 PASS

For each run record:
- repository and commit SHA;
- workflow run ID/link;
- PostgreSQL image/version;
- exact integration-test command and package;
- test name and result;
- isolation proof (CI service/container and database identity, no secret URL);
- fault-injection case and expected state;
- logs/report digest where available.

If a case is not implemented or cannot be run, label it BLOCKED—not PASS.

## 7. Implementation sequencing

1. Inspect existing workflow and migrations; confirm disposable service, role setup, target verification, cleanup boundaries and outbound network restrictions.
2. Add schema/repository behind a dedicated test-only migration path after schema ownership is selected. Do not run migration against staging/production.
3. Add focused unit tests for canonicalization, immutable binding and transition graph.
4. Add PostgreSQL tests to the existing disposable CI workflow with independent pools and deterministic barriers/fault injection.
5. Add least-privilege tests using explicit test roles; do not create or alter roles outside ephemeral CI.
6. Run CI and review logs; only then claim individual gates.
7. After WP1 is proven, propose WP2 lifecycle coordinator as a separate PR. Do not add transport endpoints or provider dispatch in WP1.

## 8. Explicit blockers

Implementation remains blocked until source-level review establishes:
- exact migration framework/ownership for new invocation tables;
- how the existing disposable workflow applies migrations and grants runtime privileges;
- repository interfaces and transaction patterns for the chosen store;
- candidate canonicalization version/field encoding contract;
- testable role setup and connection identity validation;
- append-only event integrity mechanism and receipt/key-custody decision.

No staging credentials, Supabase connection, runtime dispatch, endpoint activation, production changes or deployments are authorized by this plan.

## 9. Source audit findings (reviewed against main)

Reviewed the existing workflow and migration source on the current main snapshot. These are observations, not WP1 implementation evidence:

- **CI isolation:** the workflow provisions PostgreSQL 17.6 as a GitHub Actions service and creates a separate `naeos_control_plane_test` database. The integration test uses the explicit `NAEOS_CONTROLPLANE_TEST_DATABASE_URL`; an admin URL is separately scoped to the disposable CI database. This is a strong existing isolation pattern.
- **Target guard:** the workflow hardcodes localhost/ephemeral service URLs and runs only in GitHub Actions. The new WP1 harness must still explicitly verify its database identity and reject non-ephemeral hosts/targets rather than relying solely on environment variable naming.
- **Network policy gap:** the current workflow does not contain an explicit outbound-network-deny step or job-level network isolation policy. WP1 cannot claim outbound deny-by-default until this is implemented and evidenced; synthetic test data and no provider dispatch remain mandatory meanwhile.
- **Role separation:** the migration defines `naeos_control_plane_runtime` as NOLOGIN, non-superuser, non-creator, and NOBYPASSRLS, and CI grants a separate login membership. This is a useful baseline for the existing control-plane ledger, but not proof of the future invocation-store role matrix.
- **Privilege concern to resolve:** the current control-plane runtime role is granted INSERT on `policy_versions`, UPDATE on `active_policies`, and INSERT/UPDATE on `grants`. This permits policy/grant mutation through the DB role contract and conflicts with a strict runtime-versus-policy/grant-authoring separation. Do not assume the current role satisfies WP1 least-privilege acceptance; design dedicated roles or narrow procedures and add explicit denial tests. This observation is an audit finding for follow-up, not an authorization to change existing roles or migrations in this docs PR.
- **Ledger integrity baseline:** ledger event rows are SELECT-only to the runtime role and protected by mutation triggers; append and head read are through narrowly scoped SECURITY DEFINER functions. These controls are useful reference patterns, but the new invocation aggregate needs independent review of function ownership, search_path, grants, and event integrity.
- **Coverage limitation:** the current workflow selects two integration tests (ledger append/concurrency/reload and repository lifecycle/single-use). Existing source includes reconciliation tests, but the workflow command does not select the reconciliation test by name. WP1 test expansion must explicitly select new tests and record the actual run evidence.

### Audit status

Source review is **PARTIAL**. CI target isolation pattern and existing ledger-role pattern are identified; explicit outbound isolation, database target verification, policy/grant-authoring privilege separation, and WP1-specific transaction/role proof remain **BLOCKED** until implementation and executed evidence. No test was run from this review environment.
