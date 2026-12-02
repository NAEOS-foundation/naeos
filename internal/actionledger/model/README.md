# Phase 3 Action Ledger — Pure Lifecycle and Reducer Prototype

**Status: WP1-A pure-model implementation; not production/runtime integration.**

This package validates lifecycle transitions and deterministically rebuilds a
projection from caller-supplied events. It contains no persistence,
authorization, identity resolution, policy evaluation, network calls, tool
execution, retry orchestration, or provider reconciliation.

## Implemented pure-model guarantees

- No self-transition and no unknown lifecycle enum values.
- Explicit state-transition graph validation.
- Deterministic reducer from genesis with contiguous sequence replay.
- Rejects duplicate event IDs, aggregate identity mismatch, gaps, unsupported
  schema versions and event types, invalid transitions, and duplicate attempt
  outcome facts.
- Action lifecycle and dispatch-attempt outcome are represented separately.
- Attempt outcomes distinguish SUCCEEDED, DEFINITE_NOT_EXECUTED,
  DEFINITE_FAILURE, and UNKNOWN. This model does not authorize retries.
- Sequence is authoritative; no timestamp ordering is used.

## Explicit non-claims / deferred

- No event authenticity, actor authority, tenant trust, authorization, or policy
  validation.
- No cryptographic integrity or tamper-evidence guarantee.
- No persistence, atomic append/projection, concurrency claims, fencing, or
  multi-process behavior.
- No adapter/provider semantics, reconciliation evidence validation, retry,
  dispatch, or external side effects.
- No DB schema/roles, credentials, staging access, deployment, or production.

Tests are pure-model unit tests. Missing integration infrastructure is not
considered PASS; it remains BLOCKED pending separately gated WP2 scope.

## WP1-B reliability verification

The WP1-B test suite exercises deterministic replay across a complete lifecycle,
caller-input immutability, rejection of semantically corrupted event streams,
and fuzzed malformed-event mutations. These tests validate reducer behavior
only; they do not provide cryptographic tamper evidence or authenticate event
provenance. Fuzzing is a test technique, not a production security boundary.
