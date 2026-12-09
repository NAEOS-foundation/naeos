# PR-B — Control Plane Canonical Identity Adapter Integration Contract

**Status:** Draft implementation contract — maintainer review required  
**Workstream:** TV2-01 / Identity Architecture v1, Phase 2  
**Dependency:** PR-A containment branch `fix/pr-a-disable-production-reconciliation-route` at `c24ebd8d9831605a4fdadc2602599d7cad85be78`  
**Security posture:** Fail closed. No database, secret, staging, production, or deployment changes are authorized by this document.

## 1. Purpose

Integrate the existing trusted token-profile and canonical-principal primitives into the production Control Plane composition root. This is an authentication-context integration only. It must not create a second authorization engine, infer operator authority, or enable reconciliation.

PR-B must preserve the PR-A containment change. It is intentionally stacked on PR-A until that containment is merged or otherwise incorporated into the target base.

## 2. Audited repository baseline

Inspected at main SHA `9c4648b149891f5d082ad29f13ba1be73ba6e06b`:

- `internal/api/jwks.go`: `JWKSValidator` verifies RS256/ES256 signatures using configured JWKS, exact issuer, audience membership, expiry, not-before, issued-at, and preserves `sub` and `client_id` as separate fields. It rejects duplicate key identifiers.
- `internal/identity/token_profile.go`: immutable `TokenProfileRegistry`; exact issuer/audience resolution; active-window and ambiguity checks; trusted profile determines principal kind and subject semantics; allowed algorithms restricted to implemented RS256/ES256.
- `internal/api/identity_adapter.go`: `ProfiledJWKSValidator` accepts a raw credential, invokes cryptographic validation, resolves the pinned trusted registry, and returns opaque `CanonicalPrincipal` with issuer, audience, profile ID/version, principal kind, subject, client ID, and subject semantics.
- `internal/controlplane/production_auth.go`: `ProductionIdentityConfig` still configures one issuer, audience, and JWKS URL; `ConfigureIdentity` constructs `JWKSValidator` directly.
- `internal/controlplane/production_runtime.go`: runtime identity interface returns `*api.JWTClaims`; downstream read middleware depends on verified `Scope`/`Scopes`.
- `cmd/naeos/controlplane_cmd.go`: production command reads the three existing identity environment variables and configures the legacy validator.
- `internal/controlplane/production_read_api.go`: read endpoints enforce `control-plane:read` using validated scope claims.
- The current Control Plane binding/persistence model must not be silently expanded to include audience, profile ID, or principal kind.

## 3. Concrete gap

The canonical adapter exists but is not part of the production Control Plane runtime. The runtime therefore does not currently obtain a profile-derived canonical principal, nor does it retain profile provenance as a first-class authentication context.

The current adapter constructor pins one issuer, audience, and JWKS URL and then checks the resolved profile against those same trust anchors. PR-B must therefore be explicit about its supported profile cardinality. It must not claim multi-issuer/multi-audience routing unless a separately reviewed bounded candidate-selection design is implemented.

## 4. PR-B scope

### In scope

1. Define a typed production authentication context containing:
   - opaque canonical principal from `api.CanonicalPrincipal`;
   - verified scope representation required by existing read middleware;
   - no caller-constructible "verified claims" input.
2. Adapt the production runtime identity interface to authenticate a raw bearer token exactly once and return that context.
3. Wire `ConfigureIdentity` to construct an immutable trusted profile registry and `ProfiledJWKSValidator` from explicit deployment configuration.
4. Preserve exact subject/client distinction. Do not substitute client ID for subject.
5. Derive principal kind and subject semantics only from the trusted profile.
6. Keep current binding persistence and grant lookup semantics unchanged in this PR; use canonical context in shadow/consistency mode until the separate binding-resolution workstream is approved.
7. Preserve current read-scope enforcement and ensure scope values are available only from the same cryptographically validated token that produced the canonical principal.
8. Add deterministic unit and production-composition tests; use fake JWKS and disposable fixtures only.

### Explicitly out of scope

- Operator authority lookup, operator enrollment, dual-control bootstrap, or reconciliation authorization.
- Re-enabling or mounting the execution reconciliation route removed by PR-A.
- Schema, migration, database role, grant, binding, or RLS changes.
- Supabase shared staging or production connectivity, credential changes, secret reads/writes, key creation, key rotation, or deployment.
- NAEOS token issuance, token exchange, refresh tokens, or new identity provider onboarding.
- Reinterpreting existing persisted issuer/subject/client tuples.
- Claiming a multi-profile router unless its untrusted-hint selection and bounded key-fetch design is separately reviewed.

