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

## Reconciliation evidence binding

A definite reconciliation resolution must carry a
`VerifiedReconciliationEvidenceBinding` containing the exact action, attempt,
tenant, issuer-qualified principal, intent digest, provider, adapter contract
version, reconciliation ID, resolved outcome, reconciliation observation,
evidence reference and digest, verifier reference and key ID, verifier decision
reference, and attestation signature. The validator rejects absent or
mismatched fields, including cross-attempt and cross-descriptor evidence.

This is a typed attestation envelope, not a cryptographic proof. The trusted
verifier boundary must authenticate the verifier identity and decision, verify
the evidence bytes/digest, and issue the attestation. The structural validator
cannot prove that an arbitrary caller did not forge it; non-empty verifier
references alone do not establish authenticity. Authoritative acceptance must
use `ValidateLifecycleV3WithEvidenceVerifier` with a trusted implementation
of `ReconciliationEvidenceAttestationVerifier`; structural-only validation
is not an evidence-verification result.

## Lifecycle

`ValidateLifecycleV3` validates a complete single-attempt, ordered event stream.
A dispatch boundary must be followed by exactly one `OUTCOME_ACCEPTED` record;
reconciliation can start only after that record and only when the immutable
assertion class is `UNKNOWN`. A second dispatch after outcome recording is rejected. A reconciliation has one terminal resolution:
evidence-based definite resolution, inconclusive (which preserves UNKNOWN),
or operator disposition. Competing terminal resolutions are rejected.
Operator disposition is administrative only; it does not mutate provider
outcome and does not grant retry or redispatch permission.

This validator is an in-memory structural check. It does not provide durable
uniqueness, transactionality, distributed fencing, authentication,
authorization, evidence-byte verification, attestation authentication, or
runtime enforcement. F-09 operator authority and WP2 persistence remain
separately gated.

## Compatibility and scope

The v1 reducer and v2 event semantics remain unchanged. No implicit schema
conversion is provided. This package is pure Go contract code only; no SQL,
migrations, persistence, provider execution, runtime dispatch, or deployment
is introduced by this specification.
