# WP2B Repository API and Identity Contract v0.1

**Status:** Proposed design; no exported Go API or implementation approved  
**Design authority:** WP2 ratified baseline, 2026-12-25  
**Audit base:** `main` at `0d99a48456191df5d3c28431159ce79af7d34418`  
**Related:** WP2 contract and test matrix; WP2A repository/caller map; WP1-C Action Ledger v3; identity audit F-01; PRR #990.

## 1. Purpose

Define the repository boundary and trusted identity flow required before WP2 implementation. This document resolves the conceptual API shape and records compatibility constraints. It is not a source-code API approval, migration, schema approval, or permission to connect to a shared database.

## 2. Identity decision

### 2.1 Canonical principal source

The identity input must originate from `api.CanonicalPrincipal`, produced only by `api.ProfiledJWKSValidator.ValidateAndResolvePrincipal`. Its fields are opaque and unexported; consumers use accessors. It carries:
- issuer;
- audience;
- profile ID and version;
- principal kind;
- subject ID;
- client ID;
- subject semantics.

The Action Ledger v3 contract already models `contract.Principal` as the issuer-qualified pair `(Issuer, Subject)`. WP2 must preserve that pair as the canonical principal identity key and separately retain the trusted profile provenance required for audit/authorization. Audience/profile version/principal kind/client ID must not be collapsed into or substituted for subject.

### 2.2 Production wiring blocker

The identity audit records F-01 as open: the production Control Plane currently uses the legacy raw-claims JWKS validator, not the profiled identity adapter. It derives actor attribution from `claims.Sub`, so production does not yet propagate the issuer-qualified, profile-versioned canonical principal.

WP2B therefore defines the target boundary but does not claim F-01 is closed. The production identity wiring and trusted profile registry configuration require their own implementation review and evidence. Do not synthesize issuer/profile values from environment assumptions or request fields.

### 2.3 Tenant membership

Tenant identity is not currently a field of `api.CanonicalPrincipal`. Tenant membership must be resolved server-side after principal verification.

Conceptual flow:
1. Validate bearer token and resolve opaque canonical principal.
2. Accept an optional tenant selector only as an untrusted selector, not as authority.
3. Resolve and verify active membership for the canonical principal and selected tenant through the approved membership resolver.
4. Produce an opaque/validated tenant-principal scope for repository operations.
5. Persist tenant ID with canonical issuer and subject; reject missing, ambiguous, inactive, or revoked membership.

No repository method may accept a request-body tenant ID as sufficient proof of membership. Do not invent a default tenant. Membership storage/authority and resolver implementation remain an explicit dependency to inventory and approve.

### 2.4 Idempotency scope

The ratified uniqueness key is exactly:

`(tenant_id, principal_issuer, principal_subject, idempotency_key)`

The key is scoped to the verified principal and tenant membership. Audience, profile ID/version, principal kind, and client ID are recorded as provenance/binding attributes but do not silently alter the uniqueness tuple. If future identity lifecycle policy requires a different stable principal key, that is a new ratification, not an implementation convenience.

The older proposed key `(tenant_id, principal_id, idempotency_key)` is superseded for WP2 design unless a future ADR proves a stable principal-ID mapping that preserves the ratified issuer+subject semantics. Do not maintain two competing uniqueness constraints.

## 3. Conceptual Go boundary

The following is a design sketch only. Exact package placement, exported names, and compatibility adapters remain subject to caller review.

### 3.1 Validated scope

```go
type InvocationScope struct {
    TenantID  contract.TenantID
    Principal contract.Principal // issuer + subject, copied only from CanonicalPrincipal
    ProfileID string
    ProfileVersion uint64
    PrincipalKind identity.PrincipalKind
    Audience string
    ClientID string
    SubjectSemantics identity.SubjectSemantics
}
```

Construction must occur in a trusted application/service boundary from a valid `api.CanonicalPrincipal` plus a successful tenant-membership resolution. Do not expose a public constructor that accepts arbitrary request strings and yields a trusted scope.

### 3.2 Repository operations

```go
type InvocationRepository interface {
    CreateOrGet(ctx context.Context, input CreateInvocationInput) (Invocation, CreateDisposition, error)
    Get(ctx context.Context, scope InvocationScope, id contract.ActionID) (Invocation, error)
    AppendEvent(ctx context.Context, input AppendInvocationEventInput) (Invocation, error)
    ReserveAttempt(ctx context.Context, input ReserveAttemptInput) (Invocation, error)
    RecordOutcome(ctx context.Context, input RecordOutcomeInput) (Invocation, error)
    LoadEvents(ctx context.Context, scope InvocationScope, id contract.ActionID) ([]contract.Event, error)
    VerifyAndRebuildProjection(ctx context.Context, scope InvocationScope, id contract.ActionID) (Invocation, error)
}
```

