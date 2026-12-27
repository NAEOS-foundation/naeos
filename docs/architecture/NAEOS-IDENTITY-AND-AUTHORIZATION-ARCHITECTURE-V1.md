# NAEOS Identity and Authorization Architecture v1

**Status:** RATIFIED — ARCHITECTURE BASELINE; IMPLEMENTATION AND DEPLOYMENT REMAIN GATED  
**Scope:** Architecture decision record and implementation boundaries  
**Target:** Staging-first design; production separately gated  
**Related work:** PRs #926, #927, #928, and #929  
**Security posture:** Fail closed; no credential, database, or deployment changes are authorized by this document

## 1. Decision summary

NAEOS will own its canonical principal model, token trust profiles, authorization policy, service/workload identity lifecycle, and authorization evidence.

NAEOS will **not** invent a JWT format, signing algorithm, cryptographic primitive, or proprietary token protocol. Access tokens remain standard JWTs (RFC 7519) signed with established algorithms and validated using explicit issuer/audience trust profiles.

External identity providers, including Supabase, may authenticate principals. They remain identity providers rather than the sole source of NAEOS authorization. NAEOS may later issue its own short-lived access tokens for service and workload identities. Human authentication remains delegated to a reviewed OIDC provider in v1; a NAEOS human login/password system is out of scope.

This is an architecture decision, not approval to replace the current Supabase integration, create signing credentials, deploy an issuer, alter shared databases, or enable privileged routes.

## 2. Context and current repository facts

The current repository contains multiple JWT-related paths that must not be conflated:

1. `internal/api/jwt.go` contains a legacy HS256 `JWTValidator` that can generate and validate tokens. It validates signature and temporal claims, but it is not an adequate cross-service trust architecture by itself: it does not establish an explicit issuer/audience trust profile or asymmetric public-key distribution.
2. `internal/api/jwks.go` contains a JWKS-backed service-token validator. It accepts RS256 and ES256 and validates the configured issuer/audience, expiry, not-before, and issued-at claims. PR #937 is merged: the validator preserves the signed `sub` and `client_id` as distinct fields, along with verified issuer, audience, and signing algorithm. It does not substitute `client_id` for `sub`.
3. PR #940 adds `ProfiledJWKSValidator` and the immutable token-profile registry adapter. These primitives validate a raw bearer credential before resolving a canonical principal, but they are not yet wired into the production Control Plane runtime composition. `ProductionIdentityConfig` in `internal/controlplane/production_auth.go` still configures a single issuer, audience, and JWKS endpoint; the production runtime therefore does not yet enforce the versioned profile registry or profile-derived principal kind.
4. The control-plane binding model currently uses the issuer/subject/client tuple. It must not be silently reinterpreted as already persisting audience, profile ID, or principal kind.
5. `ProductionRuntime.ProductionHandler` currently registers `POST /api/control-plane/executions/{executionID}/reconcile`. The handler requires a configured evidence verifier and the `naeos:execution:reconcile` token scope, then records the token subject as the reconciler identity. The inspected handler does not establish a separate persisted operator-authority decision or use the profiled canonical-principal adapter. Therefore the route cannot be described as categorically unavailable (HTTP 503); its current conditional exposure is a Phase 0 security gap that must be resolved before the route is enabled for operational use.

These facts imply a staged architecture. The legacy HS256 path must not become the NAEOS service issuer merely because token generation already exists. Existing user-token consumers and compatibility requirements need a separate inventory and migration plan.

## 3. Goals and non-goals

### Goals

- Establish one canonical, issuer-qualified principal representation across NAEOS services.
- Separate authentication, token validation, authorization, runtime execution, and evidence.
- Support external human identity providers and NAEOS-managed service/workload identities.
- Make token profiles deterministic, versioned, and fail-closed.
- Restrict tokens to explicit audiences and short lifetimes.
- Make key rotation, revocation, and incident response operable.
- Keep authorization decisions server-side and scoped to capability, tenant, environment, and target.
- Preserve independent audit evidence for privileged decisions and mutations.

