# WP2D Membership Authority Ratification

**Status:** RATIFIED — architecture and local/branch implementation authorized  
**Ratified:** 2026-12-25  
**Authority:** Explicit project-owner confirmation in the NAEOS engineering conversation  
**Related:** WP2D-MEMBERSHIP-AUTHORITY-DECISION-v0.1.md; WP2B identity contract; PRR #990; PR #1005.

## 1. Ratified decisions

The project owner ratifies all ten WP2D clauses with the following binding decisions:

1. **Unified logical authority:** NAEOS has one logical membership authority and one resolver contract. Human, service, and workload principals may use distinct identity and membership backends. Unified does not require one physical table or a common subject representation.
2. **Canonical binding:** principal identity is bound using exact issuer + subject + principal_kind, with explicit, validated, collision-safe mapping. No arbitrary UUID casts, implicit subject transformations, or request-body tenant authority.
3. **Tenant hierarchy:** organization is the primary tenant boundary. Workspace is subordinate and requires separate verification; organization membership does not automatically grant workspace access.
4. **Freshness:** maximum membership snapshot age is 60 seconds. Expired, incomplete, stale, or unverifiable snapshots are rejected.
5. **Immediate revocation:** after authoritative revocation is confirmed, every subsequent authorization decision must observe the current revoked state and deny. Cache invalidation is required; older revisions must never resurrect access. This does not retroactively stop an operation already in progress.
6. **High-risk actions:** require a fresh authority check, without relying on ordinary membership cache.
7. **Separation of concerns:** membership facts are distinct from action-specific capability and policy decisions.
8. **Authorization evidence:** decisions must be traceable to principal, tenant, membership revision, authority source, trusted profile, capability, decision, evaluation time, and correlation ID.
9. **Implementation scope:** local/branch implementation and isolated tests, including ephemeral PostgreSQL, are authorized. Shared staging/production database connection or mutation, migration execution against shared environments, credential/role/configuration changes, deployment, protected endpoint activation, provider execution, and retries are not authorized. Merge requires its own review and gates.
10. **Acceptance:** tests must cover identity binding, tenant isolation, workspace authorization, freshness, revocation, cache invalidation, fail-closed behavior, high-risk fresh checks, and pre-handler audit evidence.

## 2. Clarification of immediate revocation

“Immediate” means no subsequent authorization decision may rely on a membership state known to be revoked after the authoritative revocation confirmation has been observed. It is not a claim of zero network propagation latency before the authority publishes or exposes the revocation. The implementation must establish and test the notification/invalidation path and expose measurable propagation evidence. If the authority cannot establish current status, the resolver fails closed.

Long-running operations require a separate cancellation/revalidation mechanism; revocation cannot retroactively undo an already-started side effect.

## 3. Unified authority architecture

The unified authority is a logical NAEOS control boundary, not a mandate for a single physical identity schema:

- Human principal: may integrate with the existing Supabase identity foundation only after source, issuer binding, deployment state, grants, RLS, and revision/freshness behavior are audited.
- Service principal: requires a server-managed service identity/membership backend and resolver path.
- Workload principal: requires a workload-specific identity/membership backend, provisioning, ownership, rotation, and revocation controls.

All three paths must normalize into the same opaque, validated membership result contract. Unsupported, ambiguous, or unconfigured principal kinds fail closed. No principal class inherits another class's membership.

## 4. Implementation authorization and explicit exclusions

Authorized now:
- repository-local and branch-scoped Go implementation;
- narrowly scoped adapters and resolver interfaces;
- isolated unit, integration, concurrency, and security tests;
- ephemeral PostgreSQL schema/migrations and role-separated test fixtures;
- documentation and CI changes scoped to isolated verification.

Not authorized:
- connecting to, inspecting through credentials, or mutating shared staging/production databases;
- applying migrations to shared environments;
- modifying production credentials, role grants, issuer/profile secrets, or deployment configuration;
- deployment, protected endpoint activation, provider dispatch/execution, or retry;
- merging without separate review, CI, DCO, and production-readiness gates.

## 5. Required implementation properties

The implementation must:
- resolve canonical principal only from the profiled trusted identity adapter; F-01 remains open until production wiring is separately proven;
- provide one resolver contract with backend-specific adapters;
- bind every result to exact principal kind, issuer, subject, organization, and optional workspace;
- carry authority source, membership ID, monotonic revision, status, resolved_at, and valid_until;
- enforce a maximum 60-second snapshot age and reject stale/unknown revisions;
- provide active revocation invalidation; if freshness cannot be established, deny;
- require fresh checks for high-risk actions;
- keep membership facts separate from policy/capability evaluation;
- persist/emit authorization evidence before protected handler entry;
- avoid holding DB transactions across adapter/provider dispatch.

## 6. Acceptance and evidence

Minimum acceptance tests:
- canonical issuer/subject/principal-kind binding and collision resistance;
- human mapping without arbitrary UUID casts;
- service/workload backend isolation and no cross-class inheritance;
- organization and workspace boundary enforcement;
- snapshot expiry at and beyond 60 seconds;
- revocation invalidation, stale revision rejection, and outage behavior;
- high-risk fresh-check enforcement;
- audit evidence ordering before protected handler execution;
- cross-tenant isolation and fail-closed behavior;
- concurrent revision/invalidation races using independent connections/processes where applicable.

The implementation report must include test names/results, exact commit SHA, DCO, CI evidence, residual risks, and proof that no shared environment was touched.

## 7. Gate disposition

This ratification authorizes implementation in local/branch and isolated test environments only. It does not close F-01, F-09, INV-04, or any other PRR gate. NAEOS production readiness remains **NO-GO** until all applicable gates pass and release approval is separately recorded.
