# ADR Proposal — NAEOS Hybrid Shared Database (Staging)

- **Status:** PROPOSED — NOT RATIFIED; documentation only
- **Date:** 2026-12-02
- **Decision scope:** NAEOS staging data architecture; service-to-service access only
- **Environment:** Supabase staging project identified as `naeos.db` (`kqmhpsftijskesjdovjm`); no production scope
- **Related:** PR #921, PR #920, PR #922; `ADR-PRODUCTION-CONTROL-PLANE-SUPABASE-PERSISTENCE.md`; `NAEOS-OUTREACH-SUPABASE-AUTH-IDENTITY-DECISION.md`; `REMOTE-EXECUTION-WP1D-SOURCE-AUDIT-GAP-REGISTER.md`

## 1. Context and verified discovery

The connected Supabase inventory and read-only PostgreSQL catalog inspection on 2026-12-02 identified:

- Project `naeos.db`, ref `kqmhpsftijskesjdovjm`, active/healthy, PostgreSQL 17.6, region Tokyo.
- PostgreSQL's current database name is `postgres`; `naeos.db` is the Supabase project label, not the database name.
- 23 migration-history entries were reported by the Supabase migration listing.
- Application tables were observed in `public` (22), `naeos_control_plane` (6), `naeos_identity` (7), and `recruitment` (4). These counts are a discovery snapshot, not a migration inventory guarantee.
- No `outreach` or `naeos_intelligence` application schema was observed in this project at discovery time.
- Existing non-login roles `naeos_control_plane_runtime`, `naeos_identity_runtime`, and `naeos_identity_admin` exist. The discovered service runtime role names for CRM, Outreach and Intelligence were not found.
- The Control Plane runtime has direct INSERT/UPDATE privileges on policy, active-policy, grant and approval relations as recorded in the WP1d gap register. The runtime can read ledger events but has no direct ledger mutation grant.
- The three Control Plane SECURITY DEFINER functions observed in staging were owned by `postgres`; the dedicated owner role from migration `20261201000100_control_plane_function_owner.sql` was not present in the staging catalog snapshot.

No migration, role, grant, schema, row, credential, Auth setting, or deployment was changed during discovery. Production project `naeos-crm-production` was not queried.

## 2. Problem

NAEOS needs shared operational data and stable cross-service identity without creating a shared superuser credential or allowing every service to read/write every service's tables. Control Plane data has a higher trust classification and must not inherit the compromise domain of ordinary operational services.

## 3. Proposed decision

Adopt a **hybrid, two-database staging topology** as the target architecture, subject to explicit maintainer ratification and infrastructure feasibility:

1. **Operational shared staging database** — retain the existing `naeos.db` project as the candidate home for CRM, Outreach, Identity/shared reference data, Intelligence (only after its owner approves the data contract), and operational audit data. Keep each domain in a separately owned schema or a separately owned logical namespace. Do not rename or relocate the existing `public` CRM tables as part of this ADR.
2. **Dedicated Control Plane staging database/project** — provision a separate staging database boundary for Control Plane policy, grants, approvals, execution ledger and associated functions. This is a proposed new resource, not an existing verified project. Its exact Supabase project, database name, region, network and backup settings must be selected only after an explicit provisioning approval.
3. **Service-to-service access only** — no direct database credentials for end-user clients, customers, or general team members. Human access is through authenticated service APIs and controlled administrative workflows.
4. **No cross-database SQL assumptions** — PostgreSQL foreign keys and transactions do not span the two databases. Cross-boundary operations use authenticated service APIs or an explicitly designed asynchronous event/command contract with idempotency and reconciliation.

This is a staging-only proposal. It does not amend the accepted production persistence ADR, authorize a production topology change, or authorize creation of a Supabase project.

## 4. Data ownership and placement

| Domain | Proposed location | Owner | Cross-domain access |
|---|---|---|---|
| CRM operational records | Operational staging; current `public` namespace retained during transition | CRM service | Through CRM API or explicitly published minimal read contract |
| Outreach prospects and campaigns | Operational staging, proposed `outreach` schema | Outreach service | Through Outreach API; CRM data is not directly writable |
| Identity, organizations, memberships, workspaces | Operational staging, existing `naeos_identity` schema | Identity service | Narrow principal/membership resolution API or vetted read-only contract |
| Shared reference data | Operational staging, proposed `shared` schema | Platform data owner | Explicit read-only grants/views; no catch-all shared write role |
| Intelligence persistence | Operational staging only after schema/data ownership review | Intelligence service | API/event contract; no implicit access to CRM or Control Plane |
| Recruitment | Existing `recruitment` namespace pending owner review | Recruitment service | No implied access for unrelated services |
| Control Plane policy/grants/approvals/ledger | Dedicated Control Plane staging database | Control Plane | Authenticated API only; no direct SQL access from other services |
| Operational audit | Operational staging, proposed `audit` schema if data classification permits | Platform/security | Append-only writer interfaces and restricted readers |
| Control Plane security ledger | Dedicated Control Plane database | Control Plane | Dedicated functions and narrowly scoped runtime role |

Schema names and locations are proposed. The existing `public` schema is not renamed or moved in this proposal. An owner must be assigned to every table before any data movement.

## 5. Trust boundaries and role model

Create distinct LOGIN roles only when an application connection path is verified. Separate non-login privilege roles from LOGIN identities where supported by the deployment model. Candidate roles:

