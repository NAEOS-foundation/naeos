# WP2D Membership Authority Decision Record v0.1

**Status:** PROPOSED — not ratified; design-only  
**Decision owner:** Project owner  
**Related:** PR #1005; WP2A repository/caller map; WP2B API/identity contract; WP2C tenant membership/trusted profile audit; F-01; PRR #990.  
**Decision boundary:** This record proposes a safe authority model. It does not select or activate a live membership source, approve schema changes, or authorize implementation.

## 1. Problem statement

WP2 requires a trusted, tenant-scoped membership result before creating or accessing an invocation. A verified JWT establishes a canonical principal under a trusted issuer/profile; it does not establish organization or workspace membership.

The repository audit found:
- the production Control Plane still wires the legacy raw-claims JWT validator (F-01 remains open);
- the Supabase identity foundation migration is an isolated staging-rehearsal artifact, not evidence of a live or approved authority;
- its membership subject column and RLS subject cast are UUID-oriented;
- canonical NAEOS principals include human, service, and workload kinds with opaque subject semantics;
- no concrete, production-ready Go membership resolver with revision/freshness/revocation semantics was found.

The authority model must distinguish principal classes and must not infer membership from request-body tenant IDs, JWT claims, an unverified migration, or process-local maps.

## 2. Decision options

### Option A — One UUID-only human membership authority

Use the existing Supabase identity foundation only for human principals whose verified issuer+subject has an explicitly pinned mapping to the UUID memberships.user_id record. Service and workload principals are not silently coerced into UUIDs; they remain unsupported for tenant-scoped invocation until a separate authority is approved.

**Advantages:** smallest change; preserves the existing human-oriented schema; avoids widening identity semantics prematurely.

**Risks/dependencies:** requires a reviewed issuer/provider-project binding and account-linking lifecycle; still requires proof of schema grants, RLS context, live deployment state, resolver implementation, and revocation freshness. Does not provide service/workload membership.

### Option B — Unified issuer+opaque-subject membership authority

Adopt a reviewed collision-safe identity binding that stores exact issuer + opaque subject for all supported principal kinds, with explicit principal-kind and profile provenance. This may require schema evolution or a new identity registry.

**Advantages:** one consistent identity model for human, service, and workload principals.

**Risks/dependencies:** broader schema/security migration; account linking and subject lifecycle become more complex; must prove uniqueness, RLS, tenant isolation, and compatibility with existing UUID human records. This is not a safe implicit refactor.

### Option C — Separate authority per principal class

Keep the human membership source distinct, and introduce independently governed service/workload registries and resolvers. Each authority returns the same normalized, versioned membership result contract.

**Advantages:** explicit lifecycle and ownership per principal kind; avoids pretending that human account records are service/workload identities.

**Risks/dependencies:** multiple authority integrations and operational workflows; normalization and cross-authority policy composition require careful testing.

## 3. Recommended posture (proposal, not decision)

Adopt a staged form of **Option C**, initially constraining tenant-scoped invocation to human principals only:

1. **Human:** retain the existing Supabase identity foundation as a *candidate*, not yet a selected/live authority. Permit it only after a verified canonical issuer+UUID subject is explicitly bound to the matching membership issuer/user UUID and the source's deployment, grants, RLS, and freshness are audited.
2. **Service:** reject tenant-scoped invocation until a separately approved server-managed service identity/membership registry and resolver exist.
3. **Workload:** reject tenant-scoped invocation until a separately approved workload identity/membership authority exists, with workload-specific provisioning, rotation, revocation, and ownership.
4. Never cast or transform arbitrary sub values to UUID. Never accept tenant membership from caller-supplied claims or request-body assertions.
5. Normalize successful authority results into one opaque validated membership scope; only the resolver may construct it.

This staged posture minimizes schema churn and prevents unsupported principal classes from inheriting human membership by accident. It does **not** ratify Supabase as the authoritative source or close F-01.

## 4. Tenant hierarchy proposal

Use a two-level tenant model:
- **Organization** is the top-level tenant boundary.
- **Workspace** is an optional subordinate scope within exactly one organization.

Every invocation must bind an organization. If an action is workspace-scoped, it must additionally bind a workspace that is verified to belong to that organization. An organization-level membership does not automatically grant workspace-level capability; explicit inheritance rules and capability policy must be evaluated by the authorization service. A workspace selector supplied by a caller is only a selector, never proof of access.

Do not create a default organization/workspace when resolution is absent or ambiguous.

## 5. Normalized membership result contract (conceptual)

A successful resolver result should be opaque and contain, at minimum:

