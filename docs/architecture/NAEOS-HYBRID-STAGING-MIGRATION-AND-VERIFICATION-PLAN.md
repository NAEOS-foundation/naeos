# NAEOS Hybrid Staging — Migration and Verification Plan

**Status:** Proposed execution plan; no migration is authorized  
**Scope:** Staging only  
**Companion:** [Hybrid Shared Database ADR](ADR-NAEOS-HYBRID-SHARED-DATABASE-STAGING.md)

## 1. Non-negotiable execution boundary

This document is not permission to provision infrastructure or change a database. Each stage that changes shared staging requires a separate explicit approval naming the target project/database, exact migration set, data scope and rollback/recovery plan. Production `naeos-crm-production` / `crm-naeos` is out of scope.

All schema and privilege development must first run against disposable PostgreSQL databases in CI. No shared staging URL may be used by tests.

## 2. Phased plan

| Phase | Work | Deliverable | Exit gate |
|---|---|---|---|
| D0 — Inventory | Enumerate migrations, tables, columns, constraints, indexes, policies, triggers, functions, owners, grants, app connection paths and table call-sites | Signed inventory with source references and checksum | No unowned tables or unexplained migration drift |
| D1 — Ownership | Assign domain owner, data classification, tenant scope, retention and source of truth per table | Table ownership register | Every table has one write owner |
| D2 — Contract | Define cross-service API/event envelope, identity and tenant semantics, idempotency, freshness and revocation | Versioned contract spec | Consumer/provider compatibility tests |
| D3 — Disposable proof | Build ephemeral PostgreSQL admin/runtime roles and apply migration from empty DB and upgrade path | CI harness and catalog/negative probes | Runtime positive paths pass; denied operations prove zero side effects |
| D4 — Staging target prep | Verify exact project ref/database, backup/PITR, restore drill, network, connection pool, secret boundaries and service owner | Staging readiness record | Explicit execution approval |
| D5 — Control Plane isolation | Provision isolated Control Plane staging target; migrate only approved schema and controlled test data | Migration receipt and isolated runtime proof | PR #921 owner model and PR #922 gap tests pass |
| D6 — Operational integration | Add Outreach and Intelligence schema only after owner and migration review; integrate CRM via contracts without moving existing public tables | Per-service migration PRs and integration evidence | Service-specific runtime role tests and cross-domain contract tests pass |
| D7 — Pilot | Run internal staging workload; test failure isolation, concurrency, latency, pool limits and recovery | Pilot report | No unresolved critical/high security gaps |
| D8 — Production proposal | Independently evaluate production topology and cutover | Separate production ADR and approval request | No implicit promotion from staging |

## 3. Required inventory fields

For each table, view, sequence, function and trigger, capture:

- object name, schema, owner and migration provenance;
- owning service and source-of-truth status;
- columns, types, nullability, defaults and generated values;
- primary/unique/foreign/check constraints and indexes;
- RLS enabled/forced state and every policy expression;
- table, column, sequence and function privileges, including inherited role membership;
- SQL call-sites, ORM models, read/write operation and transaction boundary;
- tenant identifier, principal binding, classification and retention;
- row count/size estimates where safe, without exporting sensitive row content;
- migration checksum and dependency order.

Never collect secrets, access tokens, raw customer content, or credential-bearing connection strings in the inventory artifact.

## 4. CI test topology

Use ephemeral PostgreSQL matching the supported major version. Create separate disposable databases or isolated schemas for each service test. Provision:

- an admin/migrator identity for setup, migration and catalog assertions;
- the exact runtime LOGIN identity for application repository tests;
- function-owner roles for SECURITY DEFINER tests;
- synthetic tenant/principal/resource fixtures only.

The test harness must fail closed if its target is not demonstrably disposable. Reject known shared staging/production host/project identifiers and require a CI-only marker/database name. Do not print full DSNs.

## 5. Verification matrix

