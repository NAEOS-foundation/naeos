# NAEOS Critical Boundary Audit — Identity Production Wiring v0.1

**Audit ID:** NAEOS-CBA-IDENTITY-001  
**Status:** Static source audit; implementation not changed  
**Date:** 2026-12-20  
**Repository:** NAEOS-foundation/naeos  
**Audited baseline:** main at the time of inspection

## 1. Executive result

**F-01 is confirmed: the production Control Plane is not wired to the profiled identity adapter.**

The repository contains:
- an immutable `identity.TokenProfileRegistry`;
- `api.ProfiledJWKSValidator`, which validates the raw bearer token and resolves a trusted profile into an opaque `api.CanonicalPrincipal`;
- unit tests for profile resolution and canonical-principal construction.

The production composition still constructs `api.NewJWKSValidator` and stores it behind `productionTokenValidator.Validate(...)`. Both production authorization and reconciliation handlers consume raw `JWTClaims` and derive their actor identity from `claims.Sub`.

This is a production composition gap, not absence of the underlying profile primitives.

## 2. Evidence inspected

| Artifact | Relevant observation |
|---|---|
| `internal/identity/token_profile.go` | Defines profile ID/version, exact issuer/audience, JWKS URL, allowed algorithms, principal kind, subject semantics, client-ID rule, activation and validity window. Registry rejects duplicate active issuer/audience profiles and resolves exact matches. |
| `internal/api/identity_adapter.go` | `ProfiledJWKSValidator.ValidateAndResolvePrincipal` validates the raw token, resolves the pinned registry, checks trust-anchor equality and algorithm/client-ID semantics, and returns an opaque canonical principal. |
| `internal/api/identity_adapter_test.go` | Tests zero-value invalidity, verified-token/profile resolution, multiple audiences, missing subject, invalid signature, client-ID rules, profile/JWKS mismatch, activation window and algorithm allowlist. |
| `internal/controlplane/production_runtime.go` | Runtime identity interface currently exposes only `Validate(context.Context, string) (*api.JWTClaims, error)`; no canonical-principal interface is present. |
| `internal/controlplane/production_auth.go` | `ConfigureIdentity` constructs `api.NewJWKSValidator`. Authorization and reconciliation handlers call `Validate` and use `claims.Sub`. |
| `cmd/naeos/controlplane_cmd.go` | Production serve command loads only issuer, audience and JWKS URL from environment variables. It does not load a versioned trusted profile registry. |
| `internal/controlplane/production_auth_test.go` | Production handler fixtures stub raw JWT claims. Tests cover bearer presence, subject binding, request authority stripping and timestamp control, but not production profile resolution or canonical-principal propagation. |
| `docs/architecture/NAEOS-IDENTITY-AND-AUTHORIZATION-ARCHITECTURE-V1.md` | Already records that the profile adapter is not wired into production and that the current binding model must not be silently reinterpreted as persisting audience, profile ID or principal kind. |

## 3. Security impact and precise boundary

1. The production Control Plane currently validates issuer/audience/JWKS through the legacy validator, but does not enforce the deployment-governed profile registry.
2. Production route code does not obtain the profile-derived principal kind, subject semantics, profile ID or profile version.
3. Actor attribution currently uses the token subject alone. It is not yet an issuer-qualified canonical-principal binding.
4. Reconciliation scope is checked against raw claims. A token scope is not equivalent to a separately persisted operator-authority decision.
5. Existing profile-adapter unit tests do not prove production composition or route-level enforcement.

Do not infer that the JWT cryptographic validation is absent. The demonstrated gap is the missing production integration of the versioned profile and canonical-principal layer.

## 4. Required minimal design

### 4.1 Trusted configuration

- Extend production identity configuration to receive a deployment-governed profile source or an already validated immutable registry.
- Define an explicit, versioned configuration format and startup validation. Do not accept profile definitions from request bodies or token claims.
- Require exact issuer/audience/JWKS trust-anchor consistency with the validator.
- Reject missing, ambiguous, inactive, expired, unsupported or malformed profiles before the HTTP listener binds.
- Do not invent issuer, audience, algorithm, principal classification or key lifecycle values. Those remain deployment decisions requiring evidence.

### 4.2 Runtime identity contract

- Replace the production runtime's raw-claims-only identity dependency with a narrow interface that returns `CanonicalPrincipal` after cryptographic validation and trusted profile resolution.
- Keep the raw token as the only caller-supplied credential. Callers must not supply claims, profile ID, principal kind or canonical identity fields.
- Ensure canonical principal validity is checked at the route boundary.
- Preserve issuer, audience, profile ID/version, principal kind, subject semantics, subject ID and client ID as distinct identity dimensions.
- Do not silently change existing database identity-binding semantics. Any persisted schema expansion requires a separate migration and compatibility review.

### 4.3 Route propagation

- Authorization route: bind request agent identity to the verified canonical principal, not unqualified `sub`; preserve existing removal of caller-supplied policy/grant/context authority.
- Reconciliation route: use the canonical principal for attribution, then independently evaluate persisted operator authority and action-bound approval. A scope claim is only one input and must not be treated as the complete operator authorization model.
- Fail closed if profile resolution, operator authority, policy decision or durable audit cannot be established.

## 5. Required tests before closure

1. Production composition refuses to start with a missing registry, empty profile set, ambiguous profile or invalid profile.
2. Production authorization route rejects invalid signature, unknown issuer/audience, multiple audiences, unsupported algorithm, inactive/expired profile, invalid subject and client-ID rule violations.
3. A valid token resolves to the expected issuer-qualified canonical principal and preserves subject/client ID as distinct values.
4. Caller-supplied agent IDs cannot override or alias the canonical principal.
5. Profile version and principal kind reach authorization and audit attribution without trusting caller input.
6. Reconciliation route rejects scope-only actors without the separately persisted operator-authority decision and action-bound approval.
7. Key rotation and revocation behavior is tested against the actual JWKS validator/cache contract.
8. Startup/readiness remain fail-closed when profile configuration or required identity dependencies are unavailable.

Unit tests of the adapter alone are insufficient; add production-composition and HTTP-handler tests.

## 6. Change boundary

This audit did not modify runtime code, database schema, credentials, identity-provider configuration, deployment state or production routes. No tests or CI workflows were executed in this pass.

**Implementation gate:** proceed with a code change only after the trusted profile configuration format/source and actual deployment profile values are established. Do not fabricate a production profile to make tests pass.

## 7. Acceptance criteria

F-01 can be closed only when:
- production startup constructs and warms the profiled validator from trusted immutable configuration;
- every protected production handler consumes canonical principal output;
- identity attribution is issuer-qualified and profile-versioned;
- reconciliation operator authority is separately persisted and verified;
- route-level negative tests and key lifecycle tests pass;
- current-head CI passes and test evidence is attached to the PR;
- schema and deployment changes, if any, have explicit review and approval.
