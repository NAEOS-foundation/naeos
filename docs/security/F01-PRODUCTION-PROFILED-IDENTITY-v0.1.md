# F-01 Production Profiled Identity Integration

## Decision

The Control Plane uses a hybrid trust configuration:

- Token trust profiles are maintained in `internal/identity/token-profiles.yaml` and embedded into the application binary at build time.
- The embedded document is loaded once during startup and converted into an immutable `identity.TokenProfileRegistry`.
- Deployment configuration selects exactly one profile by `profile_id` and `profile_version`.
- Deployment cannot provide an alternate registry path or override issuer, audience, JWKS URL, allowed algorithms, principal kind, subject semantics, or client-ID rules.
- The selected profile must be active and valid at startup. Unknown, inactive, ambiguous, malformed, or expired profiles fail closed before the HTTP listener is opened.

## Configuration

The embedded registry currently contains an empty profile list. Startup therefore fails closed until a verified and ratified profile is added. The example at `config/identity/token-profiles.example.yaml` is intentionally inactive and uses reserved example values; it is not used by production composition.

The serve command requires:

- `NAEOS_CONTROLPLANE_TOKEN_PROFILE_ID`: exact profile identifier.
- `NAEOS_CONTROLPLANE_TOKEN_PROFILE_VERSION`: positive integer version.

Each profile defines exact issuer and audience values, an HTTPS JWKS URL, an explicit RS256/ES256 allowlist, principal kind, subject semantics, client-ID rule, activation state, and optional RFC3339 validity bounds. The registry rejects duplicate active issuer/audience profiles and unsupported algorithms.

## Canonical principal binding

Production authorization, read, and reconciliation handlers consume `api.CanonicalPrincipal`, not raw JWT claims. The opaque internal AgentID is a versioned, unambiguous encoding of the canonical `issuer + principal_kind + subject` tuple. This avoids collisions caused by treating a bare `sub` value as globally unique. Verified token scopes are retained on the canonical principal and checked at the route boundary.

Existing grants and policies that use bare subject strings will not match the new canonical AgentID. They must be reconciled to the canonical binding format through a separately reviewed provisioning/backfill workflow before an environment is activated. This PR performs no database migration or data rewrite.

## Safety boundary

This integration does not activate a production environment, alter shared databases, apply migrations, or deploy the Control Plane. A real profile must not be created from guessed issuer/JWKS/algorithm values. The example profile is inactive by design.

## Required verification

- Strict YAML parsing rejects unknown fields and multiple documents.
- Registry construction rejects duplicate/ambiguous active profiles and invalid profile semantics.
- Profile selection requires exact ID/version and active validity.
- JWT validation remains cryptographic and profile-pinned.
- Route handlers reject invalid canonical principals and use canonical binding IDs.
- Authorization, read, and reconciliation scopes come only from the verified token.
- CI, security scans, DCO, and review gates must pass before merge.