| ID | Test | PASS condition |
|---|---|---|
| ENV-01 | Environment target guard | CI refuses shared staging and production targets |
| MIG-01 | Fresh install | All approved migrations apply in deterministic order |
| MIG-02 | Upgrade | Existing baseline upgrades without data loss or incompatible lockout |
| CAT-01 | Catalog ACL audit | Exact role attributes, memberships, ownership, grants and default privileges |
| ACL-01 | Cross-service denial | Unauthorized relation/function access denied |
| ACL-02 | Runtime DDL denial | Runtime cannot CREATE/ALTER/DROP objects or roles |
| TEN-01 | Tenant isolation | Cross-tenant read/write denied for all supported paths |
| AUTH-01 | Principal propagation | Exact issuer+subject and membership revision reach trusted authorization boundary |
| CP-01 | Function owner | Dedicated NOLOGIN owner, fixed search_path, correct EXECUTE grants, no runtime membership |
| CP-02 | Direct mutation denial | Policy/grant/approval/ledger direct writes denied where function-only boundary is intended |
| CP-03 | Zero side effects | After each denial, compare rows, state, ledger head, event count and hash |
| CP-04 | Atomic claim | Concurrent claims have one valid winner and preserve policy/grant/approval consistency |
| CP-05 | Reconciliation | UNKNOWN is not retried automatically; authoritative reconciliation is idempotent |
| IDEM-01 | Idempotency | Repeated command/event delivery does not duplicate protected effects |
| EVT-01 | Contract compatibility | Unsupported event/schema versions fail closed |
| PERF-01 | Pool/concurrency | Bounded connections, no connection exhaustion, measured latency under pilot load |
| REC-01 | Backup restore | Restore into isolated target succeeds and integrity checks pass |
| OBS-01 | Audit evidence | Security-relevant decisions and outcomes are traceable without secret leakage |

A test that was not executed is BLOCKED, never PASS. A test that cannot establish its target identity is BLOCKED. If a denied request executes its protected side effect, the suite fails.

## 6. Rollback and recovery

- Use additive/expand migrations first.
- Backfill with deterministic checkpoints and idempotent batches.
- Verify counts, checksums and application-level invariants before cutover.
- Keep old readers/writers compatible during the transition window.
- Roll application code back independently while retaining forward-compatible schema.
- Do not automatically drop columns, truncate tables, rewrite policy history or delete ledger records as a rollback action.
- For Control Plane failures, preserve committed events and reconcile external outcomes authoritatively.
- Test restore to a new isolated target before any shared staging data movement.

## 7. Required evidence bundle

Each implementation PR must attach:

1. target identity proof (project ref and database identity; secrets redacted);
2. migration list/checksums and before/after catalog snapshots;
3. runtime and migrator role attribute/membership/ACL reports;
4. positive and negative test logs with SQLSTATE and zero-side-effect assertions;
5. concurrency, idempotency and failure-injection results;
6. backup/restore receipt;
7. application compatibility and smoke-test results;
8. reviewer sign-off and exact residual BLOCKED items.

## 8. Current blockers from discovery

- Complete table-level ownership and SQL call-site inventory is not yet complete.
- Current `public` schema contains 22 tables; individual ownership must be established before namespace changes.
- No Outreach or Intelligence schema was observed in the current staging catalog.
- Intelligence's target persistence location needs an explicit owner decision.
- The dedicated Control Plane function-owner migration is in repository history but was not present in the staging migration snapshot; current staging functions were observed owned by `postgres`.
- Current Control Plane runtime direct writes to policy, grants and approvals remain a documented gap.
- CRM/Outreach/Intelligence runtime LOGIN identities and actual connection wiring have not been proven from a full end-to-end service audit.
- Backup/restore, runtime negative probes and cross-service isolation tests have not been executed for this proposed topology.

## 9. Completion rule

The discovery/design phase is complete only when the inventory and owner decisions are reviewed. Staging implementation starts only after a separate explicit approval. Production requires a separate architecture decision, risk review, and approval; successful staging is not production authorization.