### Non-goals

- Creating a new cryptographic protocol or signing algorithm.
- Replacing Supabase or every existing JWT consumer in one change.
- Building a NAEOS human password store or social-login system in v1.
- Treating JWT scopes or role claims as sufficient NAEOS authority.
- Putting private signing keys in application configuration, source code, container images, or JWTs.
- Enabling binding administration or execution reconciliation before their separate authority and audit gates pass.
- Applying shared staging or production migrations.

## 4. Target architecture

The logical trust path is:

`External IdP / NAEOS Workload Identity`
→ `Token Profile Resolution`
→ `Cryptographic and Claim Validation`
→ `Canonical Principal Resolution`
→ `NAEOS Policy Evaluation`
→ `Final-Boundary Authorization Revalidation`
→ `Runtime Execution`
→ `Observation and Durable Evidence`

### 4.1 Identity providers

- **Human principals:** authenticated by a selected OIDC provider. NAEOS maps the verified issuer-qualified subject to a canonical human principal. Supabase may remain this provider if its actual issuer, audience, subject stability, key publication, and claim contract are verified.
- **Service principals:** represent named NAEOS services such as CRM, Intelligence, and Core. Each service has a distinct identity and audience-restricted credentials.
- **Workload principals:** represent a running workload or deployment instance where the infrastructure can provide trustworthy workload identity. Do not infer workload identity from a caller-controlled header, hostname, or `client_id`.

A principal kind is a NAEOS trust classification. It is derived from the uniquely selected, trusted token profile or authenticated workload attestation—not from a caller-supplied claim or the shape/presence of `sub` or `client_id`.

### 4.2 Token profile registry

A token profile is selected in two trust stages. Before signature verification, the token's `iss` and `aud` values are untrusted and may be used only as bounded lookup hints against the locally configured profile registry. The lookup must yield exactly one candidate profile; it must never fetch a JWKS URL supplied by the token. The validator then uses only that candidate's preconfigured JWKS URL and algorithm allowlist to verify the signature and registered claims, including exact issuer and audience equality. Only after that validation succeeds may the issuer and audience be treated as verified. Zero or multiple candidate profiles fail closed.

A profile contains:

- immutable profile ID and monotonically increasing version;
- exact issuer and one audience identifier;
- trusted JWKS URI and allowed signing algorithms;
- expected principal kind and subject semantics;
- explicit required/optional/forbidden claim rules;
- client ID semantics (required, optional, or forbidden);
- accepted scope representation and permitted capability vocabulary;
- activation state and validity interval;
- profile owner and change/evidence reference.

Exactly one active profile must match. Zero or multiple matches, unsupported algorithms, invalid claim types, missing required claims, expired profile versions, or unknown keys fail closed. No fallback profile, issuer rewriting, audience rewriting, or silent normalization is allowed.

The profile registry is trusted configuration. Token callers cannot create, select, or modify profiles. The selected profile ID/version is included in the canonical authentication context and in security-relevant audit evidence.

### 4.3 Canonical principal key

The target canonical principal key is:

`(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`

All components have explicit semantics. Issuer and audience are exact configured identifiers. Subject and client identifiers are opaque and case-sensitive. An optional absent client ID is represented as the exact empty value and never as a wildcard.

The current three-part binding schema remains unchanged until a separate migration PR defines mapping, collision analysis, rollback, and disposable PostgreSQL tests. Existing records must not be backfilled with inferred principal kinds.

## 5. NAEOS token issuer

### 5.1 Issuance boundary

A NAEOS-owned issuer may issue access tokens only for NAEOS-managed service/workload principals in its initial release. It must not mint human identities merely because a caller presents a Supabase token. A later token-exchange capability may accept an externally authenticated token and issue a narrower NAEOS token only after validating the external profile and resolving the canonical principal.

Token exchange should follow a reviewed standard protocol (OAuth 2.0 Token Exchange, RFC 8693) or a deliberately constrained equivalent contract. It must not become an arbitrary JWT signing endpoint.

