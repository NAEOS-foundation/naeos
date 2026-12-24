# ADR: Cloud Execution Authorization Integration

- **Status:** Proposed — awaiting architecture ratification
- **Date:** 2026-12-15
- **Owners:** NAEOS architecture and security maintainers
- **Related:** Issue #947; docs/architecture/production-authorization-execution-separation.md

## 1. Context

NAEOS has three related but distinct mechanisms:

1. internal/governance/control.ControlPlane evaluates governance policy requests and supports decision revalidation.
2. internal/runtime/gateway.ExecutionGateway enforces guarded tool execution, optional revalidation, invocation replay protection, and observation for its configured sandbox path.
3. internal/controlplane.RepositoryDecisionGateway provides repository-backed action/grant decisions and ledger-backed evidence for the production Control Plane.

Cloud deployment and destruction currently use internal/cloud adapters and TerraformRunner directly. The shared deploy/destroy helpers can reach pooled and non-pooled Terraform runners, and destroy can fall through multiple state/config paths. Terraform side-effect methods do not currently require a trusted principal, policy decision, durable intent, atomic claim, or lifecycle receipt.

These mechanisms must not be treated as interchangeable. In particular, the in-memory decision history/revocation state in governance/control.ControlPlane is not a durable production intent ledger, and the repository-backed Control Plane action/grant model must not silently become a second governance policy authority.

## 2. Decision proposed

Retain internal/governance/control.ControlPlane as the sole governance policy decision authority for cloud operations, subject to a separately reviewed production persistence and identity integration. Do not introduce another policy evaluator or independently authoritative cloud policy store.

Place a mandatory authorization-and-evidence boundary below CLI/HTTP entry points and above every Terraform side effect. All entry points must converge on this boundary. A caller must not be able to construct or supply its own trusted authorization capability.

This ADR is a proposed architecture contract, not authorization to enable cloud operations or modify production infrastructure.

## 3. Required request identity

Before policy evaluation, construct a server-side canonical immutable operation descriptor containing at least:

- trusted principal identifier and principal class (human operator or workload/service);
- provider and provider account/tenant identity;
- project and environment;
- operation (deploy or destroy) and normalized target/resource scope;
- digest of the exact canonical Terraform/configuration input to be dispatched;
- adapter/provider implementation identity and version;
- unique request and invocation identifiers.

The canonicalization algorithm, digest format, and treatment of secrets/sensitive values must be specified and tested. Credentials and secret values must never be copied into the descriptor, audit record, or digest preimage in plaintext. A digest must bind the exact effective operation, not a mutable path or user-supplied label.

## 4. Trust and policy requirements

- Resolve principal identity from a trusted authentication/workload-identity boundary. Never accept an arbitrary actor string supplied by an agent or client as proof of identity.
- Distinguish human operator authority from workload/service authority. Agent intent alone cannot grant operator authority.
- Map the descriptor to the existing governance policy request using a reviewed, deterministic resource/action/environment/capability mapping.
- Evaluate using the single governance policy authority. Treat DENY, REQUIRE_APPROVAL without completed approval, evaluation error, missing policy, and indeterminate outcomes as non-executable.
- Revalidate the exact same descriptor and decision immediately before each provider side effect. Any principal, policy, target, config digest, adapter version, or operation mismatch must fail closed.
- Do not treat JWT authentication or scope validation alone as the governance authorization decision.

## 5. Durable intent, claim, and lifecycle evidence

The production implementation must persist an authorization intent before dispatch and atomically claim it before the first external side effect. The persistence design must define transaction boundaries, uniqueness constraints, concurrency semantics, role separation, retention, and failure behavior.

The existing production Control Plane ledger may be evaluated as a persistence/evidence substrate only after architecture review confirms that its use does not introduce a second policy authority or bypass existing privilege boundaries. The current in-memory governance decision history is not sufficient for this requirement.

Recommended lifecycle:

