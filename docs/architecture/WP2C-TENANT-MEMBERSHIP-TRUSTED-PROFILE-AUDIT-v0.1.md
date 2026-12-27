# WP2C Tenant Membership and Trusted Profile Audit v0.1

**Status:** Read-only source audit  
**Audit base:** `main` at `0d99a48456191df5d3c28431159ce79af7d34418`  
**Related:** WP2 ratified persistence baseline; WP2A repository/caller map; WP2B API/identity contract; identity audit F-01; PRR #990.

## 1. Executive result

The repository contains useful identity and tenant foundations, but the audit did not identify a production-ready, wired tenant membership resolver that accepts the WP2 canonical principal and returns a versioned, tenant-scoped membership snapshot.

The available pieces are:
1. Immutable `identity.TokenProfileRegistry` and `api.ProfiledJWKSValidator`, which are real tested primitives but not wired into the production Control Plane.
2. A Supabase SQL identity/tenant foundation migration with organization/workspace/membership/role tables, RLS and role separation. It is explicitly documented as an isolated staging-rehearsal code artifact, not applied/verified production state.
3. An in-memory `internal/multitenant.Workspace` membership helper, which is not durable, issuer-qualified, profile-aware, or suitable as production authority.
4. An Outreach `MembershipResolver` interface and middleware, but no concrete authoritative resolver implementation was found; its identity contract is issuer+subject only and it is not the WP2 Control Plane invocation path.

**Conclusion:** tenant membership authority remains an unresolved WP2 dependency. Do not wire WP2 to an assumed source or treat the SQL migration as proof that a live membership authority is available.

## 2. Trusted profile registry

### 2.1 What exists

`internal/identity/token_profile.go` defines:
- profile ID and monotonically versioned profile version;
- exact issuer and audience;
- JWKS URL and explicit RS256/ES256 allowlist;
- principal kind (human, service, workload);
- subject semantics;
- client-ID rule;
- active flag and validity window.

`TokenProfileRegistry` is immutable after construction. It rejects duplicate profile ID/version and duplicate active issuer/audience profiles. `Resolve` requires an exact issuer/audience match and exactly one active profile in its validity window.

`internal/api/identity_adapter.go` defines opaque `CanonicalPrincipal` with unexported fields and accessors for issuer, audience, profile ID/version, principal kind, subject ID, client ID, and subject semantics. `ProfiledJWKSValidator.ValidateAndResolvePrincipal` validates the raw bearer credential, resolves the pinned registry, checks that profile trust anchors match the configured JWKS validator, and enforces algorithm/client-ID/subject semantics.

### 2.2 Wiring and configuration gap

`internal/controlplane/production_auth.go` still exposes `ProductionIdentityConfig` with issuer, audience, and JWKS URL only. `ConfigureIdentity` constructs `api.NewJWKSValidator`, warms it, and stores the legacy raw-claims validator. Protected handlers consume raw validated claims and derive actor attribution from `claims.Sub`.

The source audit did not find production configuration loading that constructs a trusted `TokenProfileRegistry` and `ProfiledJWKSValidator` for this Control Plane. The identity audit already records F-01 open.

Do not create a synthetic profile, assume an issuer/audience, or copy test fixtures into deployment configuration. Before F-01 can close, establish the authoritative profile source, immutable deployment loading, activation/expiry and rollback semantics, JWKS key rotation/revocation behavior, and production composition tests.

## 3. Tenant membership source

### 3.1 SQL identity foundation

`supabase/migrations/20261115193000_unified_identity_tenant_foundation.sql` defines `naeos_identity.organizations`, `workspaces`, `memberships`, `role_definitions`, `role_capabilities`, `role_assignments`, and append-only `audit_events`.

Observed useful properties:
- membership includes issuer, subject-like user ID, status (active/suspended/invited/revoked), organization and optional workspace;
- membership tenant/principal scope is immutable after insert;
- organization/workspace status is checked;
- role assignment scope is guarded;
- RLS policies scope reads using transaction-local `naeos.organization_id`, `naeos.workspace_id`, `naeos.issuer`, and `naeos.subject`;
- browser roles and Supabase `service_role` are explicitly excluded from schema access;
- separate non-login runtime/admin group roles are defined, with runtime DDL not intended;
- audit events are protected against UPDATE/DELETE.

The migration header states this is a code artifact for isolated staging rehearsal and must not be applied to production before backup, rollback, security-test, and approval gates. This audit did not connect to Supabase, inspect remote migration history, or establish whether the migration is applied anywhere.

### 3.2 Important identity type mismatch