The issuer must authenticate the calling workload through a trusted mechanism, resolve its registered identity, evaluate issuance policy, and issue only the minimum audience/capability/lifetime requested and authorized. Callers cannot choose arbitrary `iss`, `sub`, `principal_kind`, `aud`, or privilege-bearing claims.

### 5.2 Access-token profile

Use standard JWT registered claims where applicable:

- `iss`: stable NAEOS issuer identifier;
- `sub`: stable opaque principal identifier;
- `aud`: one intended NAEOS service audience for service-to-service access;
- `exp`, `iat`, `nbf`: bounded temporal validity;
- `jti`: unique token identifier when required for revocation or replay investigation;
- `kid`: signing-key identifier in the JOSE header.

A scope/capability claim may express the requested operation vocabulary, but it is not sufficient authorization. NAEOS policy must independently resolve active principal authority and enforce tenant, environment, and target scope. Do not put secrets, private keys, long-lived grants, or mutable authorization state in the token.

Initial service access-token lifetime target: **5–10 minutes**, subject to clock-skew and operational review. Refresh credentials, if needed, remain server-side and are not issued to general-purpose agents. No refresh-token flow is part of the first issuer milestone.

### 5.3 Signing and key custody

- Prefer asymmetric signing so resource services receive public keys only.
- Select an algorithm supported by the maintained validator and approved cryptographic libraries. RS256/ES256 are already implemented in the JWKS service validator; EdDSA/Ed25519 requires explicit library, interoperability, and security review before adoption.
- Keep private signing keys in a managed KMS/HSM or equivalent controlled key service. Do not store them in the repository, application logs, image layers, or ordinary environment variables.
- Publish public keys through a stable HTTPS JWKS endpoint with unique, non-reused `kid` values.
- Rotate keys with a documented overlap period: publish new public key before signing with it; stop signing with old key; retain old public key only for the maximum accepted token lifetime plus bounded clock skew; then remove it.
- Unknown `kid`, duplicate/ambiguous key IDs, unsupported algorithm, key-type/algorithm mismatch, or invalid JWKS response fails closed.
- Define emergency key revocation, compromised-key response, audit trail, and recovery procedure before production.

### 5.4 JWKS and validator operations

Resource services validate locally using the selected profile and trusted JWKS. JWKS fetching must use HTTPS, bounded response size/time, no untrusted redirects, and controlled caching. Unknown-key refresh behavior must be bounded to prevent attacker-driven fetch amplification. Cache staleness and behavior during issuer/JWKS outage must be explicit; no indefinite stale-key acceptance.

A token validator returns verified authentication context, not an authorization decision. It must not log bearer tokens or sensitive claim payloads.

## 6. Authorization is separate from authentication

The policy engine evaluates the canonical principal, requested capability, tenant, environment, target, resource state, and applicable policy version. A valid signature or provider scope alone never grants NAEOS authority.

Required controls:

- explicit capability allowlist per service and endpoint;
- exact audience restriction and no cross-service token reuse;
- persisted NAEOS authority mapping for privileged operators;
- bounded tenant/environment/target scope; empty scope means no authority;
- deny on zero or multiple applicable authority records;
- revalidation at the last controllable mutation boundary;
- atomic compare-and-set state transition and append-only audit for privileged writes;
- idempotency and explicit UNKNOWN outcome after ambiguous commit;
- revocation and expiry checks at authorization time.

The control-plane reconciliation route must not be exposed for operational use until its independent persisted operator-authority and canonical-attribution requirements are satisfied. The current repository registers this route behind a configured evidence verifier and a token-scope check, but that is not equivalent to persisted operator authorization or canonical principal attribution; treat this as a security gap requiring a separately reviewed remediation before enabling or relying on the route. Binding lifecycle writes remain disabled until their own authorization, bootstrap, persistence, and audit requirements pass.

## 7. Supabase coexistence and migration

Supabase is treated as an external identity provider, not as the NAEOS policy engine. The current Supabase/service JWT contract is not assumed. Before a profile is enabled, verify from trusted configuration and non-secret test evidence:

