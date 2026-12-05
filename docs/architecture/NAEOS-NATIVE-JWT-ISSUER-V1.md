# NAEOS Native JWT Issuer v1 — Implementation Contract

**Status:** PROPOSED — DRAFT IMPLEMENTATION CONTRACT  
**Target:** Isolated, non-production service/workload token issuance  
**Parent architecture:** NAEOS Identity and Authorization Architecture v1  
**Security posture:** Fail closed; no signing credentials, database changes, route wiring, or deployment are authorized by this document.

## 1. Decision

NAEOS will own the issuer for NAEOS-managed **service and workload principals**. NAEOS will issue standard RFC 7519 JWT access tokens, signed asymmetrically, and publish the corresponding public keys as JWKS.

This is not a replacement for human authentication. Human authentication remains delegated to a reviewed external OIDC identity provider in v1. Supabase may remain one such provider during migration. A Supabase-authenticated human must not be converted into a NAEOS service/workload identity merely because it presents a valid external token.

NAEOS owns:
- registration and lifecycle of service/workload principals;
- issuer, audience, claim, and token-lifetime policy;
- issuance authorization and capability constraints;
- signing-key lifecycle and public JWKS publication;
- issuance evidence and incident/revocation policy.

NAEOS does not invent JWT, JOSE, OAuth, or cryptographic standards. It uses maintained implementations and approved cryptographic primitives.

## 2. v1 scope

### Included in the first implementation milestone

- A side-effect-free issuer core with a narrow signing-key provider interface.
- Fixed, deployment-controlled issuer configuration.
- Issuance only for a registered service/workload principal after an explicit trusted authorization decision.
- One exact audience per access token.
- Short-lived access tokens; default maximum lifetime is **5 minutes** for v1.
- RS256 as the initial signing algorithm because the repository's trusted JWKS validator already supports it. ES256 may be enabled only after signer, validator, KMS, and interoperability tests prove equivalent behavior.
- kid-addressed signing and a public JWKS representation.
- Durable issuance evidence before the token is returned to the caller.
- Deterministic unit tests using ephemeral in-memory test keys only.

### Explicitly excluded

- Human username/password storage, login, social login, or human token minting.
- Arbitrary JWT signing or caller-provided claims.
- OAuth authorization server endpoints, refresh tokens, general-purpose token exchange, or RFC 8693 implementation.
- Automatic trust of Supabase claims as NAEOS service/workload registration.
- Runtime route wiring, protected endpoint enablement, or authorization grant changes.
- Database schema/migration, shared staging mutation, production credentials, KMS provisioning, or deployment.
- Local PEM-file or environment-variable private-key loading in production code.

## 3. Trust and authorization boundary

The issuer is not an authorization oracle and must not accept a request that says which identity or privileges to sign.

The trusted issuance path is:

Authenticated workload → Registered principal resolution → Issuance policy decision → Constrained issuance request → KMS/HSM-backed signer → Durable issuance evidence → Token returned

The HTTP or service composition layer must authenticate the calling workload using a separately reviewed trusted mechanism. Caller-controlled headers, request JSON, hostname, IP address, client_id, or a JWT claim by itself are not proof of workload identity.

The issuer core accepts only a server-resolved principal and a policy decision produced by trusted internal components. The decision must bind:
- authenticated caller principal and registered principal ID;
- exact target subject;
- exact audience;
- permitted scope/capability vocabulary;
- maximum token lifetime;
- tenant/environment/target constraints where applicable;
- policy version and decision/evidence reference;
- decision expiry and revocation/version state.

Missing, stale, mismatched, ambiguous, or indeterminate decisions fail closed. A caller cannot widen the audience, subject, scope, lifetime, or principal kind after authorization. The issuer must enforce the decision's maximums again immediately before signing.

A valid token or scope claim is authentication evidence, not a grant. Resource services must still perform NAEOS authorization against current server-side authority and enforce final-boundary revalidation before side effects.

## 4. Token contract

The v1 access token uses:
- JOSE header: typ = JWT, fixed alg = RS256, non-empty unique kid;
- iss: exact issuer from deployment configuration; never request-supplied;
- sub: stable opaque registered service/workload principal identifier;
- aud: exactly one audience authorized by the issuance decision;
- iat, nbf, exp: server-generated timestamps with bounded clock-skew policy;
- jti: cryptographically random unique token identifier;
- optional scope: only the constrained vocabulary returned by the trusted policy decision.

Do not include a caller-controlled principal_kind claim. Principal kind is derived from the trusted token profile at validation time. Keep sub and client_id distinct; do not substitute one for the other. v1 should omit client_id unless a reviewed profile explicitly requires a distinct, registered OAuth client identity.

The issuer fixes iss, alg, and maximum lifetime at construction. It accepts no arbitrary claim map. Exactly one audience is mandatory. Empty or whitespace-padded identifiers are rejected rather than normalized.

