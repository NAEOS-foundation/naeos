<!-- Copyright 2026 NAEOS contributors -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Phase 3 WP1 — Event Contract Review Findings

**Status: REVIEW MEMO — DESIGN REVIEW ONLY.** This document records gaps found during review of the WP1 event-contract proposal. It does not ratify WP0, approve implementation, or authorize persistence, schema/role changes, credentials, provisioning, deployment, endpoint activation, provider/tool dispatch, or production activity.

**Reviewed artifacts:** WP0 architecture ratification proposal; WP1 durable action ledger event contract proposal; Phase 3 implementation plan (PR #903); pure lifecycle prototype (PR #905).

## 1. Review outcome

The WP1 proposal is a sound safety-oriented baseline for append-only events, tenant binding, idempotency replay, compare-and-append, fencing, crash recovery, and evidence-bound reconciliation. It is not yet a complete implementation contract.

**Recommendation: AMEND BEFORE RATIFICATION.** Resolve the blocking semantics below in the design packet and record explicit WP0 decisions. Until then, keep work documentation-only and side-effect-free.

## 2. Blocking findings

### F-01 — Distinguish action outcome from dispatch-attempt outcome

The proposal uses terminal action states `SUCCEEDED` and `FAILED`, while also describing attempt-specific failures and reconciliation. It does not define whether a definite failed attempt can be followed by a new safe attempt under the same action.

This creates a semantic dead end: a provider-authoritative result that proves an attempt did not succeed may resolve to terminal `FAILED`, but idempotency replay must return the existing action and cannot create a new attempt. Conversely, allowing a new attempt without a formal transition could turn a terminal action into a retry.

**Required amendment:**
- Define whether `FAILED` means the action is definitively complete with failure, or only that one attempt failed.
- If retry after authoritative non-execution is permitted, model it explicitly (for example, separate attempt outcome from action lifecycle, with a policy-authorized `RETRY_ELIGIBLE`/new-attempt command).
- Bind every new attempt to a fresh final authorization check, unique attempt ID, and explicit retry policy; never infer retry permission from a timeout, lease expiry, or absence of a provider record.
- Add transition and replay tests for definitive non-execution, definitive provider failure, and ambiguous outcome.

### F-02 — Define the dispatch uncertainty boundary as durable facts

The crash matrix conservatively treats a crash after the durable attempt marker but before adapter invocation as `UNKNOWN`. That is safe, but the event vocabulary currently does not distinguish “attempt prepared/claimed” from “adapter call may have started.”

**Required amendment:**
- Specify exact ordered facts, such as attempt reservation, final authorization revalidation, durable call-boundary marker, adapter invocation, and outcome observation.
- State which facts are persisted atomically and which are process-local observations only.
- Define recovery behavior for every gap between those facts. If the system cannot prove the adapter call did not begin, it must remain `UNKNOWN`.
- Ensure a stale worker cannot invoke the adapter after losing its fencing/ownership right; a database fence alone is insufficient unless the adapter boundary checks it immediately before invocation.

### F-03 — Reconciliation needs its own attempt identity and concurrency contract

The proposal models `UNKNOWN -> RECONCILING` but does not fully define concurrent or repeated reconciliation operations, their identities, or evidence association when multiple observations race.

**Required amendment:**
- Give each reconciliation operation a unique `reconciliation_id`, actor, start event, and scope binding to one `action_id` + `attempt_id`.
- Define single-winner or safely concurrent observation semantics, claim/fencing behavior, and stale-worker rejection.
- Distinguish raw observation, validated evidence, and accepted resolution. An observation must not mutate lifecycle state until authority, freshness, replay resistance, and binding checks pass.
- Define duplicate evidence handling and deterministic resolution when evidence conflicts.

### F-04 — Define deterministic projection rebuild and event validation

The proposal requires an atomic event append and projection update, but does not specify how a projection is rebuilt or how readers detect a projection inconsistent with the event stream.

**Required amendment:**
- Define a deterministic reducer keyed by explicit event/schema versions.
- Specify validation of sequence continuity, legal transition, actor authority, required references, tenant/action binding, and event-specific invariants before append.
- Define startup/read-time behavior when projection version, sequence, or digest differs from the accepted event stream: fail closed and quarantine/flag the aggregate; never silently repair by discarding events.
- Add replay-from-genesis tests and compare rebuilt projection with the stored projection after every accepted event.

### F-05 — Clarify atomicity and idempotency under uncertain write acknowledgement

The error taxonomy correctly identifies ambiguous write timeouts, but the API contract should make lookup/retry semantics exact when the client does not know whether the first transaction committed.

**Required amendment:**
- Define the authoritative lookup key and scope for resolving an ambiguous create/append acknowledgement.
- Same-key/same-digest replay must return the existing action and current authoritative state without a new attempt.
- Same-key/different-digest must remain a conflict, including after restart and across independent processes.
- Define behavior if the idempotency record exists but its event/projection is unavailable or inconsistent: return an explicit unavailable/integrity error, not a second create.

## 3. Important clarifications

### F-06 — Event time and ordering

Per-action sequence is authoritative ordering; wall-clock timestamps must not be used to reorder events. Define clock source, precision, allowed skew, and whether `occurred_at` is actor-reported or service-observed. Preserve `recorded_at` as ledger acceptance time. Tests should prove out-of-order wall clocks cannot alter the reducer result.

### F-07 — Event identity and integrity scope

Define event-ID uniqueness scope (global or repository/tenant scoped), collision behavior, and whether event IDs are generated by trusted server code. Specify what `integrity_metadata` covers: canonical envelope bytes, prior-event digest, schema version, and key/version references if signing is selected. Do not claim tamper evidence until the threat model covers runtime credentials, database owner/superuser, backups, and key custody.

### F-08 — Schema/version compatibility

Define whether unknown event types, unknown required fields, unsupported schema versions, or digest versions are rejected at write and read time. Readers must not silently skip unknown security-relevant events. Projection rebuild and migration compatibility need explicit versioned test vectors.

### F-09 — Separate provider facts from operator decisions

The proposal correctly says operator resolution is not provider evidence. Make the event taxonomy and state machine enforce this distinction: operator resolution should record the authority, rationale, evidence reviewed, and decision basis, and must never manufacture a provider receipt or overwrite an earlier UNKNOWN/observation.

## 4. Proposed acceptance additions

A future implementation should remain BLOCKED until tests demonstrate:

- authoritative failure that proves non-execution versus failure after external execution are distinct;
- no retry from UNKNOWN, timeout, lease expiry, or inconclusive reconciliation;
- retry eligibility, if supported, is explicit, policy-authorized, and attempt-scoped;
- concurrent reconciliation workers cannot commit conflicting resolutions;
- stale reconciliation and dispatch workers cannot append or invoke after losing ownership/fencing;
- event-stream replay deterministically reconstructs the projection;
- unknown event/schema versions fail closed;
- ambiguous write acknowledgement resolves through the same idempotency scope without duplicate action/attempt;
- event ordering is sequence-based and independent of wall-clock skew;
- tampered, duplicate, stale, cross-tenant, wrong-attempt, and conflicting evidence is rejected.

Every result must be tied to the exact commit and reproducible test command. Missing infrastructure or untestable paths are **BLOCKED**, not PASS.

## 5. Decision boundary and next gate

1. Review and amend the WP0/WP1 design documents only.
2. Record explicit decisions and rationale for each affected WP0 item; no inference from merged documentation or CI.
3. After WP0 is explicitly ratified, prepare a separately scoped WP1 pure-interface/model implementation plan.
4. WP2 persistence, PostgreSQL integration, role provisioning, staging connectivity, deployment, and any provider dispatch remain separately gated and unauthorized by this review.

**This review memo is not an approval, ratification, or implementation authorization.**
