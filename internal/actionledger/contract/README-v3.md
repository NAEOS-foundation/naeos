# Action Ledger Contract v3 — additive outcome assertion

Schema v3 adds an explicit `OutcomeAssertion` and a pure structural lifecycle
validator. It does not modify the v1 reducer or the v2 `Event` contract.

## Outcome assertion

An assertion binds schema version, action, attempt, tenant, issuer-qualified
principal, immutable intent digest, provider, adapter contract version,
outcome class, observation reference, and evidence reference. The supported
outcome classes are exactly:

- `SUCCEEDED`
- `DEFINITE_NOT_EXECUTED`
- `DEFINITE_FAILURE`
- `UNKNOWN`

The validator checks structural completeness and supported values. It does
not authenticate the principal, verify evidence, or establish that evidence
supports the asserted outcome. Those checks belong to the designated trusted
verifier boundary. No plaintext secrets belong in an assertion.

## Lifecycle

`ValidateLifecycleV3` validates a single-attempt, ordered event stream.
Reconciliation can start only after dispatch and only when the immutable
assertion class is `UNKNOWN`. A reconciliation has one terminal resolution:
evidence-based definite resolution, inconclusive (which preserves UNKNOWN),
or operator disposition. Competing terminal resolutions are rejected.
Operator disposition is administrative only; it does not mutate provider
outcome and does not grant retry or redispatch permission.

This validator is an in-memory structural check. It does not provide durable
uniqueness, transactionality, distributed fencing, authentication,
authorization, evidence verification, or runtime enforcement. F-09 operator
authority and WP2 persistence remain separately gated.

## Compatibility and scope

The v1 reducer and v2 event semantics remain unchanged. No implicit schema
conversion is provided. This package is pure Go contract code only; no SQL,
migrations, persistence, provider execution, runtime dispatch, or deployment
is introduced by this specification.
