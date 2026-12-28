# NAEOS Outreach — Phase 2C Authorization Middleware Boundary

**Status:** Implementation proposal / review
**Scope:** Trusted-principal context, server-defined route policy, trusted membership resolver interface, and middleware enforcement.
**Safety:** Resolver remains an injected interface; no database, credential parsing, protected business endpoint, provider call, side effect, or production deployment is wired.

## Enforcement path

1. Trusted adapter supplies issuer-qualified `identitycontract.Principal` through context.
2. Middleware validates the principal.
3. Route policy is configured by server code (`OrganizationID`, optional `WorkspaceID`, and capability), not caller claims.
4. Injected `MembershipResolver` resolves trusted membership and grants/denies for the requested tenant context.
5. Resolver errors fail closed with HTTP 403.
6. Deterministic authorization engine evaluates the request.
7. Deny does not invoke the protected handler; allow invokes it and stores the decision result in context for downstream observation.

## Response boundary

- Missing or invalid trusted principal: 401.
- Missing resolver or invalid server route policy: 403.
- Membership resolver error or authorization deny: 403.
- Authorized request: downstream handler runs.

Reason codes are not exposed in HTTP responses. The result can be retrieved from context by trusted downstream code.

## Tests

- Allow invokes handler and supplies allow result in context.
- Missing principal returns 401 and resolver/handler are not invoked.
- Resolver failure denies and skips handler.
- Explicit deny overrides grant and skips handler.
- Tenant mismatch denies and skips handler.
- Invalid server policy fails closed before resolver call.

## Deferred

Credential verification and adapter wiring; real membership resolver and persistence; HTTP route registration; durable audit/decision event; resource ownership checks; revocation and freshness; final execution-boundary revalidation; side-effect ledger; provider/execution capability; deployment.