1. exact issuer value;
2. exact audience value and whether it is string or array;
3. stable, non-empty `sub` semantics;
4. `client_id` presence/absence and semantics;
5. actual signing algorithms and JWKS behavior;
6. scope claim representation;
7. expiry, not-before, issued-at, and clock-skew behavior;
8. key rotation and unknown-`kid` behavior.

Never expose signing secrets or service-role keys while collecting evidence.

Migration is incremental:

1. inventory every JWT producer, validator, route, audience, and token consumer;
2. define explicit profiles for existing external issuers without changing their behavior;
3. introduce canonical principal resolution in shadow/read-only mode;
4. introduce the NAEOS service/workload issuer for one non-privileged service-to-service use case;
5. validate audience separation, least privilege, key rotation, expiry, and revocation in disposable test environments;
6. migrate one consumer at a time with rollback and compatibility evidence;
7. only then consider replacing or deprecating individual legacy HS256 paths.

No big-bang cutover. The legacy HS256 validator is not to be used for new cross-service credentials. Its existing consumers must be inventoried before deprecation or behavior changes.

## 8. Threat model and mandatory tests

The implementation must test at least:

- wrong issuer, audience, profile, profile version, or principal kind;
- duplicate/ambiguous active profiles;
- missing, empty, malformed, or wrong-type `sub`;
- required/optional/forbidden `client_id` semantics;
- token-controlled `principal_kind` cannot override profile-derived kind;
- unsupported `alg`, `none`, algorithm/key-type confusion, malformed signature, unknown/duplicate `kid`;
- expired, not-yet-valid, future-issued, and excessive-lifetime tokens;
- JWKS timeout, redirect, oversized response, malformed document, stale cache, key rotation, and unknown-key refresh limits;
- wrong service audience and cross-service token replay;
- revoked/disabled principal and expired authority;
- scope present but persisted NAEOS authority absent;
- tenant/environment/target mismatch and ambiguous authority;
- final-boundary authority version change and concurrent mutation;
- token, private key, or secret never appears in logs or error responses;
- denial has zero state and audit side effects;
- ambiguous commit is UNKNOWN and not blindly retried.

Use deterministic unit tests and disposable integration infrastructure. Shared Supabase staging and production are not test fixtures for initial implementation.

## 9. Delivery plan and gates

### Phase 0 — Architecture and inventory

- Record the explicit architecture ratification and maintain accountable ownership for issuer operations, key custody, profile governance, operator bootstrap, and audit retention.
- Inventory JWT generation/validation and all consumers.
- Verify the actual Supabase claim contract without exposing secrets.
- Decide issuer hosting boundary and KMS/HSM availability.

**Exit gate:** no unresolved issuer/subject/audience semantics for the first target profile; no production credential created.

### Phase 1 — Profile registry library

- Implement a side-effect-free, immutable profile registry and deterministic resolver.
- Derive principal kind from the selected profile.
- Keep the registry limited to trusted profile configuration and exact issuer/audience profile selection.
- Do not accept decoded JWT claims or a caller-constructible `VerifiedClaims` DTO in this package.
- Add unit/security tests for ambiguous, inactive, expired, malformed, and adversarial profile configuration.
- Do not wire it into production routes yet.

**Exit gate:** all profile resolver tests pass; the registry has no API that turns caller-supplied claims into a canonical principal; no authorization or runtime behavior changes.

### Phase 2 — Canonical authentication context

- Implement the canonical-principal adapter at the JWT verification boundary. Its public entry point accepts the raw credential and invokes the configured cryptographic validator internally.
- Only after signature and registered-claim validation may the adapter resolve the exact trusted profile and apply subject/client-ID semantics.
- Do not expose an API that accepts caller-constructed verified-claim structs as proof of validation.
- Keep existing binding persistence unchanged.
- Add read-only/shadow comparison tests and explicit mismatch telemetry without logging tokens or sensitive claims.

**Exit gate:** an unverified or malformed token cannot reach canonical principal resolution; deterministic mapping, no identity collision, and no inferred principal kind.

