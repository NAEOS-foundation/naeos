# Production Control Plane JWKS Authentication

This document describes the current authentication-to-authorization binding for the
dedicated production Control Plane. The runtime is not the investor demo and does not
mount demo reset or scenario routes. Its reconciliation route is documented below.

## Required runtime configuration

The `naeos control-plane serve` command requires these environment variables:

- `NAEOS_CONTROLPLANE_DATABASE_URL`: dedicated Control Plane PostgreSQL login/connection URL (TLS required).
- `NAEOS_CONTROLPLANE_ISSUER`: exact JWT `iss` claim value.
- `NAEOS_CONTROLPLANE_AUDIENCE`: exact expected JWT `aud` value.
- `NAEOS_CONTROLPLANE_JWKS_URL`: HTTPS URL that publishes the signing key set.
- Optional `NAEOS_CONTROLPLANE_ADDR`: HTTP listen address; defaults to `:8080`. CLI `--addr` overrides it.

For Supabase hosted Auth, the documented JWKS endpoint pattern is:

```text
https://<project-ref>.supabase.co/auth/v1/.well-known/jwks.json
```

The issuer value must match the issuer in the project's actual access tokens. Confirm
both issuer and audience from a real access token before configuring the service; do
not infer the project reference, issuer, audience, or signing algorithm.

## Accepted token trust

- JWT signature is verified against a JWKS key selected by `kid`.
- Accepted asymmetric algorithms are RS256 (RSA-2048 or stronger) and ES256 (P-256).
- Issuer, audience, expiry, not-before, and issued-at claims are validated by the
  configured JWKS validator.
- JWKS redirects are not followed, responses are bounded, and keys are cached for a
  bounded TTL. Unknown `kid` values do not trigger a network refresh while the cache
  is fresh.
- The server warms the JWKS endpoint at startup. If the keyset cannot be loaded, the
  HTTP listener does not start.
- HS256 shared-secret tokens are not accepted by this JWKS validator. Supabase must
  be configured to use an asymmetric signing key and publish its public key.

## Identity-to-grant binding

The verified signed `sub` is the request principal used by the current production
authorization handler. The signed `client_id` remains a distinct claim and is not a
fallback or substitute for `sub`. PR #937 established this separation in the JWT
claims model.

The authorization handler binds the verified subject to both request `agent_id` and
`action.agent_id`. If request fields are omitted, the server fills them from the
verified subject. A mismatch is rejected with HTTP 403.

Authorization does not trust caller-supplied `grant`, `policy`, or authorization
context objects. The server clears those fields and calls
`RepositoryDecisionGateway.Authorize`, which resolves the canonical grant and active
policy from PostgreSQL and commits decision evidence to the ledger before returning
a usable decision. A capability outside the persisted grant is denied. Repository
or evidence failures return INDETERMINATE/HTTP 503 rather than ALLOW.

For Supabase user JWTs, the `sub` is usually the user UUID. The corresponding
Control Plane grant's `agent_id` must be provisioned to match that trusted identity.
Do not derive authorization identity from user-editable profile metadata. The actual
issuer, audience, and claim contract must be verified against the deployed Supabase
project; this document does not assert a universal Supabase profile.

## Current production route registration

The current `ProductionRuntime.ProductionHandler` registers:

- `GET /health/live`: liveness only.
- `GET /health/ready`: readiness; PostgreSQL, schema, and initialized identity trust
  must be available.
- `GET /api/control-plane/overview`: authenticated, scoped read-only operations view.
- `GET /api/control-plane/decisions`: authenticated, scoped read-only decisions view.
- `POST /api/control-plane/decision`: authenticated authorization decision endpoint.
- `POST /api/control-plane/executions/{executionID}/reconcile`: reconciliation route
  guarded by the configured evidence verifier and the
  `naeos:execution:reconcile` token scope.

The reconciliation route is registered in the production handler. Its current checks
do **not** establish a separate persisted operator-authority decision or canonical
principal attribution through the profiled identity adapter. A token scope and
evidence verification alone are not sufficient proof of operator authority.
Treat this route as a Phase 0 security gap: do not enable or rely on it for operational
reconciliation until a separately reviewed remediation adds persisted operator
authorization, canonical principal attribution, and negative-test evidence.

The runtime currently configures the plain JWKS validator through
`ProductionIdentityConfig`; the profile-aware validator and immutable token-profile
registry added in PR #940 are not yet wired into this production composition. Do not
interpret the existence of those primitives as proof that production enforces the
versioned token-profile registry.

## Operator safety

This implementation describes source-level authentication/authorization wiring. It
does not apply Supabase migrations, create grants, change Railway variables, deploy
the service, or perform a production cutover. These steps require separate operator
review and approval.

References:
- [Supabase JWT signing keys](https://supabase.com/docs/guides/auth/signing-keys)
- [Supabase JWT verification guide](https://supabase.com/docs/guides/auth/jwts)
