# NAEOS Outreach — Supabase Auth Identity Provider Decision

**Status:** Accepted architecture decision; implementation and security verification pending  
**Decision scope:** NAEOS Outreach staging identity provider only  
**Environment:** Supabase project `naeos.db` (`kqmhpsftijskesjdovjm`)  
**Production impact:** None. The production project `naeos-crm-production` is explicitly out of scope.

## 1. Decision

Supabase Auth is the trusted identity provider for NAEOS Outreach.

The Outreach service will accept only access tokens issued by the explicitly configured Supabase Auth project and intended for the Outreach API. Authentication establishes the principal; it does not establish organization membership, workspace membership, roles, capabilities, or permission to execute an action.

Canonical principal identity remains the exact issuer + subject pair defined in Phase 2A:

- `iss`: exact configured Supabase Auth issuer.
- `sub`: exact Supabase Auth user UUID.
- No normalization or fallback identity mapping is permitted.

## 2. Staging trust profile

The staging project was confirmed through the connected Supabase project inventory as active and healthy.

| Setting | Staging value |
| --- | --- |
| Supabase project | `naeos.db` |
| Project ref | `kqmhpsftijskesjdovjm` |
| Project URL | `https://kqmhpsftijskesjdovjm.supabase.co` |
| Expected issuer | `https://kqmhpsftijskesjdovjm.supabase.co/auth/v1` |
| JWKS endpoint | `https://kqmhpsftijskesjdovjm.supabase.co/auth/v1/.well-known/jwks.json` |
| Outreach audience | `urn:naeos:outreach` |

The issuer and JWKS URL follow Supabase Auth's documented project URL conventions. The live signing-key mode, active key IDs, and actual minted token claims have not yet been inspected; they must be verified before the adapter can be enabled.

For any future environment, configure a separate issuer/JWKS trust profile for that environment. Do not add a production issuer or credential as part of this staging work. The service audience remains `urn:naeos:outreach`; the issuer distinguishes the Supabase environment.

## 3. Audience issuance contract

Supabase Auth's documented default access-token audience is `authenticated`. Outreach must not silently accept that generic audience as its final service boundary.

The intended token profile is:

- A dedicated, explicitly registered OAuth client for the NAEOS Outreach application.
- A Supabase Custom Access Token Hook that sets `aud = "urn:naeos:outreach"` only for that dedicated OAuth client's verified `client_id`.
- All non-Outreach token issuance must preserve its existing claims and behavior.
- The hook must not derive the audience from user-editable metadata, request parameters, headers, or caller-provided claims.

Supabase documents that Custom Access Token Hooks run for token issuance and can customize `aud` based on `client_id`. Because the hook can affect all token issuance, its implementation must include explicit regression tests for both the Outreach client and non-Outreach sessions before activation.

If the deployed Supabase Auth configuration cannot provide a stable, dedicated client identifier for the Outreach token flow, stop and return to architecture review. Do not weaken audience validation to `authenticated` merely to make integration pass.

## 4. Credential verification requirements

The future Go identity adapter must:

1. Accept only bearer access tokens on explicitly protected routes.
2. Verify the JWT signature using an allowlisted asymmetric algorithm and public keys obtained from the configured JWKS endpoint.
3. Validate exact `iss`, exact `aud`, `sub`, token time bounds (`exp`, `nbf`, and applicable `iat` policy), and token purpose/type where present and documented.
4. Resolve `kid` only against the configured issuer's JWKS. Unknown keys may trigger one bounded JWKS refresh; unresolved keys fail closed.
5. Support controlled key rotation without accepting arbitrary algorithms, issuers, or keys.
6. Reject malformed, expired, not-yet-valid, wrong-issuer, wrong-audience, wrong-purpose, or unverifiable tokens.
7. Produce only the Phase 2A issuer-qualified principal after successful verification.

A shared JWT secret or Supabase service-role/secret key is not an acceptable substitute for public-key token verification. Tokens, refresh tokens, signing keys, API keys, and complete claim sets must never be written to application logs or authorization audit events.

## 5. Authentication is not authorization

The verified Supabase principal is identity evidence only.

The following remain separate trusted server-side decisions:

- Organization/workspace membership lookup.
- Membership status, freshness, revision, and revocation.
- Capability grants and explicit denies.
- Resource ownership and tenant isolation.
- Authorization decision audit durability.
- Execution-boundary revalidation and side-effect controls.

Do not authorize from `user_metadata`, request payloads, query parameters, headers, or client-controlled role/capability claims. Supabase `app_metadata` is not a replacement for the Outreach membership resolver or capability policy.

## 6. Required verification gates before implementation is enabled

- [ ] Confirm staging Auth signing-key mode is asymmetric and record the active public JWKS key IDs (never private key material).
- [ ] Confirm the staging issuer and JWKS endpoint respond as expected.
- [ ] Register or identify the dedicated Outreach OAuth client and record its non-secret client identifier.
- [ ] Review the Custom Access Token Hook behavior and its effect on all token issuance.
- [ ] Verify a token for the Outreach client has exact `iss`, `aud = urn:naeos:outreach`, and a valid `sub`.
- [ ] Verify tokens for other clients retain their expected audience and are rejected by the Outreach adapter.
- [ ] Test invalid signature, unknown `kid`, wrong issuer, wrong audience, expired token, future `nbf`, malformed subject, and key rotation.
- [ ] Verify no user metadata or caller-supplied authorization claims become authority.
- [ ] Verify all failures are fail-closed and the protected handler is never invoked.
- [ ] Complete independent security review before enabling any protected route.

## 7. Scope and non-goals

This decision record does not:

- Change Supabase Auth settings or create OAuth clients/hooks.
- Change database schemas, migrations, RLS, users, sessions, or credentials.
- Add a production identity provider or production trust profile.
- Implement the Go identity adapter or membership resolver.
- Implement durable authorization audit or protected routes.
- Enable providers, side effects, or deployment.

Any Supabase Auth configuration change must be proposed and reviewed separately, limited to the `naeos.db` staging project, and verified with minted-token tests before use.

## 8. Documentation basis

The design follows the current Supabase Auth documentation for JWTs, asymmetric signing keys/JWKS, and Custom Access Token Hooks. Relevant references:

- https://supabase.com/docs/guides/auth/jwts
- https://supabase.com/docs/guides/auth/signing-keys
- https://supabase.com/docs/guides/auth/auth-hooks/custom-access-token-hook
- https://supabase.com/docs/guides/auth/oauth-server/token-security

The documented Custom Access Token Hook behavior is a dependency to validate against the active staging project before implementation; documentation alone is not proof that the project's current configuration satisfies this contract.
