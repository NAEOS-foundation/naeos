# NAEOS Outreach — Phase 2D Trusted Identity, Membership, and Authorization Audit Contract

**Status:** Architecture proposal — review and ratification required  
**Baseline:** Phase 2A identity contract, Phase 2B deterministic authorization core, Phase 2C HTTP authorization middleware  
**Scope:** Define adapter, membership-resolution, decision-audit, and handler-release contracts. This document does not implement or wire credentials, persistence, protected routes, providers, or production behavior.

## 1. Objective and non-goals

Phase 2D closes the contract gap between the Phase 2C middleware boundary and a future protected request path. It defines how a trusted identity becomes a tenant-scoped authorization decision, and how durable evidence gates release to a protected handler.

This phase is design-only. It must not:
- parse or verify credentials in the HTTP middleware or route handler;
- accept caller-supplied roles, tenant membership, grants, or capabilities as authority;
- connect a live identity provider or membership database;
- register a protected business route or invoke a provider;
- perform a business side effect or change production infrastructure.

No Phase 2D implementation is approved by this proposal alone.

## 2. Authority and enforcement sequence

The only permitted future protected-request sequence is:

1. **Trusted identity adapter:** verify the presented credential against a configured issuer/trust profile and derive an issuer-qualified principal.
2. **Server policy binding:** select a server-owned route policy and requested organization/workspace scope. Never derive capability or tenant authority from caller-controlled headers, body, query, or unverified claims.
3. **Membership resolver:** obtain one authoritative, tenant-scoped membership snapshot for the principal and requested scope.
4. **Deterministic policy evaluation:** evaluate the Phase 2B engine using the trusted principal, server route policy, and resolved snapshot.
5. **Durable decision audit:** append an immutable evidence event for the authorization result and wait for durable commit acknowledgement.
6. **Handler release:** invoke the protected handler only when the decision is ALLOW and the audit append has succeeded.

The middleware must not call the handler before step 5 completes. Any unknown, stale, malformed, inconsistent, unavailable, or unsupported input fails closed. The model, client, identity adapter, and membership resolver cannot grant authority by themselves; only the server policy engine decides.

## 3. Trusted identity adapter contract

The adapter is the sole credential-verification boundary. Its future contract should return:
- Principal: the existing Phase 2A issuer + subject pair, preserving exact values;
- IdentityEvidence: configured issuer/trust-profile identifier, credential type, authentication time, and a non-secret verification/key-set version;
- RequestIdentityContext: a correlation/request identifier and verified authentication context.

Verification requirements before an adapter can be accepted:
- issuer is explicitly trusted/configured; arbitrary issuers are rejected;
- signature is verified using an issuer-bound allowed algorithm and trusted key set;
- audience and token purpose/type match this service;
- expiration and not-before constraints are enforced with bounded clock skew;
- key rotation and unknown/retired key behavior are explicit and fail closed;
- issuer and subject are non-empty and pass the exact Phase 2A principal validation;
- no roles, organization membership, workspace membership, or capability grant are inferred from untrusted client metadata.

The adapter must never place raw credentials, bearer tokens, refresh tokens, private keys, or full credential claims into logs, audit events, error messages, or downstream context. Credential verification errors must not disclose cryptographic or issuer internals to the caller.

**Boundary:** Phase 2A's Adapter interface is currently a minimal contract, not proof of verification. It must not be treated as production-ready until the verification profile and adversarial tests above are implemented and reviewed.

## 4. Membership resolver contract

The membership resolver is a server-side authority lookup, not an authorization engine. It returns one internally consistent snapshot for:
- issuer-qualified principal;
- requested organization ID;
- requested workspace ID (empty only for organization scope);
- membership status;
- grants and explicit denies;
- membership/snapshot revision;
- source/authority identifier;
- resolved_at and valid_until (or an equivalent bounded freshness contract).

Required semantics:
- only ACTIVE membership can be considered;
- SUSPENDED, REVOKED, missing, ambiguous, or contradictory membership denies;
- organization ID must exactly match the requested organization;
- workspace-bound membership must match the requested workspace exactly;
- organization-wide membership may be used for workspace requests only where the capability's registered scope permits it;
- explicit capability deny overrides any grant;
- resolver output is trusted only when its schema/version and provenance are recognized;
- resolver errors, timeout, stale snapshot, unknown status, missing revision, or integrity mismatch produce an INDETERMINATE result and never ALLOW;
- resolver must not silently fall back to caller claims, cached stale membership, or a different tenant.

