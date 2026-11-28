# Supabase Outreach JWT verifier (Phase 2E)

This package is a verifier foundation and is **not wired into the server routes**.

## Trust profile

Configure verifier with staging values only:
- Issuer: `https://kqmhpsftijskesjdovjm.supabase.co/auth/v1`
- JWKS: `https://kqmhpsftijskesjdovjm.supabase.co/auth/v1/.well-known/jwks.json`
- Audience: `urn:naeos:outreach`

The verifier accepts only ES256 / EC P-256 public keys and validates signature, issuer, audience, subject, expiration, not-before, and future-issued-at checks. JWKS requests are bounded to five seconds, redirects are disabled even for caller-supplied HTTP clients, and responses are limited to 1 MiB and 100 keys. Public coordinates must be valid 32-byte P-256 values and duplicate `kid` values are rejected. Keys are cached; a cache miss/unknown `kid` triggers one refresh and then fails closed.

## Limits / gates

- No token parsing is connected to HTTP Authorization headers yet.
- No membership, capability, audit, or resource ownership logic is included.
- `iat` is required and checked for future skew. A maximum token-age policy remains a governance gate and must be ratified before production use.
- The caller must not log tokens, claims, or credentials.
- Staging OAuth audience issuance (`urn:naeos:outreach`) remains unverified. The verifier is intentionally not activated until that evidence and independent security review are complete.
- Regression tests cover redirects with a custom HTTP client, oversized JWKS, duplicate key IDs, token size, required `iat`, and fail-closed behavior. CI must compile and run package tests; local test execution is not available in this workspace.

Production issuer/configuration is excluded.
