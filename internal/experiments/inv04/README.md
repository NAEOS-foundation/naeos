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
4. `Reduce` without an out-of-band policy returns UNKNOWN. `ReduceWithPolicy` requires pinned provider authority classes, required-source completeness, duplicate-event rules, and explicit sequence/predecessor expectations before it can aggregate SUPPORTED.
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
- conflicting observations, duplicate event replay and divergent duplicate identity;
- unknown/ambiguous source authority, missing required sources and corroborating-only input;
- adapter-to-reducer typed sequence propagation, malformed numeric sequence rejection, opaque version-token rejection, explicit sequence gaps, missing sequence values and causal predecessor reordering;
- stale/future observations;
- cross-execution, cross-attempt and cross-tenant replay binding;
- version-bound verdicts;
- raw-evidence digest shape and captured-byte consistency;
- deterministic replay across reordered source inputs and empty/invalid policy inputs;\n- a separately labeled synthetic held-out evaluation reporting false-positive SUPPORTED, false-negative and UNKNOWN counts independently;\n- fuzz seeds for malformed JSON, duplicate keys, type confusion and trailing data.

## Limitations / next evidence required

- No real provider adapter or provider conformance corpus.
- No independently verified authorization evidence, signature, mTLS, authenticated provider event retrieval, source sequence continuity, or trusted raw-evidence store. Authorization ID/version are bound as references and fingerprints only; their authenticity and decision semantics are not verified by this prototype.
- `ReduceWithPolicy` is a deterministic research reducer only; its authority map must be supplied out-of-band and is not proof of source authenticity.
- **Known trust-boundary blocker:** `Verdict` and `SourceEvidence` are caller-constructible exported data structures, and `ReduceWithPolicy` does not authenticate who created them. A caller can supply a fabricated `SUPPORTED` verdict with matching-looking digests and policy metadata. The reducer output is therefore not an authenticated provider fact, even when its deterministic checks pass. Before any production use, introduce an independently authenticated capture envelope (provider-authenticated retrieval or signature/mTLS-backed capture), bind the exact raw bytes and source identity to that envelope, and make the reducer consume only evidence validated against a configured trust root. Do not treat local SHA-256 consistency as authenticity.
- Provider A's numeric `receipt.sequence` is parsed into a typed sequence; malformed non-empty values are rejected. Provider B's `event.version` is an opaque version token (for example, `v7`) and is deliberately not treated as a numeric sequence. `SourceEvidenceFromVerdict` transfers only adapter-produced typed sequence/causality fields into the reducer; it never infers a predecessor. Neither current synthetic provider schema supplies a predecessor event ID, so policies requiring causal predecessor continuity remain INCOMPLETE for these adapter outputs. Reducer-only tests with manually supplied predecessor values do not establish provider-to-reducer causality.
- No proof that every provider exposes actor, operation, target, causation or state-transition fields.
- The current `Reduce` is a deliberately conservative research sketch, not a production conflict-resolution protocol.
- A supported result is a test verdict only; it is not authorization, proof of real-world effect, or a patentability conclusion.

Acceptance target: zero false-positive SUPPORTED results in the held-out negative set. False negatives and UNKNOWN rates are reported separately and must not be hidden by aggregate accuracy. No acceptance threshold is currently specified for false negatives or UNKNOWN; those metrics are report-only until a maintainer-approved threshold and rationale are recorded.

When CI runs the race-enabled test suite, it writes `held-out-report.json` to the runner temporary directory and uploads it as the `inv04-heldout-evaluation-<commit-sha>` artifact, including when the test job fails after report generation. The deterministic JSON report records the synthetic dataset identifier, sample counts, per-case expected/actual classifications, false-positive SUPPORTED count, false-negative count/rate, UNKNOWN count/rate, and which thresholds are gating. The only active gate is false-positive SUPPORTED = 0. Local test runs do not create files unless `INV04_EVALUATION_REPORT` is explicitly set.

The corpus is synthetic and small; it is a regression gate, not statistically meaningful provider validation.

Strict decoding rejects duplicate JSON object keys before struct decoding to avoid last-key-wins ambiguity.\n\nThe normalized semantic digest intentionally excludes provider-specific provenance, while the full observation digest retains it. The reducer therefore permits equivalent semantic observations from different providers to corroborate without erasing their distinct source records.