PROPOSED → AUTHORIZED_AND_AUDITED → CLAIMED → DISPATCHED → SUCCEEDED | FAILED | UNKNOWN

- A failed pre-audit or atomic claim means zero Terraform/provider invocations.
- A replayed or concurrently claimed invocation is rejected; only one claimant may dispatch.
- Persist dispatch intent before calling the provider process.
- Persist a receipt with request/invocation identity, descriptor digest, decision/policy identity, dispatch result, and observation/evidence references.
- If dispatch outcome is ambiguous (for example, process timeout after possible provider acceptance), record UNKNOWN; do not blindly retry. Require evidence-backed reconciliation under a separately authorized workflow.

## 6. Mandatory enforcement coverage

Every route to Terraform/provider side effects must pass through the same boundary, including:

- naeos deploy local Docker/kubectl/SSH/rsync/copy execution paths where they are within the cloud execution scope;
- naeos cloud deploy and naeos cloud destroy;
- API deploy/destroy handlers;
- pooled Terraform Apply and ApplyDestroy;
- non-pooled Deploy and DestroyAll;
- every destroy fallback path (pooled runner, persisted state directory, and regenerated configuration);
- internal callers and future adapters.

No lower-level public method may perform a provider side effect without a valid server-issued execution context and a final authorization/claim check. Dry-run must be explicitly non-mutating and must not be used as evidence that the real execution path is guarded.

## 7. Non-goals and prohibited shortcuts

This ADR does not authorize:
- a second cloud-specific policy engine or authorization database;
- caller-constructible or client-supplied capabilities;
- direct promotion of the Control Plane action/grant model to governance authority without ratification;
- trusting JWT scope as sufficient operator authorization;
- automatic retry after ambiguous dispatch;
- database migrations, credential changes, provider calls, staging/production changes, or deployments.

## 8. Acceptance criteria for an implementation PR

The implementation PR must include tests proving:

1. missing, forged, untrusted, or wrong-class principal causes zero provider invocations;
2. DENY, unresolved approval, evaluator error, or indeterminate decision causes zero provider invocations;
3. failed durable pre-audit or failed atomic claim causes zero provider invocations;
4. descriptor/config digest, target, environment, provider, operation, or adapter-version mismatch is rejected;
5. decision invalidation between initial evaluation and dispatch is rejected;
6. replay and concurrent claim permit at most one dispatch;
7. every pooled and non-pooled deploy/destroy path, including all destroy fallbacks, is guarded;
8. direct low-level Terraform side-effect calls cannot bypass the boundary;
9. timeout/ambiguous dispatch is recorded as UNKNOWN and is not automatically retried;
10. receipt persistence failure is surfaced without falsely reporting success;
11. HTTP, CLI, internal, and agent/workload entry points use the same enforcement contract;
12. tests exercise production persistence semantics and least-privilege DB roles, not only in-memory mocks.

Provide a call-site inventory and a negative-path side-effect counter for every provider execution route. CI must pass on the exact PR head, and independent security review must approve before merge or operational enablement.

## 9. Open questions required for ratification

- Which trusted identity provider/issuer and workload identity mechanism are authoritative? Do not infer issuer, audience, algorithm, expiry, JWKS, or KMS settings from incomplete configuration.
- What canonical descriptor schema and digest algorithm will be versioned?
- Which production repository/ledger operation provides durable pre-audit and atomic claim while preserving least privilege?
- How will approval completion be represented and revalidated for operations requiring approval?
- Which local deployment paths are in scope for the same boundary versus a separately governed execution domain?
- What evidence verifier and reconciliation authority will close UNKNOWN outcomes?

## 10. Rollout and safety gate

Until the open questions are ratified and implementation acceptance criteria are met, cloud execution authorization integration remains NOT IMPLEMENTED / NOT OPERATIONALLY APPROVED. Keep affected changes behind a fail-closed boundary. Do not merge an implementation that leaves any direct or fallback provider side-effect path unguarded.
