# PR-B — Typed Authentication Context Design Addendum

**Status:** Design clarification; implementation not started  
**Parent contract:** `PR-B-CANONICAL-IDENTITY-ADAPTER-IMPLEMENTATION-CONTRACT.md`  
**Dependency:** PR-A containment branch / PR #956  
**Security boundary:** Authentication only. No operator authority, database changes, or reconciliation activation.

## 1. Decision

The production identity boundary should return one opaque authentication result produced by one cryptographic JWT validation pass. That result must carry:

- the trusted-profile-derived `CanonicalPrincipal`;
- the original verified `scope` string;
- the original verified `scopes` list;
- a validity check and scope membership helper.

The result must not expose a public constructor that accepts caller-supplied claims. Its fields should remain unexported, with read-only accessors and defensive copies for slices. The zero value must be invalid.

Suggested API shape (design sketch, not committed implementation):

```go
type VerifiedAuthentication struct {
    principal CanonicalPrincipal
    scope     string
    scopes    []string
}

func (a VerifiedAuthentication) Valid() bool
func (a VerifiedAuthentication) Principal() CanonicalPrincipal
func (a VerifiedAuthentication) HasScope(expected string) bool
func (a VerifiedAuthentication) Scopes() []string
```

The only non-zero value should be constructed inside the `api` package after the raw token has passed signature/registered-claim validation and trusted profile resolution. The production runtime consumes this result; it must not separately call `JWKSValidator.Validate` and `ValidateAndResolvePrincipal` for the same token.

## 2. One-pass validator contract

Add a single adapter method conceptually equivalent to:

```go
func (v *ProfiledJWKSValidator) Authenticate(
    ctx context.Context,
    rawToken string,
) (VerifiedAuthentication, error)
```

The method must:

1. reject nil/uninitialized validator state;
2. call the configured `JWKSValidator.Validate` exactly once;
3. resolve exactly one trusted profile using the validated issuer and the single configured audience;
4. enforce the profile's algorithm, subject, client-ID and validity rules;
5. construct the opaque result from the same validated claims object;
6. return no partial principal or scopes on any error.

The existing `ValidateAndResolvePrincipal` may remain as a compatibility wrapper for package callers, but production Control Plane composition must use `Authenticate`. Do not introduce a second JWT parser or validator.

## 3. Runtime migration boundary

Change the production runtime identity interface from a claims-returning validator to an authentication-context interface. Update all consumers coherently:

- `authorizationHandler`: use the verified principal's subject as the same legacy subject value currently used for agent binding, pending a separate binding-resolution workstream. Do not use `client_id` as a substitute and do not infer permissions from principal kind.
- `readAuthorizationHandler`: require `HasScope("control-plane:read")` on the same authentication result. Preserve the current 401/403 distinction.
- `reconciliationHandler`: if retained for direct contract tests, consume the same authentication context and check the same validated reconciliation scope. It remains unmounted from `ProductionHandler()` due to PR-A and must not gain operator authority in PR-B.

No new scope is required for the existing authorization POST route in this slice; adding one would be an authorization behavior change outside the stated compatibility scope.

## 4. Scope preservation semantics

Scope handling must preserve the existing contract:

- whitespace-delimited values in the JWT `scope` claim;
- exact scope matching;
- entries in JWT `scopes` compared using the existing trim behavior;
- no scopes are synthesized from principal kind, subject, client ID, or profile metadata.

A defensive-copy accessor must prevent callers from mutating the authentication result's internal scope slice. A missing read scope remains HTTP 403 after successful authentication; an invalid token remains HTTP 401.

## 5. Trusted profile configuration — unresolved production input

The current production command configures only issuer, audience, and JWKS URL. The repository contains no authoritative production values for:

- immutable profile ID and version;
- principal kind;
- subject semantics;
- client-ID rule;
- allowed algorithm set;
- profile activation and validity window.

The test fixture `supabase-service-v1` is synthetic test data and is not evidence of the deployed provider's real semantics.

Therefore:

1. Do not hardcode the test fixture as production configuration.
2. Do not infer `PrincipalService`, `SubjectServicePrincipal`, or `ClientIDRequired` from the existing environment variable names.
3. Do not silently add mandatory production environment variables in a way that could unexpectedly break an existing deployment.
4. Before runtime integration, document a backward-compatible configuration contract and obtain the actual profile values from an authoritative deployment/configuration source.
5. Until that source is verified, profile composition must fail closed in tests and the implementation branch must not be deployed.

The first supported production configuration remains exactly one profile pinned to the existing issuer/audience/JWKS trust anchor. Multi-profile routing is a separate design.

## 6. Compatibility and security tests

Required focused tests for the eventual implementation:

- adapter invokes cryptographic validation once per authentication call;
- valid token returns principal and scopes from the same claims;
- caller cannot construct a valid non-zero authentication context outside the `api` package;
- zero-value context is invalid and grants no scope;
- mutating a returned scopes slice does not mutate internal state;
- invalid signature, issuer, audience, algorithm, profile, subject or client-ID rule returns no context;
- production read endpoint still returns 401 for invalid credentials and 403 for valid credentials lacking `control-plane:read`;
- authorization endpoint preserves current subject-to-agent behavior without substituting client ID;
- reconciliation remains absent from the production mux (PR-A regression test);
- no repository mutation occurs for invalid authentication;
- startup fails before listener bind when trusted profile configuration is absent or invalid.

Use synthetic issuer/JWKS fixtures only. No live credentials, remote staging, production identity provider, database mutation, secret access, or deployment.

## 7. Open gate before implementation

The following are required before coding or changing production configuration:

- independent review of PR-A containment and PR-B design;
- verified source for the actual production token-profile semantics;
- approved backward-compatible profile configuration shape;
- confirmation that the existing `sub` value is still the correct legacy binding key for the current Control Plane authorization route.

**Maintainer disposition:** design clarified; runtime implementation remains NOT STARTED; merge remains NO-GO. PR-A containment must remain in the base. No operator authority or reconciliation activation is implied.