## 5. Required design decisions before implementation

### 5.1 Authentication result type

Do not return a bare `sub` string as the canonical identity. The adapter must return a typed immutable context containing the canonical principal and validated scopes.

The principal remains an identity object, not an authorization decision. Scopes remain token assertions and do not become persisted NAEOS authority.

Avoid validating the same JWT twice to obtain principal and scopes. The implementation should produce both from one cryptographic validation pass, with no public API that accepts caller-created `JWTClaims` as verified evidence.

### 5.2 Profile configuration

The runtime must build the profile registry from trusted deployment configuration, never from token/request fields. Required profile data includes immutable ID/version, exact issuer/audience/JWKS URL, allowed algorithms, principal kind, subject semantics, client-ID rule, activation window, and ownership/change evidence.

For the first integration, support only the explicitly configured profile(s) that the validator can safely bind. If the current adapter remains single-anchor, configure exactly one profile and reject any configuration that implies unsupported multi-profile behavior. A future multi-profile resolver must use untrusted `iss`/`aud` only as bounded local lookup hints and must never fetch a token-supplied JWKS URL.

No real issuer values, credentials, or secret material are to be copied into repository documentation or tests.

### 5.3 Compatibility and failure semantics

- Missing/malformed profile configuration: startup fails before listener bind.
- Invalid signature, unknown key, wrong issuer/audience, inactive/ambiguous profile, invalid subject/client-ID semantics, or unsupported algorithm: authentication fails closed.
- Missing required read scope: 403, preserving existing read endpoint behavior.
- Persistence/infrastructure errors remain distinct from authentication failures.
- Do not log bearer tokens, raw JWT payloads, secrets, or sensitive claim contents.
- No fallback to legacy HS256 or a second issuer if profile validation fails.

### 5.4 Binding and authorization boundary

Canonical identity does not automatically map to a Control Plane agent/operator. PR-B must not infer that `sub`, `client_id`, profile kind, or token scope grants an agent binding or operator permission.

The separate persisted binding resolution and operator-authority workstreams must define their own schema, collision analysis, bootstrap, revocation, and audit evidence.

## 6. Mandatory test matrix

| Area | Positive case | Negative / adversarial case |
| --- | --- | --- |
| Signature | valid RS256/ES256 token accepted | malformed token, invalid signature, unsupported/none algorithm rejected |
| Trust anchors | exact issuer and audience accepted | wrong issuer/audience rejected |
| Profile | exactly one active trusted profile resolves | missing, inactive, expired, duplicate/ambiguous profile rejected |
| Principal | profile-derived kind and semantics returned | token `principal_kind` cannot override profile |
| Subject/client | `sub` and `client_id` preserved distinctly | missing/blank/whitespace subject and client rule violations rejected |
| Scope | validated `control-plane:read` preserved | missing or malformed scope denied; unverified scope never accepted |
| Runtime | production runtime uses profiled adapter | nil/invalid profile prevents readiness/listener startup |
| Failure isolation | auth failure causes no repository mutation | malformed/forged identity never reaches gateway/repository |
| Compatibility | existing read route response semantics preserved | no fallback to legacy validator |
| Containment | PR-A route absence regression remains green | reconciliation endpoint remains 404 and repository call count remains zero |

## 7. Acceptance gates

- [ ] Design reviewed against the ratified Identity Architecture v1 and PR-A containment.
- [ ] Typed authentication context returns canonical principal and scopes from one validation pass.
- [ ] Profile configuration is immutable, explicit, and fail-closed.
- [ ] No caller-supplied claim structure can construct a trusted principal.
- [ ] Existing read-scope behavior remains correct.
- [ ] Existing binding and grant persistence is unchanged.
- [ ] PR-A production-router absence test passes on the stacked branch.
- [ ] Negative tests prove no repository/gateway side effect on invalid identity.
- [ ] Full CI, security scans, DCO, and independent review pass on the exact PR head.
- [ ] No staging/production mutation or deployment is performed.

## 8. Maintainer decision

**Design direction: APPROVE FOR IMPLEMENTATION PLANNING; NOT APPROVED FOR PRODUCTION ACTIVATION.**

The implementation should be the smallest adapter-composition change. If implementation requires a binding schema migration, new authority policy, multi-issuer routing, or route reactivation, stop and split that work into a separately reviewed PR.

PR-A remains the prerequisite containment. Reconciliation remains disabled until the independent persisted operator authority and durable audit controls are implemented and verified.

---

DCO: This design document is authored as a repository contribution. The implementation commits must include a valid `Signed-off-by` trailer from the actual contributor.