| Field | Requirement |
|---|---|
| tenant_id | Canonical organization ID; required for every invocation |
| workspace_id | Optional, but required for workspace-scoped actions |
| principal_issuer / principal_subject | Exact values from the verified CanonicalPrincipal |
| principal_kind / profile_id / profile_version | Trusted profile provenance |
| membership_id | Stable authority-side membership reference |
| membership_revision | Monotonic or otherwise authority-defined revision |
| source_id | Explicit authority identifier and source version |
| status | Active only; suspended, invited, revoked, or unknown are not active |
| capabilities | Explicit capability grants and, where supported, explicit denies |
| resolved_at | Authority resolution timestamp |
| valid_until | Enforced expiry for the snapshot; bounded by a ratified maximum age |
| policy/provenance | Role/capability evaluation version and relevant source references |

The result must be bound to the exact principal and tenant scope and must not be constructible from untrusted request strings. Membership revision/freshness is authorization provenance; it does not replace the separate policy decision or final dispatch-time revalidation.

## 6. Freshness, revocation, and failure semantics

Proposed rules:
- Resolver success is usable only until valid_until; no stale-while-revalidate authorization.
- Revocation must advance the authority revision and invalidate or deny subsequent resolutions. The maximum acceptable revocation propagation delay must be explicitly chosen before implementation.
- A cached snapshot may be reused only within its bounded validity and only if its source/revision contract makes that safe.
- Missing membership is an authoritative DENY only when the selected authority successfully establishes absence.
- Timeout, unavailable source, malformed/ambiguous mapping, unsupported principal kind, stale snapshot, unknown revision, or integrity error is INDETERMINATE and fails closed. It must not be rewritten as an authoritative policy DENY.
- No resolver failure may trigger a fallback to in-memory workspace maps, request claims, another issuer, or a different principal mapping.

The exact maximum snapshot age, revocation SLO, and cache behavior remain undecided.

## 7. Trusted profile configuration and rotation

F-01 remains a separate prerequisite. Before production wiring, the project must approve:
- authoritative source and review process for profile definitions;
- immutable deployment loading and profile ID/version pinning;
- activation, expiry, emergency disable, rollback, and audit semantics;
- issuer/audience exact-match behavior;
- allowed algorithm policy and key-rotation/revocation behavior;
- production composition tests proving the Control Plane uses ProfiledJWKSValidator and opaque CanonicalPrincipal, not the legacy raw-claims path.

A profile being present in a test registry is not production trust evidence. Do not synthesize issuer, audience, JWKS URL, algorithms, or client-ID rules.

## 8. Decisions required from the owner

The following remain explicit ratification points:

1. **Principal scope:** approve the staged Option C posture (human-only initial enablement; service/workload denied until separate authorities exist), or choose A/B/another model.
2. **Human authority:** approve Supabase identity foundation as the candidate human source subject to deployment/security audit, or nominate another authority. Approval here must not be interpreted as proof it is deployed.
3. **Tenant hierarchy:** approve organization-required plus optional workspace scope and prohibit implicit organization-to-workspace capability inheritance.
4. **Freshness:** choose maximum membership snapshot age and acceptable revocation propagation delay before implementation.
5. **Capabilities:** decide whether membership resolver returns role-derived capabilities or only membership facts while a separate authorization service computes capabilities. Recommended: resolver returns membership facts and role/capability provenance; authorization service makes the action-specific decision.
6. **Profile operations:** approve the profile configuration governance/rotation model separately from membership source selection.

No schema, Go API, cache, or runtime implementation is approved by this proposal.

## 9. Implementation gates after ratification

Only after the owner ratifies the authority model:
1. Perform a target-specific read-only audit of the candidate identity schema, grants, RLS transaction context, migration/deployment state, and human issuer-to-UUID mapping.
2. Specify resolver API and opaque result construction, error taxonomy, revision/freshness semantics, and authorization audit ordering.
3. Add isolated tests for human UUID mapping, service/workload rejection, tenant/workspace boundary, stale/revoked membership, outage/ambiguity, and cross-tenant isolation.
4. Wire only in a separately reviewed change after F-01 production profile wiring is resolved.
5. Keep shared database connection/mutation, migrations, endpoint activation, provider dispatch, retries, and deployment under separate explicit approvals.

## 10. Current gate disposition

- F-01 trusted profile production wiring: **OPEN**.
- Tenant membership authority selection: **UNRESOLVED**.
- Concrete versioned/fresh membership resolver: **NOT FOUND**.
- Service/workload tenant membership: **UNSUPPORTED / MUST FAIL CLOSED** under the proposed initial scope.
- WP2 implementation: **BLOCKED pending owner ratification and target-specific audit**.
- NAEOS production: **NO-GO**.

This document is a proposal and evidence record only. It does not authorize database access or mutation, migration execution, credentials/role changes, runtime implementation, deployment, protected endpoint activation, provider execution, or retries.