- `naeos_migrator`: migration-only; no application runtime use.
- `crm_runtime`, `outreach_runtime`, `intelligence_runtime`: service-scoped operational runtime identities.
- `identity_runtime`: only the minimum identity lookup/write operations required by the identity service.
- `control_plane_runtime`: dedicated to the isolated Control Plane database.
- `naeos_auditor`: read-only, time-bounded audit access when needed.
- `naeos_admin`: controlled human administration; not an application credential.

Role names are design candidates, not instructions to create them. Never reuse `postgres`, a migration credential, or Supabase `service_role` as a permanent shared runtime identity. Do not grant service roles membership in each other or in owner/migrator roles. Revoke unneeded `PUBLIC` privileges and define default privileges for future objects.

Supabase RLS is an additional row boundary for exposed API roles; it does not replace service authentication, authorization, or SQL grants. Database runtime roles must not rely on permissive `USING (TRUE)` policies as an authorization boundary.

## 6. Control Plane requirements

The Control Plane database must preserve the guarantees already described in PR #921 and the WP1d source audit:

- Policy versions remain immutable; active-policy changes are atomic and monotonic.
- Grant creation/revocation retains a database-enforced uniqueness/concurrency contract.
- Approval issue/transition/consume operations prove actor/approver authorization at a trusted boundary.
- Ledger events remain append-only; ledger head and events are mutated only through narrowly scoped SECURITY DEFINER functions owned by a dedicated NOLOGIN, NOINHERIT, non-superuser, non-BYPASSRLS role with pinned `search_path`.
- Runtime is not a member of the function-owner role and cannot mutate ledger tables directly.
- `ClaimExecution` retains its atomic transaction/locking behavior across active policy, grant, approval consumption and execution-intent append.
- Reconciliation is authoritative, idempotent, and does not turn UNKNOWN outcomes into automatic retries.
- Every denied direct mutation test proves no row, ledger head, hash, or approval-state side effect occurred.

Do not copy the current staging grants blindly. The observed staging function ownership and direct policy/grant/approval writes are gaps to close, not an approved baseline.

## 7. Cross-service contract

Use service APIs for commands and sensitive reads. If asynchronous integration is needed, define a versioned event envelope containing at minimum:

- `event_id` with a documented uniqueness scope;
- `event_type` and schema version;
- issuer/service identity and tenant/workspace scope where applicable;
- aggregate/resource ID and aggregate version;
- occurred-at and recorded-at timestamps;
- correlation and causation IDs;
- canonical payload digest and provenance metadata;
- idempotency key and replay policy.

Consumers must reject unsupported schema versions and invalid tenant scope. Delivery is at-least-once unless a stronger guarantee is explicitly implemented; consumers must be idempotent. No distributed transaction is implied. For workflows crossing the operational and Control Plane databases, use an explicit state machine, outbox/inbox or equivalent durable handoff, and authoritative reconciliation.

## 8. Migration and rollout principles

- Inventory before designing DDL. Do not infer source-of-truth from schema names or application configuration labels.
- Do not move or rename CRM's existing `public` tables in the first integration increment.
- Introduce service-specific roles and schemas additively, after owner and SQL-call-site review.
- Use expand → migrate/backfill → verify → cut over → contract. No destructive cleanup in the same change as initial cutover.
- Migrations must be forward-compatible and have a tested recovery plan. Ledger/policy/approval history must never be truncated or rewritten for rollback.
- Use separate disposable PostgreSQL databases for CI admin/runtime positive and negative tests.
- Never use shared staging or production credentials in tests.
- Confirm backup and restore capability before any staging data movement.

## 9. Explicit non-goals

This proposal does not authorize:

- creating or deleting a Supabase project/database;
- applying or editing SQL migrations;
- creating, altering, or dropping roles, grants, RLS policies, schemas, tables, functions, triggers, or data;
- changing Supabase Auth settings, OAuth clients, hooks, JWT keys or secrets;
- migrating, copying, backfilling, or deleting data;
- modifying production project `naeos-crm-production` or production database `crm-naeos`;
- changing deployment, environment variables, DNS, network, or application runtime configuration;
- enabling customer or direct human database access.

## 10. Ratification questions

The following decisions remain open and block implementation:

1. Confirm the owner and source-of-truth of each existing `public` table, including any non-CRM tables.
2. Confirm whether Intelligence data belongs in the operational shared database or requires a separate database.
3. Confirm the exact dedicated Control Plane staging project/database and its operational owner.
4. Confirm whether Recruitment remains in the operational database and which service owns its schema.
5. Approve the event/API contract and tenant identifier semantics for cross-service integration.
6. Approve retention, backup/PITR, restore objectives and region requirements for both staging databases.

## 11. Acceptance criteria

This ADR may be marked accepted only when maintainers approve the open decisions and the companion artifacts are reviewed. Implementation is ready for a separate approval only when:

- a table-level data ownership inventory is complete;
- every service has an explicit runtime/migrator identity and least-privilege ACL matrix;
- cross-service contracts are versioned and tested;
- Control Plane isolation and database-side mutation boundaries are proven;
- disposable PostgreSQL tests cover positive paths, denied operations and zero side effects;
- backup/restore and recovery drills are demonstrated;
- staging target identity and production separation are enforced by preflight checks.

**Current disposition:** architecture proposal prepared; no infrastructure or database change authorized or performed.