Requirements:
- Every read/write carries a validated tenant-principal scope; invocation ID alone is never authority.
- `CreateOrGet` uses the ratified scoped idempotency uniqueness and canonical intent digest/version.
- `AppendEvent` requires expected aggregate version and current fencing generation.
- `ReserveAttempt` persists a reservation only; it does not call an adapter.
- `RecordOutcome` accepts only contract-valid, trusted-source outcome material and does not infer success from agent/sandbox output.
- `LoadEvents` returns ordered immutable events for the exact aggregate.
- Replay/rebuild verifies the event stream and compares the projection; integrity mismatch quarantines/fails closed.
- Repository methods are context-aware and never hold a DB transaction open across external dispatch.

### 3.3 Application-service boundaries

The repository must not validate raw JWTs, resolve tenant membership from caller assertions, evaluate policy, authorize operator actions, or call providers. Those belong to separately governed services.

Target orchestration:
- Identity adapter: raw bearer -> verified canonical principal.
- Membership resolver: canonical principal + tenant selector -> validated tenant membership.
- Authorization service: exact action/target/tenant/principal -> immutable decision reference.
- Invocation service: create/get idempotent intent and persist lifecycle.
- Runtime gateway: final decision revalidation + current fencing check + controlled adapter boundary.
- Observer/evidence service: independently observe and bind outcomes.
- Reconciliation service: separately authorized actor + trusted evidence verifier + append-only resolution.

A failure in identity, membership, authorization, persistence, fencing, or evidence verification is not an authoritative policy DENY and must not become permission to dispatch.

## 4. Event and outcome compatibility

The persistence adapter must store the exact WP1-C event contract; it must not create a second lifecycle vocabulary. In particular:
- v3 outcome assertion remains bound to action, attempt, tenant, issuer-qualified principal, intent digest, provider, adapter contract version, outcome, observation and evidence references;
- a dispatch boundary is followed by exactly one accepted outcome record;
- reconciliation is only valid after the recorded UNKNOWN outcome under the ratified lifecycle;
- definite reconciliation resolution requires the trusted attestation-verifier path;
- structural `ValidateLifecycleV3` alone is not cryptographic evidence verification, authentication, authorization, persistence, or distributed concurrency;
- operator disposition/authority is distinct from system reconciliation and must retain the F-09 gate.

Persist schema versions and canonicalization versions explicitly. Unsupported required versions fail closed; no silent down-conversion.

## 5. Concurrency and dispatch API rules

Every append/transition includes:
- tenant + canonical principal binding;
- aggregate ID;
- expected aggregate version;
- current monotonic fencing generation;
- event sequence and schema version;
- immutable decision/attempt/provider references where applicable.

The repository atomically validates and appends the event with projection/version update. A stale expected version or fence returns a typed conflict. The final runtime gateway/adapter boundary must check the current generation immediately before invocation. If the current caller cannot provide this check, dispatch remains disabled for that path.

No database transaction remains open across adapter/provider calls. Lost acknowledgement after dispatch may have begun is UNKNOWN; recovery reads/reconciles the original invocation and does not redispatch.

## 6. Typed error taxonomy

At minimum, define distinct errors for:
- invalid/untrusted scope;
- tenant membership absent, ambiguous, inactive, or revoked;
- invocation not found within authorized scope;
- idempotency conflict (same key, different digest/canonicalization version);
- expected-version/state conflict;
- stale fencing generation;
- authorization decision absent, stale, or mismatched;
- unavailable/timeout/commit indeterminate;
- event/projection integrity failure and quarantine;
- unsupported event/canonicalization schema;
- trusted evidence verifier absent or verification failed.

Do not map infrastructure/unavailable errors to policy DENY. Do not map an idempotency lookup outage to a new invocation. Do not map UNKNOWN or stale fence to retry permission.

## 7. Compatibility constraints

- Keep `internal/controlplane.PostgresLedger` and its decision/reconciliation contract separate.
- Keep `internal/runtime/gateway.InvocationStore` only as a legacy replay abstraction until callers are migrated; it must not independently authorize a second dispatch path.
- Keep `internal/actionledger/contract` as the lifecycle authority.
- Do not change existing CLI defaults or turn in-memory stores into a production claim as part of WP2B.
- Any adapter from the old replay store must fail closed and must not pretend that a consumed-ID row is a full invocation record.
- The profile adapter F-01, tenant membership authority, operator authority F-09, and runtime invocation fencing remain separate gates.

## 8. Decisions still required before implementation

1. Approved source and lifecycle for tenant membership (including revocation and multiple memberships).
2. Trusted profile registry loading/rotation and production F-01 closure evidence.
3. Exact invocation aggregate/event-to-projection mapping against WP1-C v2/v3 contracts.
4. Final adapter boundary that can synchronously validate fencing generation.
5. Compatibility/deprecation plan for existing `InvocationStore` and callers.
6. Reconciliation/operator authority boundaries and trusted evidence verifier trust-anchor lifecycle.
7. Retention, archive, backup/restore, and legal deletion semantics for append-only history.

These are design dependencies, not permission to invent configuration or make production changes.

## 9. Non-authorization and acceptance

This document does not authorize Go implementation, SQL/migration changes, shared staging/production connections, role/credential changes, endpoint activation, deployment, adapter/provider execution, or retries.

WP2B design is ready for implementation review only after the unresolved dependencies above are explicitly decided or assigned to separately gated work. Production remains **NO-GO**.
