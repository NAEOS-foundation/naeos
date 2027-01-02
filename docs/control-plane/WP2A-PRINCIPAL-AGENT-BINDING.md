# WP2A — Canonical Identity and Principal-to-Agent Binding

**Status:** Ratified baseline; WP2B implementation in progress  
**Ratification:** Explicit project-owner approval recorded 2026-12-19  
**Scope:** Canonical principal identity and read-only principal-to-agent binding resolution

## Ratified decisions

1. Stable principal key:
   `(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`.
2. `profile_version` is provenance, recorded as `profile_version_at_binding`; it is not part of the stable key.
3. A principal may have multiple agent bindings. Every request must resolve the exact requested `agent_id`.
4. An `agent_id` supplied by a caller is only a target selector and never proof of authority.
5. Runtime code must not create, activate, suspend, or revoke its own bindings.
6. Binding records are separate from organization/workspace membership records.

## WP2B implementation boundary

The first implementation slice adds:
- a read-only `PrincipalBindingRepository` contract;
- a PostgreSQL resolver that accepts only `api.CanonicalPrincipal` and an exact agent ID;
- an additive table with a partial unique index for live bindings;
- SELECT-only runtime access to the new table.

The resolver fails closed for invalid principal data, invalid target IDs, missing rows, inactive rows, ambiguous rows, and database errors. It does not infer principal kind, normalize identifiers, or fall back to organization membership.

## Explicitly not implemented

- No binding creation or lifecycle administration.
- No bootstrap or operator authority workflow.
- No production runtime wiring or protected-route cutover.
- No organization membership migration or inferred backfill.
- No staging/production migration execution.
- No change to existing JWT issuer configuration.
- No merge, deployment, or release authorization.

## Required next gates

1. Complete repository tests for active, suspended, missing, ambiguous, revoked/history, and database-error behavior.
2. Wire the profiled canonical-principal adapter only after a separate runtime composition review.
3. Add shadow-resolution telemetry without logging tokens or sensitive claims.
4. Run disposable PostgreSQL integration tests, including RLS and runtime-role negative tests.
5. Obtain independent security review and explicit operator approval before any shared database migration or route cutover.
