# ADR: Remote Execution Protocol for Governed Agent Tools

- **Status:** Proposed — not ratified
- **Date:** 2026-12-01
- **Scope:** NAEOS staging and architecture; no production deployment or production data changes
- **Owners:** NAEOS engineering

## Context

NAEOS has authorization and execution enforcement primitives in Go, durable execution intent/ledger, replay controls, and evidence verification. Python-based agent runtimes (including CrewAI) need a safe way to invoke governed actions across the process boundary.

A decision-only endpoint followed by an independently executed Python tool is insufficient: authorization can become stale, caller-supplied authority can be forged, and execution outcome may be lost or misrepresented. The remote protocol must keep authorization and final execution authorization coupled to the gateway and bind evidence to one exact invocation.

## Decision proposal

Use a **gateway-owned, invocation-scoped execution protocol**. Python adapters are clients; they do not become policy authorities. The gateway owns the durable lifecycle, policy revalidation, replay/idempotency checks, and authoritative execution receipt.

The protocol is provider-neutral and must not depend on CrewAI-specific hook semantics.

## Security and protocol invariants

1. **Authenticated workload identity:** authenticate each adapter/workload using supported service identity (short-lived workload credential or mutually authenticated transport). Derive identity server-side; never trust identity fields in request JSON.
2. **Authorization is separate from execution:** evaluate policy and return a short-lived, opaque authorization handle. Handle is bound to subject, action, resource, environment, policy revision, grant digest, candidate digest, and invocation ID.
3. **Exact-candidate binding:** canonicalize the tool/action and input; compute a digest over the exact candidate. Any mutation after authorization invalidates the handle and requires a new decision.
4. **Invocation uniqueness:** gateway-issued invocation ID plus durable idempotency key. Replays with the same key and same payload return lifecycle state; reuse with a different payload is rejected.
5. **Final revalidation:** before dispatch, revalidate policy/grant/revocation/expiry, handle binding, and invocation state. A stale or invalid decision must not invoke the tool body.
6. **Gateway-controlled dispatch:** execution must pass through the gateway's guarded executor. The client must not receive permission to independently execute after a decision-only response.
7. **Fail closed:** DENY, REQUIRE_APPROVAL, stale authorization, invalid signature/identity, digest mismatch, expired handle, replay conflict, verifier failure, or unavailable enforcement dependency must not dispatch side effects.
8. **Explicit outcome states:** AUTHORIZED, INTENT_RECORDED, EXECUTING, EXECUTED, DENIED, FAILED, UNKNOWN, and RECONCILIATION_REQUIRED are lifecycle states, not interchangeable booleans. Terminal state transitions are guarded and durable.
9. **UNKNOWN is not success or failure:** transport timeout, process loss, or response loss after dispatch may yield UNKNOWN. Do not retry side-effecting execution automatically unless tool idempotency and retry policy are enforced by gateway.
10. **Authoritative evidence:** reconciliation must use evidence verified by a separately trusted evidence verifier, bound to invocation ID, candidate digest, executor/workload, and provider authority. Caller-supplied booleans or unverified claims are insufficient.
11. **Evidence integrity:** receipts are signed or integrity-protected by gateway; contain stable identifiers, policy/grant/candidate digests, timestamps, state transitions, and evidence reference; exclude secrets and unnecessary raw tool inputs.
12. **Least privilege:** adapter credentials permit only protocol operations and scoped tools/environments; separate runtime, verifier, and migrator identities. No adapter receives ledger/database credentials or gateway signing keys.

## Proposed protocol (logical, transport-neutral)

### 1. Authorize

Client sends action/tool identifier, resource/environment, canonical candidate input (or secure reference), and client idempotency key. Authentication context is derived from transport.

Gateway validates schema and workload identity, canonicalizes candidate and computes digest, creates invocation ID, evaluates policy and persists decision. It returns decision, invocation ID, candidate digest, policy revision, and only for ALLOW an opaque, short-lived execution handle.

### 2. Execute

Client submits invocation ID, opaque handle, and candidate (or candidate reference).

Gateway verifies handle integrity/expiry, exact candidate digest and invocation binding, and revalidates active policy/grant/revocation. It atomically records execution intent and claims replay/idempotency key, dispatches only through guarded executor, and records observation and state transitions.

Client must not treat receipt of authorization handle as permission to execute locally.

### 3. Retrieve status / receipt

Client queries by invocation ID. Gateway returns authenticated lifecycle state and receipt. Responses are safe to repeat and must not create new execution.

### 4. Reconcile UNKNOWN

