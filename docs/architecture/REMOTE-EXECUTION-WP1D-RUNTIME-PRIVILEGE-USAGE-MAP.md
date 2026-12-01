# Remote Execution WP1d — Runtime Privilege Usage Map

**Status:** Draft audit map; documentation-only; not an authorization to change grants or deploy migrations.  
**Scope:** Translate the source-level role/function baseline and WP1c remediation proposal into a privilege-usage map and a verification plan.  
**Evidence basis:** WP1a inventory and WP1c proposal. This document is not a fresh exhaustive call-site audit of the full checkout; exact repository method-to-SQL mappings remain an implementation gate.

## 1. Safety and acceptance posture

- Do not change production or staging privileges from this document.
- Do not run migrations against shared or non-disposable databases.
- Privilege reduction is not accepted until each repository operation is mapped to required SQL, verified in an isolated PostgreSQL instance, and negative probes prove denied operations cause no side effects.
- Unknown or unmapped call sites are **BLOCKED**, not assumed safe.
- Preserve append-only ledger semantics, single-use approvals, concurrency guarantees, rollback behavior, and integrity checks.

## 2. Existing baseline (reported by WP1a source inventory)

| Principal / surface | Observed baseline | Risk / verification needed |
|---|---|---|
| `naeos_control_plane_runtime` | NOLOGIN, INHERIT, NOBYPASSRLS; schema USAGE | CI login-role membership and inherited permissions must be tested; INHERIT is not itself a privilege grant |
| `policy_versions` | Runtime SELECT + INSERT | Verify INSERT is only needed for specific runtime workflow; prove mutation/DELETE denied |
| `active_policies` | Runtime SELECT + INSERT + UPDATE | Map exact write call sites and transaction semantics; evaluate whether writes should be controlled function/API |
| `grants` | Runtime SELECT + INSERT + UPDATE | Map grant lifecycle; validate caller cannot self-escalate or bypass policy |
| `approvals` | Runtime SELECT + INSERT + UPDATE | Map approval creation/consumption; verify single-use, actor separation, and replay resistance |
| `ledger_head` | No direct runtime access | Keep; verify authorized function path only |
| `ledger_events` | Runtime SELECT only | Keep append-only via controlled function; direct UPDATE/DELETE/INSERT denied |
| `append_ledger_event(JSONB,TEXT,TEXT)` | SECURITY DEFINER; EXECUTE explicitly granted to runtime | Pin dedicated NOLOGIN, non-superuser, NOBYPASSRLS owner; verify function ACL and atomic behavior |
| `read_ledger_head()` | SECURITY DEFINER; EXECUTE explicitly granted to runtime | Pin safe owner; verify function ACL and read semantics |
| trigger functions | Mutation-rejection functions identified | Verify trigger installation, owner, trigger behavior and protected table coverage |

## 3. Repository operation-to-privilege map (to complete before remediation)

The following is a **mapping template and target boundary**, not a claim that every call site has been exhaustively enumerated.

| Repository workflow | SQL/table/function surface to map | Candidate privilege boundary | Required evidence |
|---|---|---|---|
| Policy version read | `policy_versions` SELECT | Runtime read | Positive read test; deny write/delete |
| Policy version creation | `policy_versions` INSERT | Narrow policy-admin operation; runtime INSERT is provisional | Call-site inventory; actor authorization; audit; duplicate/version constraints |
| Active policy read | `active_policies` SELECT | Runtime read | Positive read test |
| Active policy change | `active_policies` INSERT/UPDATE | Controlled policy activation function/API | Atomic version linkage; authorization and audit; runtime direct write denied if feasible |
| Grant lookup | `grants` SELECT | Runtime read | Positive read test |
| Grant lifecycle mutation | `grants` INSERT/UPDATE | Controlled grant-admin function/API | Self-grant and privilege-escalation negatives; audit; revocation test |
| Approval lookup | `approvals` SELECT | Runtime read | Positive read test |
| Approval issue/consume | `approvals` INSERT/UPDATE | Approval authority and single-use operation | Separation of approver/actor; replay/parallel consume negative tests |
| Ledger append | `append_ledger_event` EXECUTE | Runtime execute only | Append atomicity; concurrent append; integrity/reload; no direct table writes |
| Ledger-head read | `read_ledger_head` EXECUTE | Runtime execute only | Authorized read; direct head access denied |
| Ledger event read | `ledger_events` SELECT | Runtime read | Row visibility policy, no mutation |
| Schema/migration changes | DDL and migrations | Separate migrator only | Runtime DDL denied; migrator role and lifecycle verified |

