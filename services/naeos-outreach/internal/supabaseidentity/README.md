# Supabase Outreach JWT verifier (Phase 2E)

This package is a verifier foundation and is **not wired into the server routes**.

## Trust profile

Configure verifier with staging values only:
- Issuer: `https://kqmhpsftijskesjdovjm.supabase.co/auth/v1`
- JWKS: `https://kqmhpsftijskesjdovjm.supabase.co/auth/v1/.well-known/jwks.json`
- Audience: `urn:naeos:outreach`

The verifier accepts only ES256 / EC P-256 public keys and validates signature, issuer, audience, subject, expiration, not-before, and future-issued-at checks. JWKS requests have a five-second default timeout and redirects are not followed. Keys are cached; an unknown `kid` causes a bounded single refresh, then fails closed.

## Limits / gates

- No token parsing is connected to HTTP Authorization headers yet.
- No membership, capability, audit, or resource ownership logic is included.
- `iat` is checked for future skew only; a maximum token age policy must be ratified before production use.
- The caller must not log tokens, claims, or credentials.
- Staging OAuth audience issuance (`urn:naeos:outreach`) remains unverified. The verifier is intentionally not activated until that evidence and independent security review are complete.
- CI must compile and run package tests; local test execution is not available in this workspace.

Production issuer/configuration is excluded.
