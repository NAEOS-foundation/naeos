# Remote Execution Protocol — Draft Wire Contract

- **Status:** Proposed; companion to ADR-REMOTE-EXECUTION-PROTOCOL.md
- **Version:** 0.1.0-draft
- **No production endpoint is approved by this draft.**

This is a transport-neutral logical contract. The HTTP paths are illustrative; this draft does not prescribe an identity provider, payload store, or signature scheme.

## Common requirements

- Authenticated workload identity is derived by server from transport credentials.
- Requests include an idempotency key for state-changing operations.
- Server responses include a request correlation ID.
- Sensitive candidate payloads may be supplied inline only for bounded payload sizes; larger payloads must use an encrypted, access-controlled reference with integrity digest.
- The gateway computes candidate digest after canonicalization; clients may provide a digest for comparison, but it is never authoritative.
- Schema version and canonicalization version are explicit and versioned.

## Authorize request

Illustrative fields:

| Field | Type | Required | Notes |
|---|---|---|---|
| protocol_version | string | yes | Draft version |
| tool_id | string | yes | Registry identifier, not arbitrary executable |
| action | string | yes | Allowed action identifier |
| resource | object/string | yes | Canonical resource reference |
| environment | string | yes | Server validates workload scope |
| candidate | object or payload_ref | yes | Exactly one of inline candidate or reference |
| idempotency_key | string | yes | Client-generated opaque key |

## Authorize response

| Field | Type | Required | Notes |
|---|---|---|---|
| invocation_id | string | yes | Gateway-generated unique ID |
| decision | enum | yes | ALLOW, DENY, REQUIRE_APPROVAL |
| candidate_digest | string | yes | Gateway-computed digest |
| canonicalization_version | string | yes | Digest/canonicalization scheme |
| policy_revision | string | yes | Evaluated policy revision |
| grant_digest | string/null | yes | Digest of applicable grant, if any |
| expires_at | timestamp/null | yes | Handle expiry when ALLOW |
| execution_handle | string/null | yes | Opaque, short-lived handle only when ALLOW |
| receipt_ref | string | yes | Durable decision record reference |

DENY and REQUIRE_APPROVAL responses must not contain an execution handle.

## Execute request

| Field | Type | Required | Notes |
|---|---|---|---|
| invocation_id | string | yes | Must match authorized invocation |
| execution_handle | string | yes | Opaque handle issued by gateway |
| candidate | object or payload_ref | yes | Candidate exact-match validated |
| idempotency_key | string | yes | Must be consistent with invocation contract |

## Execute response

| Field | Type | Required | Notes |
|---|---|---|---|
| invocation_id | string | yes | Stable invocation |
| state | enum | yes | INTENT_RECORDED, EXECUTING, EXECUTED, FAILED, UNKNOWN |
| receipt | object/null | yes | Gateway-authenticated receipt if available |
| evidence_ref | string/null | yes | Authoritative evidence reference, not caller assertion |
| retry_after_ms | integer/null | no | Advisory only; does not authorize retry |

A client timeout must not infer FAILED. Client queries status and handles UNKNOWN conservatively.

## Status request/response

Status request: invocation ID only, authenticated workload must have permission to read this invocation.

Response returns current state, timestamps, digest and policy/grant references, safe error code (no secret-bearing stack trace), and receipt reference.

## Reconciliation request

| Field | Type | Required | Notes |
|---|---|---|---|
| invocation_id | string | yes | Exact target invocation |
| evidence_ref | string | yes | Evidence source reference |
| evidence_digest | string | yes | Integrity digest of evidence object |
| reconciliation_idempotency_key | string | yes | Prevents duplicate reconciliation |

Outcome is derived by verifier from evidence. The request must not include an authoritative outcome boolean or caller-selected terminal state.

## Error semantics

| Code | Meaning | Side-effect expectation |
|---|---|---|
| AUTHENTICATION_FAILED | Workload identity not authenticated | No dispatch |
| AUTHORIZATION_DENIED | Policy denied or approval required | No dispatch |
| HANDLE_INVALID | Handle invalid, expired, or mismatched | No dispatch |
| CANDIDATE_MISMATCH | Candidate digest differs | No dispatch |
| POLICY_STALE | Final policy/grant validation failed | No dispatch |
| IDEMPOTENCY_CONFLICT | Key reused with different payload | No dispatch |
| INVOCATION_NOT_FOUND | Invocation unknown or not visible | No dispatch |
| RECONCILIATION_REJECTED | Evidence invalid/untrusted/mismatched | UNKNOWN remains |
| GATEWAY_UNAVAILABLE | Enforcement path unavailable | No dispatch if dispatch not started; otherwise client must query status |
| EXECUTION_UNKNOWN | Outcome cannot be established yet | No automatic retry unless gateway's tool-specific policy permits |

Error codes are stable contract values; diagnostic messages are non-authoritative and must not contain secrets.

## Required protocol test matrix

The ADR acceptance tests apply to every endpoint and state transition. Contract tests must include malformed requests, duplicate requests, concurrent execute, policy freshness race, candidate mutation, response-loss simulation, forged evidence, access-control isolation, and version compatibility.

## Versioning and compatibility

- Reject unsupported protocol versions safely; never downgrade to a less-governed local execution mode.
- Additive optional fields may be compatible only when unknown fields are safely ignored and critical security fields are not silently ignored.
- Breaking semantics require a new protocol major version.
- Canonicalization version changes require explicit migration and must not reinterpret existing invocation digests.
