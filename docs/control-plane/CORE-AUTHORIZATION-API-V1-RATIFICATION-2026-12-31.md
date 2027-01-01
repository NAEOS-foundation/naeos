# Core Authorization API v1 — Ratification Record

**Decision status:** RATIFIED — DESIGN CONTRACT ONLY  
**Ratified on:** 2026-12-31  
**Accountable decision owner:** NAEOS project owner  
**Target repository:** `NAEOS-foundation/naeos`  
**Target operation:** `POST /api/control-plane/decision`

## 1. Decision

The NAEOS Core Authorization API v1 baseline is ratified as the cross-repository design contract. This decision establishes the authority and security semantics that future implementation and consumers must satisfy.

This ratification does not declare the currently mounted endpoint conformant or production-ready. It does not authorize endpoint activation, runtime implementation, database changes, credential changes, staging/production access, or deployment. Those activities require a separately bounded implementation authorization and their own acceptance gates.

## 2. Canonical principal binding

The canonical identity binding tuple is:

`(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`

Requirements:

- Preserve `subject_id` and `client_id` as distinct identity attributes. Neither may silently replace the other.
- `profile_version` is trusted token-profile context and evidence metadata; it is not a seventh component of the canonical binding tuple.
- Resolve identity only from a successfully verified token and trusted token-profile configuration. Do not infer principal kind or identity through fallback rules.
- A verified principal must be explicitly and unambiguously bound to the relevant NAEOS agent identity through an authoritative persisted binding before authorization can proceed.
- A caller-supplied `agent_id` is a consistency hint at most; it is never authority and cannot create or widen a binding.

## 3. Authorization operation and request authority

The target operation is:

`POST /api/control-plane/decision`

The v1 request contract must bind, at minimum:

- a stable request identifier;
- the verified canonical principal context;
- the requested capability/action;
- the target resource and relevant authorization context;
- an artifact digest when the requested action is artifact-bound; and
- an approval reference when the policy requires approval.

An approval reference supplied by a caller is only an untrusted lookup reference; it is not an approval decision, credential, capability, or source of authority. Core must resolve it against authoritative persisted approval state. The resolved approval must be in an approved, currently effective state and must bind to the verified canonical principal, the exact requested action/capability, and the exact target resource (including any required artifact digest or other policy-defined context). Caller-supplied claims about approval status, approver, scope, or validity are not authoritative.

The exact wire schema must be published in the versioned OpenAPI contract before cross-repository production consumption.

The following caller-supplied values are not authoritative: `agent_id`, policy content or policy version, grant content, authorization context asserted as trusted, and timestamp. Core resolves authoritative identity, binding, grant, policy and membership state, and uses server time.

## 4. Authorization response semantics

The v1 authorization result statuses are:

- `ALLOW`
- `DENY`
- `REQUIRE_APPROVAL`
- `INDETERMINATE`

`UNKNOWN` is an execution outcome/state, not an authorization result, and must not be used as a v1 authorization status.

An `ALLOW` result is not usable by a downstream executor until the corresponding authorization evidence has been durably committed and made available under the defined evidence contract. A decision response does not itself execute an action or grant runtime admission.

## 5. Security and evidence invariants

1. The decision operation requires the dedicated scope `naeos:control-plane:decision:write`.
2. Core validates the verified principal-to-agent binding, grant, active policy and policy version, membership authority, expiry, and revocation state.
3. Missing, ambiguous, mismatched, stale, or revoked identity/binding state fails closed.
4. Timeout, unavailable authority, persistence failure, or evidence-commit/verification failure must not produce a usable `ALLOW`; return or preserve an `INDETERMINATE` outcome as appropriate to the API contract.
5. Authorization evidence must be durably committed before an `ALLOW` can be consumed.
6. Operations independently evaluates runtime admission. A Core `ALLOW` is necessary where required but is not sufficient to execute.
7. `sys_admin` is denied through the ordinary agent authorization path. Administrative authority must not be inferred from an agent capability or caller-supplied field.
8. Replay and idempotency behavior must be explicitly specified and tested in the versioned API and evidence contract; a request identifier alone must not be treated as proof of replay safety.
9. When policy requires approval, a missing approval reference yields `REQUIRE_APPROVAL`; a caller-presented reference never authorizes by itself. Core must fail closed unless authoritative persisted approval state can be resolved and verified for the exact canonical principal, action/capability, resource, and required artifact/context binding. Pending or not-yet-approved state remains `REQUIRE_APPROVAL`. Rejected, expired, revoked, mismatched, consumed, or otherwise invalid approval state must never yield `ALLOW` and must resolve to `DENY` where the authoritative state is known; unavailable, ambiguous, or unverifiable approval state must resolve to `INDETERMINATE`.
10. Approval validity is evaluated using server-side authoritative state and server time at decision time. Revocation or expiry invalidates subsequent decisions. Reuse of an approval reference is permitted only where the persisted approval policy explicitly allows the same canonical request/replay; a different principal, action, resource, artifact/context binding, or conflicting request must fail closed. Concurrent or duplicate consumption must be serialized or otherwise protected by an authoritative atomic state transition so that an approval cannot be consumed more than its permitted use count. The API/evidence contract must distinguish the caller's lookup reference from any Core-resolved approval record or pending-approval reference returned in a response.