The resolver contract should return a typed snapshot plus a typed error/result classification. Do not encode errors as an empty membership, because that would erase the distinction between a legitimate no-membership denial and an unavailable/indeterminate authority source.

Freshness is bounded by policy. A snapshot past valid_until is unusable. Revocation freshness and cache invalidation must be tested before any live integration is enabled.

## 5. Authorization decision and durable audit contract

### 5.1 Event schema

Define a versioned immutable event (proposed schema name: naeos.outreach.authorization_decision.v1) with at least:

| Field | Requirement |
|---|---|
| event_id | Unique immutable event identifier |
| event_type | AUTHORIZATION_DECISION |
| occurred_at | UTC timestamp from trusted server clock |
| request_id | Stable request/correlation identifier |
| decision_id | Unique decision attempt identifier |
| principal_issuer | Exact verified issuer |
| principal_ref | Stable privacy-preserving reference to subject; do not store credentials |
| organization_id | Server-selected tenant scope |
| workspace_id | Server-selected workspace scope, nullable only for org scope |
| capability | Server-registered capability name |
| decision | ALLOW, DENY, or INDETERMINATE |
| reason_code | Stable, non-secret reason code |
| policy_id / policy_version | Exact policy identity and version used |
| membership_revision | Exact resolver snapshot/revision used, when available |
| membership_source | Trusted authority/source identifier, when available |
| identity_profile_version | Identity trust-profile version used |
| audit_schema_version | Event schema version |

principal_ref should be a keyed, rotation-aware pseudonymous reference derived from the issuer-qualified subject (or an approved opaque subject key). The key material must remain outside the event store. Do not put bearer tokens, raw credentials, secrets, full claims, or unnecessary personal data in the event. A later privacy/retention decision must define re-identification access, key rotation, retention, and deletion obligations.

### 5.2 Persistence semantics

The future audit repository must provide:
- append-only semantics for authorization decision events;
- durable commit acknowledgement before returning success to middleware;
- uniqueness/idempotency for a decision attempt, without collapsing distinct legitimate requests;
- integrity validation for event schema and required fields;
- tenant-safe access controls and auditable read access;
- explicit retention, backup, recovery, and operational failure behavior.

A successful in-memory append, stdout write, buffered write, or best-effort asynchronous enqueue is not sufficient evidence of durable persistence. The repository must document what a successful commit acknowledgement guarantees under process crash, host failure, and database failover.

Do not assume the existing generic audit helpers satisfy this contract. In particular, memory/stdout sinks are test/diagnostic mechanisms, and a file append without an established fsync/recovery contract is not by itself the durable authorization gate.

### 5.3 Required ordering and failure behavior

- ALLOW + durable audit commit: handler may be released.
- DENY + durable audit commit: return forbidden; handler is never called.
- INDETERMINATE + durable audit commit: return unavailable/deny; handler is never called.
- Audit append error, timeout, invalid acknowledgement, or unknown commit outcome: return an unavailable/fail-closed response; handler is never called.
- If commit outcome is unknown, do not retry with a new decision ID and risk duplicate or conflicting evidence. Reconcile using the same decision ID/idempotency key before any retry or release.
- If audit is unavailable, do not bypass it, downgrade to a memory sink, or release the handler.

The handler release condition is:

**decision == ALLOW AND durable_audit_commit == CONFIRMED**

This is a pre-handler authorization evidence gate, not proof that a later business side effect succeeded. Execution outcomes require a separate execution/side-effect ledger and observation contract.

## 6. Middleware composition contract

Phase 2C currently resolves membership, evaluates, and invokes the next handler on ALLOW. Before any protected route is wired, its composition must be revised so the durable audit gate is mandatory.

Proposed dependency boundaries:
- IdentityAdapter: verifies credential and returns verified identity context;
- MembershipResolver: returns a trusted, versioned membership snapshot;
- AuthorizationEngine: pure decision function (existing Phase 2B engine);
- AuthorizationAuditRepository: append and confirm durable decision evidence;
- ProtectedHandler: invoked only after the release condition is satisfied.

Do not add a callback/executor/provider dependency to the decision engine. Do not let a handler interpret an ALLOW result as reusable authority for a different request, tenant, capability, or later time.

Authentication failure before a principal exists may be recorded as a separate authentication/security event. Once a trusted principal and authorization attempt exist, every ALLOW, DENY, or INDETERMINATE decision must pass through the durable decision-audit contract before any protected handler can run.

## 7. Failure and security test matrix

