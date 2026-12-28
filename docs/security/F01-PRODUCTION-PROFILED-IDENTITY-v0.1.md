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

Production authorization, read, and reconciliation handlers consume `api.CanonicalPrincipal`, not raw JWT claims.

The persisted AgentID boundary uses the exact ratified six-part canonical principal key:

`(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`

Each component is encoded independently using base64url and joined with a fixed delimiter. The versioned `naeos-principal:v2:` prefix distinguishes this complete tuple from the earlier incomplete three-part draft key. An absent optional client ID is represented as an encoded empty component, never as a wildcard.

The selected token profile version remains part of the verified authentication context and must be retained in security-relevant authorization evidence. It is deliberately not a seventh principal-key component: profile rotation must not silently create a different human/service/workload principal when the six identity components remain the same. A disabled or untrusted profile version must still fail authentication before principal construction.

This PR does not migrate existing grants or policies. Any existing bare-subject or earlier draft-key records must be inventoried and mapped through a separately reviewed provisioning/backfill plan. No principal kind or client ID may be inferred during backfill. The migration must include collision analysis, rollback, and disposable PostgreSQL integration tests before any environment is activated.

## Safety boundary

This integration does not activate a production environment, alter shared databases, apply migrations, or deploy the Control Plane. A real profile must not be created from guessed issuer/JWKS/algorithm values. The example profile is inactive by design.

## Required verification

- Strict YAML parsing rejects unknown fields and multiple documents.
- Registry construction rejects duplicate/ambiguous active profiles and invalid profile semantics.
- Profile selection requires exact ID/version and active validity.
- JWT validation remains cryptographic and profile-pinned.
- Route tests prove authorization, read, and reconciliation use canonical principal identity and verified scopes.
- Canonical binding tests prove each of the six ratified tuple components changes the binding and delimiter boundaries cannot collide.
- Profile version remains available as authenticated context while not changing the six-part principal key.
- CI, security scans, DCO, and documentation gates must pass before merge.