### Phase 3 — NAEOS service/workload issuer

- Implement issuer and key-provider interface using managed signing keys.
- Publish JWKS and implement bounded rotation/revocation operations.
- Issue short-lived audience-specific tokens only to registered service/workload identities.
- Keep the first deployment non-production and isolated.

**Exit gate:** independent security review, key custody evidence, rotation and outage tests, least-privilege issuance tests.

### Phase 4 — Token exchange and consumer migration

- Implement constrained RFC 8693-compatible exchange only if a concrete consumer requires it.
- Migrate one service consumer at a time.
- Retain external IdP support and rollback path.

**Exit gate:** no cross-audience replay, no privilege expansion, verified rollback.

### Phase 5 — Privileged control-plane integration

- Separately implement persisted binding-admin and reconciliation authority.
- Complete dual-control first-admin bootstrap and atomic audit.
- Re-enable privileged routes only after all specific security gates pass.

**Exit gate:** independent security review and explicit staging/production authorization.

## 10. Governance and change control

Any change to issuer, audience, profile semantics, allowed algorithms, principal kind, subject/client interpretation, key custody, token lifetime, or authority mapping is a security-sensitive trust change. It requires versioned review, tests, an accountable owner, and auditable rollout evidence.

A profile change must not silently reinterpret already-issued tokens or persisted principal bindings. Unsupported profile versions fail closed. Rollback must restore a known-good profile/key configuration without reactivating revoked principals or authorities.

### 10.1 Ratification record

**Decision:** RATIFIED as the NAEOS Identity and Authorization Architecture v1 baseline.  
**Ratified by:** Founder / accountable project owner (`@bayu911-source`).  
**Ratification date:** 2026-12-05.  
**Evidence:** Explicit approval in the NAEOS project conversation on 2026-12-05.

Ratification approves this document as the governing architecture baseline for staged implementation and design conformance. It does not waive any phase exit gate, security review, test requirement, or change-control requirement. In particular, it does **not** select an issuer hosting provider or KMS/HSM vendor, create or authorize creation/export of signing keys, authorize database or shared-staging changes, enable token issuance, approve privileged-route activation, or authorize production deployment. Those actions require their own documented decisions and approvals.

Implementation remains incremental and fail-closed. Each implementation PR must identify its phase, remain isolated to its approved scope, include relevant threat-model and negative-test evidence, carry DCO/sign-off, and pass required CI before merge. Production use remains separately gated.
This ADR does not ratify the design or authorize schema changes, secret creation, deployment, or production use. Keep all implementation PRs draft until tests, threat-model review, DCO/sign-off, and CI gates pass.

### 10.1 Accountable operational ownership

**Founder-designated accountable owner:** Bayu (GitHub: `@bayu911-source`).  
**Acceptance recorded:** 2026-12-05, by explicit owner confirmation in the project conversation.

The accountable owner is responsible for governance and operational sign-off across:
- issuer operations and lifecycle;
- signing-key custody policy, access governance, rotation/revocation approval, and incident accountability;
- token-profile governance and approval of trust-semantic changes;
- service/workload identity bootstrap and lifecycle governance;
- audit-retention policy, access oversight, and evidence-review accountability.

This designation establishes one accountable decision owner; it does not imply that the owner personally handles raw private keys or bypasses separation of duties. Any production signing key must remain in an approved managed KMS/HSM or equivalent controlled service, with least-privilege access, auditable operations, recovery controls, and independently verifiable evidence. Technical operators or service providers may perform delegated tasks only under the owner's approved policy and access controls.

The following remain explicit pre-deployment decisions and are not inferred by this appointment: issuer hosting boundary, KMS/HSM provider and key configuration, operational access principals, audit storage/retention duration, incident escalation contacts, recovery objectives, and production approval authority. Record those decisions and evidence before enabling any deployed issuer.

Owner acceptance does **not** ratify this ADR, select a KMS vendor, authorize creation or export of signing keys, authorize database or staging changes, enable token issuance, or approve production deployment. Those remain separate gated decisions.