The five-minute maximum is an issuer ceiling, not a promise that every token lasts five minutes. The policy decision may authorize a shorter lifetime. No refresh token is issued.

## 5. Signing and JWKS contract

The core depends on a narrow provider abstraction, not raw private-key bytes. The production implementation must use a managed KMS/HSM or equivalent controlled signing service. The interface must support:
- retrieving the active signing key identifier and algorithm;
- signing a JWS signing input without exporting private key material;
- retrieving the corresponding public JWK;
- identifying key state (active, retiring, revoked) and version.

The production signer must reject algorithm/key-type mismatch and must never expose private key material through logs, errors, debug endpoints, or ordinary application configuration.

JWKS publication returns only public signing keys. It must:
- publish the active key before any token is signed with it;
- include retiring public keys during the bounded overlap period;
- reject duplicate or reused kid values;
- exclude revoked keys immediately from new publication;
- use HTTPS at deployment;
- expose no signing operation through the public JWKS endpoint.

The rotation sequence is: publish new public key → verify publication/propagation → activate signing with new key → stop signing with old key → retain old public key for maximum accepted token lifetime plus bounded clock skew → remove old key. Emergency compromise procedures must include signer disablement, JWKS removal, cache invalidation/expiry, and incident evidence. No indefinite stale-key acceptance.

No concrete KMS vendor or production issuer URL is selected in this contract. Those are deployment decisions and must not be guessed or hardcoded.

## 6. Issuance evidence

Before a signed token is returned, the issuer must successfully append a durable issuance event through a trusted audit interface. If signing or audit persistence fails, no token is returned.

The event records only necessary metadata:
- event and decision identifiers;
- issuer, subject, single audience, jti, kid, algorithm;
- principal kind from trusted registration/profile;
- issuance and expiry timestamps;
- profile and policy versions;
- authorized scope/capability vocabulary;
- signer/key version and result.

Never store the bearer token, private key, refresh credential, or full unfiltered request in the audit event. Audit append failure is a hard issuance failure. The audit interface's durability and atomicity must be tested with disposable infrastructure before any deployment.

## 7. Package and API boundaries

The initial implementation should be a separate internal package (proposed: internal/identity/issuer) with:
- immutable issuer configuration;
- a trusted issuance-decision type constructible only by the internal policy boundary;
- a signer interface that does not export private key material;
- a durable audit interface;
- an issuer method that validates the decision, creates fixed claims, signs, records evidence, and returns the compact token;
- a JWKS document builder that exposes public keys only.

Do not add an HTTP handler in the first milestone. Do not add a development signer that loads persistent private keys from disk or environment variables. Tests may use ephemeral in-memory keys scoped to the test process.

The package must not import API handlers, database drivers, Supabase clients, or runtime execution packages. Concrete KMS, principal registry, policy evaluator, audit persistence, and HTTP composition are separate adapters requiring their own review.

## 8. Mandatory tests

- Fixed issuer and algorithm cannot be overridden by request data.
- Only a trusted, current issuance decision can authorize signing.
- Caller cannot change subject, audience, scope, principal kind, or lifetime after the decision.
- Missing, expired, stale, revoked, mismatched, ambiguous, or indeterminate decision is denied.
- Audience is exactly one and matches the decision.
- Lifetime is positive, bounded by five minutes, and no greater than the policy maximum.
- iat, nbf, exp, and jti are generated by the issuer; malformed clock inputs fail closed.
- Empty/whitespace identifiers and invalid scope vocabulary are rejected.
- kid is required and unique; key rotation publishes the new public key before activation.
- RS256 signatures verify using the repository's JWKS validator; wrong key, algorithm, key type, or kid fails.
- JWKS contains public parameters only and never private parameters.
- Audit failure returns no token; successful audit records no bearer token or secret.
- Signer/KMS failure returns no token and no success evidence.
- No logs or error strings contain token material or private key material.
- Tests prove no HTTP route, database, staging, or production side effect is introduced.

## 9. Delivery gates

1. Review and ratify this contract and the parent identity architecture.
2. Implement the isolated issuer core and deterministic unit tests.
3. Add a test-only signer; prove interoperability with the existing RS256 JWKS validator.
4. Implement and test the concrete KMS/HSM adapter only after the operator selects and provisions a supported key service.
5. Implement principal registry, issuance policy, and durable audit adapters with disposable integration tests.
6. Add a non-production endpoint/composition only after trusted workload authentication and audit durability are proven.
7. Conduct independent security review, key-rotation/revocation drills, and operational readiness review.
8. Obtain explicit staging authorization before any shared staging change. Production remains separately gated.

Passing unit tests or merging the issuer core does not authorize token issuance in a deployed runtime.