## 4. Role separation target

| Role | Intended responsibility | Must not have |
|---|---|---|
| Runtime | Application repository operations under policy | DDL, role creation, BYPASSRLS, superuser, direct ledger-head writes, ledger-event mutation |
| Policy admin | Policy publication/activation through narrow audited operations | General runtime credentials, unrestricted table CRUD, superuser |
| Grant admin | Grant lifecycle through authorized audited operations | Self-escalation, arbitrary role membership, unrestricted DDL |
| Approval authority | Issue/consume approvals with actor separation | Runtime ability to approve own privileged action |
| Function owner | Own SECURITY DEFINER functions; NOLOGIN and least privilege | LOGIN, superuser, BYPASSRLS, unnecessary schema/table privileges |
| Migrator | Apply reviewed schema migrations | Runtime application traffic; use only isolated/controlled migration credentials |
| CI admin fixture | Bootstrap/reset disposable DB and inspect catalog | Reuse as runtime fixture; shared/staging/production targets |
| CI runtime fixture | Execute application tests as runtime identity | Admin privileges, DDL, role escalation |

## 5. Mandatory call-site audit worksheet

Before any grant reduction or controlled-function implementation, fill every row with exact source path, method, query, required operation, transaction, actor/authorization check, and test evidence.

| ID | Repository method / source path | SQL operation | Table/function | Required privilege | Authorization check | Negative test | Status |
|---|---|---|---|---|---|---|
| P-01 | TBD | TBD | policy_versions | TBD | direct UPDATE/DELETE denied | BLOCKED |
| P-02 | TBD | TBD | active_policies | TBD | unauthorized activation denied | BLOCKED |
| G-01 | TBD | TBD | grants | TBD | self-grant/escalation denied | BLOCKED |
| A-01 | TBD | TBD | approvals | TBD | self-approval/replay/parallel consume denied | BLOCKED |
| L-01 | TBD | EXECUTE | append_ledger_event | EXECUTE only | direct event/head mutation denied | BLOCKED |
| L-02 | TBD | EXECUTE | read_ledger_head | EXECUTE only | direct head access denied | BLOCKED |

## 6. Safe remediation order

1. Confirm exact source paths and method-to-query map on current main/PR base.
2. Establish disposable PostgreSQL harness with fail-closed database-target guard, synthetic fixtures, and egress restrictions.
3. Add catalog assertions for role attributes, memberships, table ACLs, function owner/search_path/EXECUTE, RLS, and triggers.
4. Add runtime negative probes for DML, DDL, role escalation, and self-approval; assert denied attempts have no side effects.
5. Pin SECURITY DEFINER function owner to a dedicated NOLOGIN least-privileged role.
6. Implement controlled policy/grant/approval APIs only after their transaction and authorization contracts are tested.
7. Reduce direct runtime grants incrementally; run positive repository workflow tests plus negative probes after each change.
8. Verify clean migration, upgrade, rollback, lifecycle, concurrency, approval single-use, ledger integrity, and CI gates.
9. Record evidence and review; keep production/staging untouched until separate explicit authorization and release gate.

## 7. WP1d exit criteria

- [ ] Exhaustive repository call-site and SQL mapping completed from current source.
- [ ] Every required privilege has a documented workflow and authorization boundary.
- [ ] Every proposed grant removal has a positive replacement-path test.
- [ ] Negative tests cover direct DML/DDL, role escalation, self-grant, self-approval, replay, and no-side-effect denial.
- [ ] SECURITY DEFINER ownership and ACL catalog assertions are implemented and pass in disposable CI.
- [ ] Runtime/admin/migrator identities are separate in tests.
- [ ] No shared or production database was used.
- [ ] Evidence links and exact commit/test results are attached.

**Current state:** WP1d documentation establishes the mapping framework and known baseline. Exhaustive source mapping and executable verification remain **BLOCKED** until the current repository checkout and disposable PostgreSQL test environment are inspected and run.

**DCO:** This update is committed with a Signed-off-by trailer; all subsequent commits must also carry the contributor sign-off.
