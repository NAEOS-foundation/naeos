# INV-04 semantic evidence verifier — isolated research prototype

**Status:** Experimental / not production code  
**Branch:** `research/inv04-semantic-verifier`

This package tests one narrow hypothesis: an external provider observation should be normalized into a typed semantic record and compared deterministically with an immutable expected-effect contract. A provider's success label, execution ID, or outcome string alone is insufficient.

## Isolation guarantees

- Synthetic JSON fixtures only; no provider SDKs, credentials, network calls, databases, migrations, runtime wiring, deployment manifests, or production endpoints.
- The package is not imported by production packages.
- It does not change the existing verifier service or action-ledger contract.
- SHA-256 values in fixtures are synthetic test values. The adapter computes a digest of each raw fixture for provenance.
- The prototype recomputes the raw payload digest at the adapter boundary and checks provider-account scope against a provider-specific expected binding. This detects adapter/output inconsistency, but does not prove source authenticity. A production design still needs authenticated retrieval, trusted capture, immutable raw-evidence storage, and independent provenance controls.

## Model

1. `ExpectedEffect` captures tenant, issuer-qualified principal, operation, target, parameter digest, expected postcondition, execution/attempt and authorization references.
2. Each provider adapter is pinned to a provider/schema/adapter version and maps its distinct input schema to `Observation`.
3. the internal verifier compares required semantic dimensions and returns SUPPORTED, CONTRADICTED, INCOMPLETE, STALE or UNKNOWN. It does not emit a production `VERIFIED` status.
4. `Reduce` preserves disagreement as CONFLICTING; it never resolves conflicts by choosing a success-looking record.
5. Verdicts retain source event, provider, raw digest, adapter/schema/mapping/canonicalization and policy versions.

## Experiments

Run:

```sh
go test ./internal/experiments/inv04/...
```

The test suite covers:
- equivalent facts across two provider schemas while preserving distinct provenance;
- wrong actor, operation, target, tenant, parameters, postcondition, execution and attempt;
- missing semantic fields and malformed, unknown-field and unsupported schemas;
- conflicting observations;
- stale/future observations;
- cross-execution, cross-attempt and cross-tenant replay binding;
- version-bound verdicts;
- raw-evidence digest shape and captured-byte consistency;
- deterministic replay and empty/invalid policy inputs.

## Limitations / next evidence required

- No real provider adapter or provider conformance corpus.
- No signature, mTLS, authenticated provider event retrieval, source sequence continuity, or trusted raw-evidence store.
- No durable conflict reducer or multi-source authority policy.
- No proof that every provider exposes actor, operation, target, causation or state-transition fields.
- The current `Reduce` is a deliberately conservative research sketch, not a production conflict-resolution protocol.
- A supported result is a test verdict only; it is not authorization, proof of real-world effect, or a patentability conclusion.

Acceptance target: zero false-positive SUPPORTED results in the negative fixtures. Positive cross-provider normalization must preserve source identity and provenance.

The normalized semantic digest intentionally excludes provider-specific provenance, while the full observation digest retains it. The reducer therefore permits equivalent semantic observations from different providers to corroborate without erasing their distinct source records.