11. Approval consumption and idempotent replay have the following deterministic precedence:
    - **Existing committed terminal replay:** When the same idempotency key is presented by the same verified canonical principal for the same canonical request (including the same request identifier) and a durable terminal idempotency record exists within its retention period, Core returns the original terminal decision and its original evidence reference/digest.
      This is retrieval of an already committed result, not a new authorization evaluation or a second approval consumption. The approval is not re-consumed. A later approval expiry, revocation, or consumed state does not rewrite that historical terminal result; downstream use remains subject to the evidence's defined validity and independent Operations admission checks.
    - **New evaluation:** A new idempotency key, a request outside the retained replay window, or a request that does not exactly match the canonical request is not a replay. Core performs a fresh evaluation against current authoritative state and server time. An approval already consumed to its permitted use count, expired, revoked, rejected, or otherwise no longer effective cannot authorize this new evaluation; Core returns `DENY` where that state is authoritative, or `INDETERMINATE` if it cannot be established. Reuse for a new evaluation is allowed only if persisted approval policy explicitly grants remaining uses and an atomic consumption succeeds.
    - **Concurrent/in-progress or conflicting use:** A matching request whose first evaluation is still in progress returns the documented in-progress conflict response and does not create a second consumption. Reuse of the same key for a different canonical request or request identifier is a conflict and must not return the prior decision as if it matched.
    - **Unavailable or inconsistent idempotency state:** If Core cannot authoritatively establish whether a terminal record exists, whether it matches, or whether approval consumption and the decision record committed consistently, it must not guess, re-evaluate in a way that can double-consume, or issue a new `ALLOW`; it returns `INDETERMINATE` until authoritative state can be recovered. Approval consumption and the terminal idempotency/evidence record must be committed with atomicity or an equivalent recoverable protocol that prevents an approval from being consumed without a durable, replayable outcome.
    - **Precedence:** Exact committed terminal replay takes precedence over rechecking approval for a new consumption; current approval state takes precedence for every new evaluation. A consumed approval cannot invalidate an exact replay of its already committed terminal decision, and a replay record cannot authorize a different request.

## 6. Cross-repository ownership

| Domain | Owner | Boundary |
|---|---|---|
| Canonical identity, principal binding, membership, policy, authorization decision and decision evidence | Core | Authoritative authorization contract |
| Runtime admission, execution, observation and runtime evidence | Operations | Independently admits and governs execution |
| Agent lifecycle, orchestration and adapters | Agent Platform | Consumes approved contracts; cannot self-authorize |
| Intent interpretation, analysis and planning | Intelligence | Produces plans/intents; does not grant execution authority |

The required authority flow remains:

`Agent Intent → Policy Evaluation → Core Authorization → Operations Runtime Admission → Runtime Execution → Observation → Evidence`

## 7. Readiness gates

The API must not be declared ready for cross-repository consumption until all of the following are satisfied:

### Gate A — Versioned API contract
- Add the decision endpoint to OpenAPI with a complete request and response schema.
- Define the canonical principal representation and the binding semantics.
- Define the four authorization statuses and their transport/error semantics.
- Document the required `naeos:control-plane:decision:write` scope.
- Define correlation, idempotency/replay, evidence acknowledgement, and failure semantics.

### Gate B — Core enforcement
- Enforce the dedicated decision-write scope in the production handler.
- Implement and validate the explicit persisted principal-to-agent binding.
- Enforce authoritative grant, policy-version, membership, expiry, and revocation checks.
- Ensure decision evidence is committed before an `ALLOW` is usable.
- Verify fail-closed behavior and the ordinary-agent `sys_admin` denial.

### Gate C — Cross-repository conformance
Create shared synthetic fixtures and conformance tests for at least:
- valid `ALLOW`;
- policy `DENY`;
- `REQUIRE_APPROVAL`;
- `INDETERMINATE`;
- expired grant;
- revoked identity or membership;
- principal/agent binding mismatch;
- replay or idempotency conflict; and
- evidence persistence or verification failure.

Agent Platform and Operations consumers must pass the approved fixtures without treating test-only fields as production wire-schema commitments.

## 8. Explicit exclusions

This ratification does not authorize:

- implementing or activating the endpoint;
- changing production or staging runtime behavior;
- adding or executing database migrations, DDL, or DML;
- provisioning, reading, rotating, or changing credentials or secrets;
- connecting to production or shared staging;
- deploying services or enabling ESCMG runtime; or
- declaring F-09, INV-04, or any other independent governance gate closed.

## 9. Implementation authorization

A separate, bounded implementation scope must identify the repository/files, local or isolated test environment, acceptance tests, security review, CI/DCO requirements, and prohibited environments/actions. The design ratification above is not a substitute for that authorization.

---

**Ratification record:** This document records the owner's approval of the Core Authorization API v1 design baseline on 2026-12-31. Changes to the ratified semantics require an explicit owner decision.