The implementation phase must prove, with handler invocation counters and persisted event assertions:

| Scenario | Expected decision/HTTP class | Resolver | Audit | Handler |
|---|---|---:|---:|---:|
| Valid identity, active membership, grant | ALLOW / success | 1 | durable ALLOW event | invoked only after commit |
| Missing/invalid credential | unauthenticated | 0 | auth-failure event where configured | never |
| Untrusted issuer, bad signature, wrong audience/type, expired token | unauthenticated | 0 | auth-failure event where configured | never |
| Missing/inactive/suspended/revoked membership | DENY | 1 | durable DENY event | never |
| Tenant/workspace mismatch | DENY | 1 | durable DENY event | never |
| Explicit deny overrides grant | DENY | 1 | durable DENY event | never |
| Unknown capability or scope mismatch | DENY | 1 | durable DENY event | never |
| Resolver timeout/error/stale or malformed snapshot | INDETERMINATE | 1 | durable INDETERMINATE event | never |
| Audit repository unavailable or rejects event | INDETERMINATE/unavailable | as applicable | commit not confirmed | never |
| Audit commit outcome unknown | INDETERMINATE/unavailable | as applicable | reconcile same decision ID | never before reconciliation |
| Duplicate delivery of same decision attempt | same canonical event | as applicable | idempotent, no conflicting duplicate | never twice |
| Concurrent membership revocation | deny or revalidation required | authoritative revision | revision captured | no stale ALLOW release |
| Cross-tenant cache key collision | DENY / isolation failure | tenant-qualified lookup | denied event | never |
| Handler panics after release | execution failure, not auth failure | no implicit retry | separate execution observation | invocation already occurred |

Tests must also prove that raw credentials and secrets never appear in events, logs, responses, or error strings; that event schema/version mismatches fail closed; and that audit storage cannot be read or mutated across tenants without authorization.

## 8. HTTP response guidance

Keep client responses generic:
- missing/invalid authentication: 401;
- authorization deny: 403;
- resolver or audit infrastructure unavailable/indeterminate: 503 (or a documented equivalent that never invokes the handler).

Do not return internal reason details, membership data, policy contents, issuer key metadata, or storage errors. Record stable internal reason codes in the protected audit event.

## 9. Implementation gates and rollout sequence

No implementation or route activation until the design is ratified and the following gates are independently verified:

1. **Contract ratification:** identity verification profile, membership snapshot schema/freshness, audit event schema, privacy/retention, and commit semantics approved.
2. **Adapter-only implementation:** issuer allowlist, cryptographic verification, audience/type/time checks, key rotation, and adversarial tests; no protected route.
3. **Resolver-only implementation:** server-side tenant-qualified lookup, revision/freshness/revocation semantics, isolation tests; no protected route.
4. **Audit repository implementation:** append-only durable store, idempotent decision IDs, failure/reconciliation tests, crash/failover evidence.
5. **Middleware composition:** mandatory audit-before-handler gate, handler-not-invoked tests for every deny/indeterminate/audit-failure case.
6. **Independent security review:** identity spoofing, confused deputy, tenant isolation, cache/revocation races, event tampering, privacy, and bypass analysis.
7. **Separate approval for protected route wiring and any provider/side-effect capability.** Staging first; production remains out of scope without explicit authorization.

## 10. Existing repository alignment

- Phase 2A defines the issuer-qualified Principal; it remains identity-only.
- Phase 2B provides the deterministic side-effect-free authorization engine; its ALLOW result is not a reusable execution token.
- Phase 2C provides a fail-closed middleware boundary and injected resolver interface, but currently has no durable authorization audit gate.
- The repository's control-plane authorization decision service demonstrates the useful pattern of committing decision evidence before returning a usable decision. Its domain model must not be coupled into Outreach without a separately reviewed adapter/contract.
- The generic internal/audit package has multiple sink types and does not, by itself, establish the durability guarantees required by this contract.

## 11. Ratification questions

The following must be decided before implementation:
1. Which issuer(s), audience, credential type, and verification/key-rotation profile are authoritative for Outreach?
2. Which service/database is the canonical source for organization/workspace membership and capability grants?
3. What is the maximum membership snapshot age and revocation propagation target?
4. Which durable store provides append-only authorization evidence and what exact commit/failover guarantee does it provide?
5. What keyed pseudonymous principal reference, key custody, retention, and audit-read policy are approved?

Until these decisions are ratified, adapter, resolver, audit storage, protected route wiring, provider execution, and production deployment remain disabled.
