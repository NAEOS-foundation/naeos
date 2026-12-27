# WP2E — Membership Authority Adapter Design Notes v0.1

- Status: implementation design, not production authorization
- Date: 2026-12-25
- Ratified baseline: WP2D
- Scope: local/branch implementation only

## 1. Contract boundary

The shared `internal/membership` package resolves membership facts for an already verified opaque `api.CanonicalPrincipal` and a server-selected tenant scope. It does not authenticate credentials, choose a tenant from request input, grant capabilities, or authorize resource access.

The authority is logically unified while backends remain principal-kind specific:
- Human: provider-linked human identity and organization/workspace membership backend.
- Service: server-managed service-principal registry and scoped memberships.
- Workload: server-managed workload identity registry and scoped memberships.

All adapters must return the same canonical snapshot contract. A backend is selected from the verified principal kind and trusted profile, never from request fields.

## 2. Tenant hierarchy semantics

A requested scope contains an organization and optionally a workspace. A snapshot's own `WorkspaceID` represents the scope at which that membership exists:
- Empty `WorkspaceID`: organization-scoped membership.
- Non-empty `WorkspaceID`: membership for exactly that workspace.

An organization-scoped membership is a parent-scope fact and may be considered when resolving a workspace request. A workspace-scoped membership cannot satisfy a different workspace request. This is a membership-scope relation only; it does not automatically inherit roles or capabilities. Policy evaluation must independently decide which capabilities apply at organization or workspace scope, including explicit denies and resource ownership.

A resolver must return the authoritative effective membership facts needed for the requested scope. It must not combine grants across scopes without an explicit policy rule, and must not treat a workspace membership as organization-wide.

## 3. Freshness and immediate revocation

The 60-second snapshot age is a maximum cache/freshness ceiling, not permission to delay revocation for 60 seconds.

To satisfy the ratified immediate-revocation target, an implementation must:
1. Maintain a monotonically increasing membership revision/revocation generation at the authoritative backend.
2. Publish invalidation on every membership revoke, suspend, tenant suspend, principal disable, and profile trust disable/rotation event.
3. Invalidate matching cache entries across all instances before a revoked principal can be accepted again.
4. Fail closed when invalidation stream health, revision continuity, or authoritative state cannot be established.
5. For high-risk operations, bypass cached snapshots and perform a fresh authoritative membership and policy resolution immediately before the protected action.
6. Bind the authorization decision/evidence to the exact membership revision and principal profile version used.

A process-local cache alone cannot satisfy immediate revocation across multiple instances. A polling-only 60-second cache also cannot satisfy the immediate target. If a distributed invalidation mechanism is unavailable or unhealthy, affected authorization requests must fail closed rather than continue using potentially revoked state.

The exact distributed invalidation transport and operational SLO must be selected and tested before any production wiring. The 60-second maximum remains in force for ordinary cached snapshots.

## 4. Trusted profile lifecycle

The existing immutable `TokenProfileRegistry` is a suitable in-process trust primitive, but production currently wires the legacy `NewJWKSValidator` path and does not load a versioned profile registry. F-01 remains open.

A future composition root must load versioned profiles only from deployment-controlled configuration or secret management, validate issuer/audience/JWKS trust-anchor equality, enforce allowed algorithms and principal kind/subject semantics, and support overlap/retirement of profile versions without request-controlled profile selection. Rotation and disable events must invalidate sessions/snapshots tied to retired profile versions. No profile reload endpoint or mutable request-time registry is allowed.

## 5. Adapter acceptance gates

Before an adapter is wired into a protected handler, tests must prove:
- Exact issuer + subject + principal kind + profile ID/version binding.
- No identity collision across issuers.
- Human provider UUID mapping is explicit and cannot rewrite the canonical subject.
- Service and workload identities are opaque strings; never cast arbitrary subjects to UUID.
- Organization parent membership can be resolved for a workspace request without implicit capability inheritance.
- Workspace membership cannot escape its workspace or organization.
- Suspended organization/workspace and inactive/revoked membership fail closed.
- Revision monotonicity and cross-instance invalidation under concurrent revocation.
- Snapshot age greater than 60 seconds is rejected.
- High-risk operations always perform a fresh authoritative read.
- Resolver outage, timeout, malformed result, stale revision, and invalidation stream failure fail closed.
- Authorization decision evidence records principal issuer/subject, principal kind, profile ID/version, tenant scope, membership ID/revision, policy revision, and outcome.
- Durable authorization evidence is committed before a protected handler/provider side effect can proceed.

## 6. Current implementation status

Implemented in the WP2E branch:
- Backend-neutral `Resolver`, `Scope`, and `Snapshot` contract.
- Principal/profile binding and 60-second freshness enforcement.
- Active/inactive/revoked status handling.
- Organization-to-workspace membership-scope relation, without capability inheritance.
- Unit tests for principal, tenant, revision, status, provenance, expiry, and hierarchy invariants.

Not implemented:
- Human, service, or workload backend adapters.
- Distributed revocation/invalidation transport.
- Trusted profile configuration loader/rotation.
- Production Control Plane canonical-principal wiring (F-01).
- Durable authorization-decision audit-before-handler gate (F-09).
- Protected endpoint integration or provider dispatch.
- SQL migrations or shared database access.

No staging/production database was accessed or changed. No deployment, endpoint activation, provider execution, or retry was performed. Production remains NO-GO.