A dedicated reconciliation operation accepts a verified evidence reference, not an outcome boolean. Evidence verifier independently validates provider/executor evidence and binding to invocation and candidate. Reconciliation is idempotent, authorized, auditable, and rejects stale, duplicated, mismatched, or unverifiable evidence. Without authoritative evidence, state remains UNKNOWN/RECONCILIATION_REQUIRED.

## API surface (proposal; names illustrative)

- POST /v1/executions/authorize
- POST /v1/executions/{invocation_id}/execute
- GET /v1/executions/{invocation_id}
- POST /v1/executions/{invocation_id}/reconcile

Endpoint names and wire schema are to be finalized in a separate contract specification before implementation. No public endpoint is approved by this ADR.

## Threat model and mitigations

| Threat | Required mitigation |
|---|---|
| Adapter forges identity/role | Transport-authenticated identity; server derives principal |
| Candidate altered after approval | Canonical digest binding and exact-match validation |
| Stale policy/grant or revocation race | Final gateway revalidation immediately before dispatch |
| Duplicate request / replay | Durable idempotency and atomic invocation claim |
| Response lost after side effect | Persisted lifecycle; return UNKNOWN; authoritative reconciliation |
| Client marks execution successful | Gateway-generated, integrity-protected receipt |
| Forged reconciliation result | Independent evidence verifier; no caller boolean |
| Credential leakage / cross-environment | Scoped short-lived identity, audience, environment binding, rotation |
| Tool bypasses gateway | Guarded executor registry; bypass tests fail release gate |
| Logs leak secrets | Redaction, digest/reference-based logging, access controls |

## Required acceptance tests

- Authorization DENY / REQUIRE_APPROVAL: dispatch counter remains zero.
- ALLOW followed by candidate mutation: execution rejected, dispatch counter remains zero.
- Policy revision change, grant expiry/revocation between authorize and execute: final revalidation rejects, dispatch counter remains zero.
- Same idempotency key and same payload: no second side effect; lifecycle/receipt returned.
- Same key with different payload: conflict; no dispatch.
- Concurrent execute calls: exactly one dispatch claim and at most one side effect.
- Failure before dispatch: durable state is not reported as EXECUTED.
- Side effect then response loss: client sees UNKNOWN; retry does not blindly execute again.
- Reconciliation with forged, empty, stale, mismatched, or unverifiable evidence: rejected; UNKNOWN retained.
- Valid authoritative evidence: reconciles only the matching invocation and candidate, once.
- Workload identity, audience, environment, scope, expiry, and credential rotation tests.
- Secrets never appear in protocol receipts or logs.
- Adapter contract tests for CrewAI ReAct, Flow, OpenAI Agents, LangGraph, and native tool calling use same gateway contract.
- Integration and security tests execute against a real staging gateway and test executor. Model-only tests cannot satisfy runtime acceptance.
- Test evidence records exact source commit, versions, configuration, test commands, and result digests.

## Rollout plan

1. Ratify protocol invariants and wire contract (ADR + API schema).
2. Implement gateway lifecycle and storage migrations behind a feature flag; do not enable in production.
3. Add gateway contract, security, race, replay, and response-loss tests.
4. Build Python client with no local-execution fallback.
5. Integrate CrewAI adapters only after upstream hook reach is confirmed; governed mode must fail closed.
6. Run staging end-to-end tests and produce an evidence bundle.
7. Conduct independent review; production enablement requires separate approval and rollout plan.

## Non-goals

- This ADR does not approve production deployment, credential provisioning, schema migration, or changes to production services.
- It does not define vendor-specific tool payloads or require CrewAI-specific protocol.
- It does not claim hook coverage in upstream CrewAI PR #7372.
- It does not make authorization itself evidence that an effect occurred.

## Open questions for ratification

- Workload identity mechanism and key rotation/attestation requirements.
- Whether candidate inputs are transmitted directly or referenced through encrypted, access-controlled payload store.
- Tool-specific idempotency declaration and effect classification.
- Receipt signing format and key custody.
- Approval workflow and approval-handle semantics.
- Exact state-transition table, retention, and audit-query access controls.
- Gateway executor deployment model (co-located runner vs isolated worker) and network trust boundary.


## WP0 ratification reference

The Phase 3 project-owner ratification record (2026-11-30) approved the twelve baseline architecture decisions (WP0-01 through WP0-12). This ADR translates them into the remote-execution protocol. Ratification is design-only: it does not authorize migrations, schema/role creation, credential provisioning, staging access, deployment, endpoint activation, external dispatch, or production activity. Protocol-specific wire details and operational gates remain subject to implementation review. See `docs/phase3/WP0-architecture-ratification-proposal.md` and `docs/architecture/REMOTE-EXECUTION-WP0-DECISION-MATRIX.md`.
