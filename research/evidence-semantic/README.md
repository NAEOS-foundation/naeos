# WP-D1: Cross-provider semantic evidence research prototype

**Status:** Research prototype only. Not production code and not a patentability conclusion.

## Purpose

Explore whether provider-native observations can be correlated without treating an agent's success response, workflow completion, or dispatch acknowledgement as proof of an external effect.

## Current scope

This first increment implements:
- a canonical operation envelope;
- normalized authoritative observations;
- a deterministic, conservative semantic reducer;
- independent trust-domain counting;
- binding, expiry, contradiction, and duplicate-domain tests.

It deliberately does not include provider SDKs, credentials, network calls, deployment actions, or production integration.

## Semantic states

- `AUTHORIZED`: reserved for the upstream authorization lifecycle; the current reducer does not infer it.
- `DISPATCHED`: a source observed dispatch only.
- `ATTEMPTED`: a source observed an execution attempt only.
- `EFFECT_CONFIRMED`: the configured number of independent authoritative trust domains agree on effect.
- `NO_EFFECT_CONFIRMED`: the configured number of independent authoritative trust domains agree that no effect occurred.
- `CONFLICTING`: binding failure or contradictory authoritative observations.
- `INDETERMINATE`: insufficient, expired, or unavailable evidence.

## Important limitations

1. The `Authoritative` field is a trust assertion made by an adapter. This prototype does not cryptographically authenticate adapters or provider receipts.
2. Distinct `TrustDomain` strings do not prove organizational or cryptographic independence. A production design needs a reviewed trust registry and evidence of independent control.
3. The two-domain threshold is an experiment policy, not a universal correctness rule.
4. No GitHub or Railway adapter is implemented yet. The first real integration must be read-only and must not trigger deployments or mutate resources.
5. This prototype is isolated under `research/` and must not be imported by production runtime packages.

## Run

From repository root:

```sh
go test ./research/evidence-semantic/...
```

## Next work

- Specify provider-native evidence contracts for GitHub Actions and Railway.
- Define how provider-native deployment identifiers bind to the canonical operation envelope.
- Implement read-only adapters only after reviewing available API scopes and evidence authenticity.
- Add immutable fixtures for success, mismatch, stale state, partial observation, outage, and contradictory results.
- Measure false-positive effect confirmation against a baseline that trusts executor/workflow success alone.