The SQL `memberships.user_id` column is UUID, and the RLS policies cast `current_setting('naeos.subject')` to UUID. The schema comment describes provider users/human principals and says human principals are issuer-qualified externally.

WP2 canonical identity supports principal kinds human, service, and workload, with subject semantics selected by trusted profile. JWT `sub` is an opaque string and is not guaranteed to be a UUID for service/workload principals.

Therefore this SQL membership model cannot be assumed to resolve every WP2 canonical principal. A design decision is required:
- constrain this particular membership authority explicitly to human UUID subjects and define a separate service/workload membership authority; or
- introduce a reviewed, collision-safe issuer+subject binding model that supports opaque subject strings across principal kinds.

Do not cast arbitrary JWT subjects to UUID or silently transform issuer+subject into a different identity. Any schema change requires a separate migration review and approval.

### 3.3 No resolver implementation found

Repository search found no concrete Go membership resolver that queries `naeos_identity.memberships`, verifies active organization/workspace state and role capabilities, and returns a versioned snapshot with source/revision/freshness metadata.

The Outreach service contains an injected `MembershipResolver` interface and fail-closed middleware. The middleware currently maps resolver errors to HTTP 403 and has no durable authorization-audit-before-handler gate; it is a separate service boundary and not a ready WP2 Control Plane resolver. Its interface accepts issuer-qualified principal and organization/workspace selectors but no revision/freshness contract itself.

The in-memory `internal/multitenant.Workspace` uses process-local maps keyed by tenant and user ID, has no issuer/profile binding or durable revision, and is not suitable for cross-process authorization.

## 4. Authority and trust conclusions

- A verified JWT proves token authenticity under a trusted issuer/profile; it does not prove tenant membership.
- A membership row alone does not prove the principal is currently authorized for a particular capability; active tenant/workspace, active membership, role assignments, capability grants/denies, policy version, and freshness must be evaluated.
- A tenant ID from a request is only a selector. It cannot establish membership or authority.
- Missing membership is a DENY only when an authoritative resolver successfully proves absence. Resolver timeout, stale snapshot, ambiguous identity mapping, or source failure is INDETERMINATE and fails closed.
- Supabase schema code does not prove live deployment, correct role grants, current data, or operational revocation latency.
- The existing profile registry is immutable in memory but no production source/loading/rotation contract was found in the Control Plane composition.

## 5. Required decisions before WP2 implementation

1. **Principal classes:** Is WP2 invocation membership for human, service, and workload principals, or are there separate authorities per principal kind?
2. **Human subject binding:** If the Supabase identity schema remains human-only, specify the trusted mapping from canonical issuer+UUID subject to `memberships.issuer/user_id`, including provider project and account-linking lifecycle.
3. **Service/workload authority:** Name the authoritative registry/resolver, stable subject semantics, provisioning/revocation owner, and version/freshness source; otherwise reject these principal kinds for tenant-scoped invocation.
4. **Tenant hierarchy:** Define whether invocation tenant scope means organization only, workspace, or both, and how organization-level membership may authorize workspace-scoped capabilities.
5. **Resolver result:** Define membership revision, source identifier, resolved_at, valid_until/max age, status, grants/explicit denies, and stale/revoked behavior.
6. **Profile operations:** Define trusted profile configuration source, review/rollout/rollback, version pinning, key rotation, and revocation.
7. **Database authority:** Confirm whether the existing SQL identity foundation is the selected membership source, then separately review its schema types, runtime/admin role grants, RLS transaction-local context, and deployment state.

Until these decisions are approved, WP2 repository methods must require a validated membership scope produced by an injected resolver but no production resolver should be wired.

## 6. Recommended safe design posture

- Keep `CanonicalPrincipal` as the identity-only result of cryptographic validation and trusted profile resolution.
- Add no public constructor that turns arbitrary strings into a trusted tenant scope.
- Define a separate opaque `ValidatedMembership`/scope result that can only be produced by the approved resolver boundary.
- Bind the invocation aggregate and idempotency namespace to tenant + exact verified issuer + exact verified subject.
- Carry profile provenance and membership revision/source/freshness as audit provenance.
- Fail closed on unknown principal kind, unhandled subject semantics, missing membership, ambiguous mapping, stale snapshot, or unavailable resolver.
- Keep the Supabase schema migration as unverified deployment artifact until a separately approved environment audit is performed.

## 7. Non-authorization and gate status

This document records source inspection only. No Supabase/remote database connection, migration execution, schema or credential change, identity-provider call, code/test/workflow change, deployment, route activation, or provider execution was performed.

F-01 remains **OPEN**. Tenant membership authority remains **UNRESOLVED**. WP2 implementation remains gated on the decisions above. Production remains **NO-GO**.
