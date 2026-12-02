# NAEOS Hybrid Staging — Role and Access Matrix

**Status:** Proposed; no grants or roles are created by this document  
**Scope:** Staging services only; no customer/direct database access  
**Companion:** [Hybrid Shared Database ADR](ADR-NAEOS-HYBRID-SHARED-DATABASE-STAGING.md)

## 1. Role design

Separate LOGIN identities from non-login privilege groups where practical. The names below are candidates and must be reconciled with actual application connection behavior before provisioning.

| Candidate identity | Operational DB | Control Plane DB | Purpose |
|---|---:|---:|---|
| `crm_runtime` | CRM-owned objects only | None | CRM application runtime |
| `outreach_runtime` | Outreach-owned objects + explicitly published read contracts | None | Outreach application runtime |
| `identity_runtime` | Identity-owned objects + narrowly scoped resolver functions | None | Identity/membership resolution |
| `intelligence_runtime` | Intelligence-owned objects + explicit read contracts | None | Intelligence persistence |
| `operational_audit_writer` | Append-only audit interface | None | Write operational audit envelope |
| `control_plane_runtime` | None | Control Plane runtime objects/functions only | Policy/authorization/ledger execution |
| `naeos_migrator` | Migration scope only | Migration scope only | Schema deployment, never application runtime |
| `naeos_auditor` | Read-only, time-bounded | Read-only, time-bounded | Audits and catalog evidence |
| `naeos_admin` | Controlled admin | Controlled admin | Break-glass administration, not app runtime |

A service must not receive another service's LOGIN credential. If a shared non-login group is used, it must not allow a runtime to SET ROLE into another domain's privilege group.

## 2. Operation matrix

Legend: **OWN** = only the owning service, within explicitly granted tables/functions; **API** = call the owning service's authenticated API; **RO-VIEW** = narrowly scoped, read-only view/function with explicit columns and tenant scope; **DENY** = no direct database access.

| Data domain | CRM | Outreach | Identity | Intelligence | Control Plane |
|---|---|---|---|---|---|
| CRM operational tables | OWN | API / RO-VIEW | DENY | API / RO-VIEW | DENY |
| Outreach operational tables | API / RO-VIEW | OWN | DENY | API / RO-VIEW | DENY |
| Identity organizations/memberships | API / RO-VIEW | API / RO-VIEW | OWN | API / RO-VIEW | API / RO-VIEW |
| Shared reference data | RO-VIEW | RO-VIEW | OWN only if designated owner | RO-VIEW | DENY |
| Intelligence runs/artifacts | DENY | DENY | DENY | OWN | DENY |
| Operational audit | Append-only interface | Append-only interface | Append-only interface | Append-only interface | Separate audit path |
| Control Plane policies/grants/approvals | DENY | DENY | DENY | DENY | OWN through authorized boundary |
| Control Plane ledger/head | DENY | DENY | DENY | DENY | Read via approved functions; append/reconcile via approved functions |

This matrix intentionally prefers service APIs over direct SQL reads. A RO-VIEW contract is permitted only after data minimization, tenant filtering, freshness, and revocation semantics are specified and tested.

## 3. Required PostgreSQL role attributes

For all service runtime LOGIN roles:

- `NOSUPERUSER`, `NOCREATEDB`, `NOCREATEROLE`, `NOREPLICATION`, `NOBYPASSRLS`.
- No ownership of application schemas, tables, sequences, or SECURITY DEFINER functions.
- No membership in migrator, administrator, function-owner, or another service runtime role.
- No direct `CREATE` on application schemas; no DDL in runtime paths.
- No default access to `PUBLIC` objects beyond required PostgreSQL behavior.
- Schema `USAGE` and object grants are explicit and scoped.
- Sequence privileges are granted only where required by actual insert paths.
- Default privileges are configured by the object-owning migration role so future tables do not accidentally become broadly accessible.

For migration roles:

- Credentials are separate from runtime secrets.
- Access is restricted to migration workflows and approved staging targets.
- No migration credential is stored in application runtime configuration.
- CI migrations use disposable databases, not shared staging.

## 4. Control Plane special controls

The Control Plane database must have a dedicated function owner role with:

- NOLOGIN, NOINHERIT, NOSUPERUSER, NOCREATEDB, NOCREATEROLE, NOREPLICATION, NOBYPASSRLS;
- ownership only of the intended SECURITY DEFINER functions;
- narrowly scoped table privileges required by those functions;
- fixed safe `search_path` (currently expected to be pinned to `pg_catalog` with fully qualified object references);
- no runtime membership and no broad schema/table ownership.

The runtime role must not have direct INSERT/UPDATE/DELETE access to policy, active-policy, grant, approval or ledger tables unless a reviewed design proves the operation is safe and unavoidable. Preferred design is function/API-only mutation with actor/principal authorization and transaction semantics enforced at the trusted boundary.

The staging catalog discovery observed a gap: the dedicated function owner role was absent and the three functions were owned by `postgres`. The migration from PR #921 is present in the repository but was not present in the staging migration history snapshot. This must be resolved through a separate migration proposal and disposable tests before any grant reduction.

## 5. Supabase-specific boundary

- Supabase `anon` and `authenticated` roles are not service runtime identities.
- Do not expose private schemas through PostgREST unless a deliberate API contract requires it.
- RLS policies must be tenant-aware and operation-specific where applicable; `USING (TRUE)` / `WITH CHECK (TRUE)` is not a tenant isolation policy.
- `service_role` bypasses RLS and must not be used as a permanent shared service credential.
- Do not put secrets or privileged database credentials in frontend code.
- Verify actual Auth/JWT issuer, audience, signing mode and claim contract before enabling protected routes.

## 6. Required negative tests

Every denied operation must assert both SQLSTATE/denial and unchanged state:

1. CRM runtime reads/writes Outreach tables → denied.
2. Outreach runtime writes CRM tables → denied.
3. Intelligence runtime writes Identity or CRM tables → denied.
4. Any operational runtime reads or writes Control Plane tables → denied.
5. Runtime executes DDL, CREATE ROLE, ALTER ROLE, SET ROLE to owner/migrator → denied.
6. Runtime directly mutates ledger events/head → denied.
7. Control Plane runtime directly changes policy/grant/approval state outside approved functions → denied.
8. Cross-tenant reads/writes with a valid principal but wrong tenant → denied.
9. Missing/expired/revoked identity or membership → denied before protected handler/SQL mutation.
10. Function invocation with invalid actor, tenant, idempotency key or unsupported contract version → denied with zero side effects.

Positive tests must prove each service still performs its own supported read/write paths using its actual runtime LOGIN identity, not an administrator connection.

## 7. Verification status

This is a target access policy, not a report that the current database satisfies it. Role provisioning and privilege changes remain unauthorized until the ADR is ratified, the table inventory is complete, and a separate staging execution plan is approved.
