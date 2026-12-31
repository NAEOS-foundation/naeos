# WP1d Source Audit — Privilege Gap Register

**Status:** Static source audit; documentation only. No privilege changes are authorized by this document.
**Baseline:** `main` at `bf3cc2c2398c64797d089d108f33de289a6efe37` (PR #920 merge).
**Reviewed sources:**
- `internal/controlplane/postgres_repositories.go`
- `internal/controlplane/postgres_ledger_repository.go`
- `internal/controlplane/postgres_ledger.go`
- `internal/controlplane/postgres_repositories_integration_test.go`
- `supabase/migrations/20261111000100_production_control_plane.sql`
- `supabase/migrations/20261111000200_control_plane_ledger_head_reader.sql`
- `supabase/migrations/20261201000100_control_plane_function_owner.sql`

## 1. Executive finding

The current runtime database principal has a materially broader SQL write surface than the ledger boundary. Ledger events and head are protected behind SECURITY DEFINER functions, but policy, grant, and approval tables permit direct runtime writes. The RLS policies for those three tables are `FOR ALL ... USING (TRUE) WITH CHECK (TRUE)`; RLS therefore does not provide row- or operation-level authorization for those writes.

This is an observed source/migration fact, not proof of exploitability in a deployed environment. The current application methods perform validation and transactional coordination, but the database grants do not force callers to use those methods.

**Decision:** do not reduce grants or alter RLS until replacement functions/APIs and disposable-PostgreSQL negative tests preserve all existing transaction and concurrency guarantees.

## 2. Observed method-to-SQL map

| Repository method | Observed SQL operations | Current runtime privilege dependency | Transaction / invariant |
|---|---|---|---|
| `PostgresPolicyRepository.PutVersion` | advisory transaction lock; SELECT active pointer FOR UPDATE; INSERT policy_versions; SELECT stored snapshot; INSERT/UPDATE active_policies | policy_versions SELECT+INSERT; active_policies SELECT+INSERT+UPDATE | One transaction; immutable snapshot comparison; monotonically increasing active version; per-policy writer serialization |
| `Active`, `Version`, `CheckActive` | SELECT active pointer/version snapshot | active_policies SELECT; policy_versions SELECT | Read active and historical snapshots; verify requested version |
| `PostgresGrantRepository.Create` | advisory transaction lock; SELECT grant by agent; INSERT grants | grants SELECT+INSERT | One transaction; check-then-insert serialized by advisory lock |
| `Get`, `GetByAgent` | SELECT grant payload by grant_id or agent_id | grants SELECT | Payload identity validation |
| `Revoke` | SELECT grant FOR UPDATE; UPDATE status/revocation/payload | grants SELECT+UPDATE | Row lock and active-state transition |
| `PostgresApprovalRepository.Create` | INSERT pending approval | approvals INSERT | Repository validates required fields and expiry; no actor authorization is enforced in this method |
| `Get` | SELECT approval row | approvals SELECT | Reads approval identity, actor label, state and artifact binding |
| `Transition` | expiry SELECT; conditional UPDATE; re-read | approvals SELECT+UPDATE | Compare-and-set state transition; expiry checks; actor/approver authorization must be established at a higher service boundary |
| `PostgresLedgerRepository.ClaimExecution` | SELECT active policy/version FOR SHARE; SELECT grant FOR SHARE; conditional UPDATE approval to consumed; EXECUTE read_ledger_head; EXECUTE append_ledger_event | active_policies SELECT; policy_versions SELECT; grants SELECT; approvals SELECT+UPDATE; EXECUTE on both functions | Single transaction fences policy activation/grant revocation, consumes approval and appends execution intent atomically |
| `PostgresLedger.Append` | EXECUTE append_ledger_event | EXECUTE append function | Function owns ledger head/event mutation |
| `Load` / verified ledger reads | SELECT ledger_events; EXECUTE read_ledger_head | ledger_events SELECT; EXECUTE read function | Repeatable-read snapshot, sequence/hash chain and authoritative head verification |
| `ReconcileExecution` | verified ledger read; EXECUTE read_ledger_head; EXECUTE reconcile_execution | ledger_events SELECT; EXECUTE read/reconcile functions | Reconciliation function is final concurrency/terminal-state authority; reconciler identity must be authenticated/authorized upstream |

## 3. Database grants and RLS observed in migration source

The initial control-plane migration grants the runtime role:

| Relation / function | Direct runtime grant | RLS policy |
|---|---|---|
| `policy_versions` | SELECT, INSERT | SELECT and INSERT policies |
| `active_policies` | SELECT, INSERT, UPDATE | FOR ALL, predicate TRUE |
| `grants` | SELECT, INSERT, UPDATE | FOR ALL, predicate TRUE |
| `approvals` | SELECT, INSERT, UPDATE | FOR ALL, predicate TRUE |
| `ledger_events` | SELECT | SELECT policy |
| `ledger_head` | No direct table grant | No runtime table policy required for direct access |
| `append_ledger_event` | EXECUTE | SECURITY DEFINER |
| `read_ledger_head` | EXECUTE | SECURITY DEFINER |
| `reconcile_execution` | EXECUTE (introduced by later migration) | SECURITY DEFINER |

The function-owner migration pins the three SECURITY DEFINER functions to `naeos_control_plane_function_owner`, a NOLOGIN, NOINHERIT, NOBYPASSRLS role, and grants that role only the ledger table privileges needed by the functions. Runtime membership in the owner role is prohibited by migration assertions.

## 4. Concrete privilege gaps

### G-01 — Direct policy publication and activation

Runtime can INSERT policy snapshots and directly INSERT/UPDATE the active pointer. The repository's advisory lock, version monotonicity and snapshot equality checks are application behavior; a direct SQL caller with the same role can bypass those checks.

**Required closure:** narrow, audited policy publication/activation functions or a separately authenticated policy-admin principal. Preserve immutable snapshot checks, per-policy serialization, monotonic version activation, and audit evidence.

### G-02 — Direct grant creation and revocation

Runtime can INSERT and UPDATE grants. The source uses an advisory lock around a check-then-insert and a row lock for revoke. The migration has a non-unique index on `agent_id`, not a unique constraint. The advisory-lock protocol is therefore part of the current uniqueness guarantee and must be preserved or replaced with a database-enforced invariant.

**Required closure:** controlled grant create/revoke operations with database-side authorization and an explicit uniqueness/concurrency contract. Do not simply revoke INSERT/UPDATE before replacement paths exist.

### G-03 — Direct approval issue and transition

Runtime can INSERT and UPDATE approvals. Repository validation and compare-and-set state transitions do not by themselves prove that the caller is the authorized approver or that actor/approver separation holds. The approval repository's SQL boundary does not carry a verified principal parameter.

**Required closure:** trace authenticated service call-sites and principal propagation; implement database-enforced or trusted service authorization for issue/approve/reject/consume; test self-approval, actor/approver separation, expiry, replay and parallel consumption.

### G-04 — Broad RLS predicates

The `FOR ALL` policies on active_policies, grants and approvals use TRUE predicates. RLS is not currently an authorization boundary for those operations; table grants are the effective SQL boundary.

**Required closure:** replace broad policies with operation-specific policies or function-only access, and prove behavior with runtime-role tests. Do not assume enabling RLS makes direct writes safe.

### G-05 — Runtime integration-test identity must be explicit

The existing PostgreSQL repository integration test reads `NAEOS_CONTROLPLANE_TEST_DATABASE_URL`, opens it for repository tests, and checks the runtime-role contract using a pool created from that same URL. The test harness must document whether this URL is a dedicated runtime login or a test administrator. If it is an admin identity, the test does not prove repository methods work under the actual least-privilege runtime identity.

**Required closure:** use separate disposable admin/migrator and runtime credentials. Run repository lifecycle and atomic claim paths with runtime credentials; use admin credentials only for setup, cleanup and catalog assertions. Never point either credential at shared staging or production.

## 5. Verification matrix before any grant reduction

| Test ID | Positive path | Negative probe | Required assertion |
|---|---|---|---|
| P-01 | Publish and read policy through approved boundary | Runtime direct INSERT / active-pointer UPDATE | Denial; no policy row or active pointer side effect |
| G-01 | Create, read and revoke grant through approved boundary | Runtime direct INSERT / UPDATE | Denial; no grant mutation; duplicate-agent race remains safe |
| A-01 | Issue and consume approval through approved boundary | Runtime direct INSERT / UPDATE; self-approval; replay | Denial or conflict; exactly one consume winner; no unauthorized state change |
| L-01 | Append and verify ledger through SECURITY DEFINER functions | Runtime direct ledger_events INSERT/UPDATE/DELETE and ledger_head SELECT/UPDATE | Denial; head and event count/hash unchanged |
| R-01 | Run repository suite as runtime principal | Attempt DDL, CREATE ROLE, SET ROLE/function-owner membership | Denial; role attributes and memberships unchanged |
| C-01 | Run concurrent policy activation, grant revoke/claim, approval consume | Competing transactions and forced rollback | Existing linearization, rollback, single-use and no-partial-side-effect properties preserved |
| CAT-01 | Catalog assertions under disposable admin identity | Unexpected ACL, RLS, function owner/search_path or role membership | Test fails closed with exact catalog evidence |

## 6. Execution plan and safety gates

1. Trace service and HTTP call-sites to identify the authenticated principal and authorization checks for policy, grant and approval mutations. The repository methods alone are not sufficient evidence.
2. Add a disposable PostgreSQL harness with explicit target guard, synthetic data, separate admin/runtime credentials and no shared database URL.
3. Add catalog assertions for role attributes, memberships, table ACLs, RLS policies, function owner, fixed search_path, function EXECUTE grants and trigger installation.
4. Add runtime positive and negative probes from the matrix. For every denied operation, verify no row, ledger head, event count, hash or approval state changed.
5. Design narrow policy/grant/approval functions only after the service authorization contract is documented.
6. Re-run migration from empty database, upgrade path, rollback, lifecycle, concurrency and integration tests under the least-privilege runtime identity.
7. Only then propose a separate migration/implementation PR for incremental privilege reduction.

## 7. Current disposition

- Static repository-to-SQL map: **PARTIAL — reviewed files above**.
- Existing policy/grant/approval direct-write boundary: **GAP CONFIRMED IN SOURCE**.
- Authenticated service call-site and principal propagation audit: **BLOCKED**.
- Disposable PostgreSQL runtime/admin split and negative probes: **BLOCKED until executed**.
- Shared staging/production verification: **NOT RUN; NOT AUTHORIZED by this audit**.
- Privilege reduction or migration: **NOT PROPOSED in this documentation-only change**.

No Go tests, PostgreSQL integration tests, migrations, catalog probes, or database connections were executed for this static review.
