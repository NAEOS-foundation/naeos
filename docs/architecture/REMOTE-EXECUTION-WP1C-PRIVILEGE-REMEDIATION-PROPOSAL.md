# WP1c Control Plane Privilege Remediation Proposal

**Status:** proposal for independent review only. No privilege change or migration is authorized.
**Basis:** source inventory in PR #916 and security matrix in PR #915.
**Environment:** CI disposable database only for future verification; staging/production are out of scope.

## 1. Observed baseline (source inventory)

The current runtime role baseline includes:
- `policy_versions`: SELECT, INSERT
- `active_policies`: SELECT, INSERT, UPDATE
- `grants`: SELECT, INSERT, UPDATE
- `approvals`: SELECT, INSERT, UPDATE
- `ledger_head`: no direct runtime access
- `ledger_events`: SELECT only
- `append_ledger_event(JSONB,TEXT,TEXT)` and `read_ledger_head()`: explicit runtime EXECUTE
- SECURITY DEFINER function ownership is migration-executor dependent; no dedicated NOLOGIN owner is established in the reviewed migrations.

This is a static source inventory, not a catalog inspection against a running database. Confirm the actual installed state with catalog assertions in WP1b.

## 2. Target separation (proposed)

| Principal | Intended scope | Prohibited |
|---|---|---|
| Runtime service role | invoke narrow runtime repositories/functions; least required reads | DDL, role management, direct ledger-head mutation, unrestricted policy/grant/approval administration |
| Policy administrator | publish policy versions and activate policy under controlled workflow | runtime execution credential reuse, ledger mutation |
| Grant administrator | issue/revoke scoped grants with actor/audit evidence | bypassing authorization/audit workflow |
| Approval authority | approve exact invocation digest, scope, policy version and expiry | broad/unbound approval, self-approval if policy disallows |
| Function owner | NOLOGIN least-privileged owner of SECURITY DEFINER routines | login, superuser, BYPASSRLS, broad unrelated table privileges |
| Migrator | bounded schema DDL during migration only | runtime membership; use as application credential |
| CI admin fixture | disposable test setup, migration, catalog inspection, teardown | test runtime code path, any shared/non-disposable DB |
| CI runtime fixture | integration tests through runtime contract | admin credential access, role escalation, DDL |

This matrix is a target architecture and must be reconciled with repository use cases and tenant/policy model before implementing changes.

## 3. Proposed privilege remediation work items

### R1 — dedicated function owner
Create a dedicated NOLOGIN, NOSUPERUSER, NOBYPASSRLS owner role. Assign only required ownership and privileges for each SECURITY DEFINER function. Pin safe search_path, fully qualify referenced objects, and ensure function body avoids dynamic SQL unless safely parameterized and reviewed.

### R2 — remove executor-dependent ownership
Explicitly assign ownership in a forward migration. Verify migration executor cannot accidentally become runtime owner. Catalog assertion should fail if owner is unexpected or elevated.

### R3 — tighten runtime direct table privileges
Use operation-level grants and RLS based on required repository paths. Review each INSERT/UPDATE/SELECT separately; remove direct policy/grant/approval mutation where the API/function boundary can safely own the operation. Do not revoke permissions until runtime flows and tests are mapped and passing in isolated CI.

### R4 — controlled policy/grant/approval administration
Introduce narrow operations for policy activation, grant issuance/revocation, and approval recording as required. Every operation should authenticate the actor, validate scope, apply policy, and append audit evidence atomically. Avoid generic “admin CRUD” SECURITY DEFINER functions.

### R5 — migrator/runtime separation
Ensure migration principal is separate, has bounded DDL privileges, and is never inherited by runtime. Runtime tests must verify DDL and role-management attempts fail.

### R6 — function and trigger ACL review
Inventory every routine in the schema. Revoke default PUBLIC EXECUTE where inappropriate; grant only exact function signatures. Verify trigger function ownership, triggers, and append-only enforcement.

### R7 — RLS and role membership
Review RLS policies for each table, include tenant/actor restrictions where relevant, and assert membership graph does not grant unintended privileges. Prefer FORCE RLS where appropriate, but validate SECURITY DEFINER behavior and function owner interactions before applying.

## 4. Migration strategy (future, separately reviewed)

1. Freeze a verified catalog baseline on disposable PostgreSQL.
2. Map all repository methods and workflow paths to each table/function privilege.
3. Add least-privileged function owner and explicit ownership changes.
4. Add or refine narrow administration functions with atomic event/audit updates.
5. Remove excess runtime table privileges only after new paths exist.
6. Add forward-only migration; avoid destructive rewrite and avoid touching existing production schema.
7. Test upgrade path from current migration set and clean setup from scratch in ephemeral CI.
8. Run catalog assertions, runtime positive/negative tests, concurrency, rollback, RLS, function ACL, and role membership checks.
9. Capture sanitized evidence and independent review before any environment promotion proposal.

## 5. Mandatory acceptance criteria

- Runtime cannot mutate policy, grants, or approvals outside documented narrow workflow.
- Function owner is dedicated, NOLOGIN, least-privileged, non-superuser, and NOBYPASSRLS.
- SECURITY DEFINER routines have safe search_path and qualified objects; EXECUTE grants are exact.
- Migrator privileges and role membership are separate from runtime.
- RLS policies are tenant- and actor-safe and tested under runtime identity.
- Rejected privilege probes prove no data or ledger side effect.
- All current repository lifecycle and ledger integrity tests pass with runtime credential.
- Tests run only on ephemeral synthetic-data PostgreSQL.
- Any unexpected catalog privilege or ownership is a hard fail.
- No staging/production deployment or migration occurs as part of this proposal.

## 6. Explicit blockers / not yet proven

- Installed catalog privileges/owners/policies have not been verified; only source migrations were inspected.
- Exact role/function ownership behavior is migration executor dependent.
- Current CRUD privilege requirements have not yet been mapped to all repository calls.
- Narrow administration function design requires workflow/authorization semantics review.
- Executable Go/SQL changes and PostgreSQL tests remain BLOCKED without runnable checkout/isolated test execution.

## References

- PR #914: protocol and privilege audit
- PR #915: security boundary and test matrix
- PR #916: source-grounded role/function inventory
- PR #917: disposable PostgreSQL harness contract
