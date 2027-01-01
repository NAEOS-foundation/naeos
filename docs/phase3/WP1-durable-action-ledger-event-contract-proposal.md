<!-- Copyright 2026 NAEOS contributors -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Phase 3 WP1 — Durable Action Ledger Event Contract (Proposal)

**Status: HISTORICAL DESIGN INPUT — SUPERSEDED WHERE INCONSISTENT.** The normative WP1 contract baseline is the project-owner-ratified amendment v0.1 dated 2026-12-20: [NAEOS Phase 3 WP1 Required Contract Amendments](../security/NAEOS-PHASE3-WP1-CONTRACT-AMENDMENTS-v0.1.md). This original proposal remains useful context but must not override the ratified amendment. Ratification does not authorize WP2 persistence, schema/role changes, database access, credentials, provisioning, deployment, endpoint activation, provider/tool dispatch, or production activity.

**Depends on:** Phase 3 implementation plan (PR #903), WP0 architecture ratification proposal, and the side-effect-free lifecycle prototype merged in PR #905.

## 1. Purpose and non-goals

WP1 specifies the logical contract that a future durable action ledger would have to satisfy. It is intended to make event semantics and failure behavior testable before any persistence implementation is authorized.

In scope:

- immutable action identity and event identity;
- append-only event semantics and aggregate ordering;
- lifecycle transition preconditions;
- idempotency and conflict behavior;
- concurrency and claim/fencing requirements;
- crash boundaries and UNKNOWN handling;
- reconciliation evidence references;
- logical atomicity and invariants;
- testable acceptance criteria.

Out of scope:

- selecting or provisioning a database;
- SQL migrations, tables, indexes, triggers, roles, or grants;
- connecting to Supabase or any staging/production database;
- implementing a repository, dispatcher, adapter, or provider integration;
- authorizing or executing real actions;
- deciding unresolved WP0 architecture items by implication.

## 2. Terminology

| Term | Meaning |
|---|---|
| Action | One immutable requested unit of work, identified by action_id |
| Intent | The immutable, typed request content to which identity, tenant, and policy decision are bound |
| Event | An immutable fact recording a lifecycle or audit occurrence |
| Aggregate | The action and its ordered event stream |
| Attempt | One uniquely identified possible external dispatch attempt |
| Claim | A temporary coordination right to perform a specific ledger operation |
| Fence | A monotonically increasing generation/token that makes stale claim holders unable to commit |
| Observation | Information obtained during reconciliation; not itself proof of authoritative outcome |
| UNKNOWN | Outcome cannot safely be determined; automatic redispatch is prohibited |

## 3. Proposed logical records

The following are logical records, not proposed SQL definitions. Field types and storage representation remain subject to WP0 ratification.

### 3.1 Action identity

An action record should reference:

- action_id: globally unique opaque identifier;
- tenant_id: trusted server-resolved tenant scope;
- principal_issuer and principal_subject: canonical authenticated identity;
- idempotency_key: caller-provided high-entropy key, scoped as ratified in WP0;
- intent_digest and intent_digest_version;
- created_at;
- current_state: a projection derived from the accepted event stream, never an independently authoritative mutable truth;
- aggregate_version: last accepted event sequence/version.

Do not store credentials, bearer tokens, raw secrets, or unnecessary raw argument payloads in the event envelope. Whether the complete normalized intent is retained requires a separate data-classification and retention decision.

### 3.2 Event envelope

A candidate event envelope contains:

| Field | Required | Semantics |
|---|---:|---|
| event_id | Yes | Unique immutable event identifier |
| action_id | Yes | Aggregate identifier |
| tenant_id | Yes | Trusted tenant scope; checked against action |
| sequence | Yes | Strictly increasing per action, starting at 1 |
| event_type | Yes | Versioned event kind |
| from_state | Conditional | Expected prior state; absent only for creation |
| to_state | Conditional | Resulting state where the event changes lifecycle |
| actor_type / actor_id | Yes | Authenticated human or service actor |
| occurred_at | Yes | Event occurrence time |
| recorded_at | Yes | Ledger acceptance time |
| schema_version | Yes | Envelope schema version |
| intent_digest / version | Conditional | Required where event relies on intent binding |
| decision_ref | Conditional | Reference to independently verifiable policy decision |
| attempt_id | Conditional | Required for dispatch-attempt lifecycle facts |
| evidence_ref / digest | Conditional | Reference and digest; never assume digest alone proves authority |
| correlation_id | Recommended | Cross-component trace correlation |
| causation_id | Recommended | Event or command that caused this event |
| metadata | Restricted | Allowlisted non-secret metadata only |
| integrity_metadata | Pending | Format and threat model not yet ratified |

Event types should be explicit and versioned, for example: ACTION_PROPOSED, ACTION_AUTHORIZED, ACTION_DENIED, DISPATCH_ATTEMPT_RECORDED, DISPATCH_OUTCOME_UNKNOWN, DISPATCH_SUCCEEDED, DISPATCH_FAILED, RECONCILIATION_STARTED, RECONCILIATION_INCONCLUSIVE, RECONCILIATION_RESOLVED, and OPERATOR_RESOLUTION_RECORDED.

The event type is not a substitute for validation. A writer must validate actor authority, aggregate scope, sequence, expected state, required references, and event-specific invariants.

## 4. Append and projection invariants

A future implementation must demonstrate all of the following:

1. **Append-only history:** accepted events are never updated or deleted by normal runtime, reconciliation, or operator paths.
2. **Single aggregate order:** one action has one unambiguous contiguous event sequence. Concurrent writers cannot both commit the same next sequence.
3. **Atomic append and projection:** acceptance of an event and advancement of its current-state projection/aggregate version are one logical atomic operation. A partial commit is not observable as success.
4. **Compare-and-append:** each command states the expected aggregate version and expected prior state. A stale command conflicts; it must reload and re-evaluate rather than overwrite.
5. **Tenant binding:** every read, append, idempotency lookup, claim, and evidence association is scoped to trusted tenant context. Caller-supplied tenant values are not authority.
6. **Intent binding:** events that authorize or attempt dispatch reference the exact immutable intent digest and version.
7. **Terminal immutability:** SUCCEEDED, FAILED, and DENIED cannot transition to another lifecycle state. Any later administrative correction is a separate audited record and cannot rewrite history.
8. **No implicit retry:** UNKNOWN cannot be transitioned directly to DISPATCHING. A reconciliation process must establish whether another attempt is safe under an explicitly reviewed adapter contract.
9. **No fabricated certainty:** absence of an error response is not success; a timeout or process crash after the uncertainty boundary is UNKNOWN unless authoritative evidence proves otherwise.
10. **No secret-bearing events:** event payloads and logs use allowlisted metadata and references, not credentials or unredacted sensitive arguments.

A hash chain, signed event, external anchor, or database-enforced append-only mechanism is not selected by this proposal. The threat model must state whether the system protects against compromised runtime credentials, database owners/superusers, backup operators, or only ordinary application writers before an integrity mechanism is chosen.

## 5. Lifecycle command contract

The current pure prototype defines the candidate states and transition graph. This table adds command preconditions but does not ratify them.

| Command | Expected prior state | Required checks | Candidate result |
|---|---|---|---|
| CreateAction | None | Trusted identity/tenant, validated immutable intent, idempotency resolution | PROPOSED |
| RecordAuthorization | PROPOSED | Decision verifiable and bound to exact action/intent/scope; decision fresh | AUTHORIZED |
| RecordDenial | PROPOSED or pre-dispatch AUTHORIZED | Explicit denial or failed final revalidation; no dispatch attempt exists | DENIED |
| BeginDispatch | AUTHORIZED | Last-boundary policy revalidation; durable attempt identity/marker; single-winner claim | DISPATCHING |
| RecordDefiniteSuccess | DISPATCHING | Adapter contract proves success for exact attempt and binding | SUCCEEDED |
| RecordDefiniteFailure | DISPATCHING | Adapter contract proves failure and proves external action did not succeed | FAILED |
| RecordUncertainOutcome | DISPATCHING | Timeout, crash, response loss, or otherwise ambiguous outcome | UNKNOWN |
| BeginReconciliation | UNKNOWN | Authorized reconciliation actor; action/attempt scope validated | RECONCILING |
| RecordInconclusive | RECONCILING | Evidence missing, stale, invalid, conflicting, or non-authoritative | UNKNOWN |
| RecordAuthoritativeOutcome | RECONCILING | Adapter-specific authoritative evidence bound to action, attempt, tenant, principal, intent digest, and provider | SUCCEEDED or FAILED |

A transition from AUTHORIZED to DENIED is valid only before a dispatch attempt may have occurred. After the uncertainty boundary, use UNKNOWN rather than retroactively denying the action.

The definition of the uncertainty boundary must be explicit per adapter. Conservatively, once the durable attempt marker is committed and control is about to cross into adapter code, a crash or lost response must be treated as potentially dispatched unless the implementation can prove the call did not begin.

## 6. Idempotency contract proposal

For a given ratified idempotency scope and key:

- First accepted request creates one action identity and immutable intent digest.
- A repeated request with the same canonical digest returns the existing action identity and its current state; it does not create a second action or dispatch attempt.
- A repeated request with a different digest returns a typed conflict; it must not overwrite the original intent.
- A concurrent first-writer race has exactly one winner. Losers reload the winner and apply the same-digest/same-key or different-digest conflict rule.
- An UNKNOWN action remains UNKNOWN on replay. Replay must not trigger dispatch or claim a new attempt.
- Retention of idempotency keys/tombstones is unresolved until WP0-10 is ratified; do not add a default retention window here.

Canonicalization details, digest version migration, key entropy requirements, and behavior across tenant membership changes remain WP0 decisions.

## 7. Concurrency, claims, and fencing

An in-process mutex is not sufficient evidence for multi-process correctness.

A future implementation must prove, using independent processes and independent database connections, that:

- only one writer can append a given aggregate version;
- only one dispatch attempt can be committed for a given authorized action under the applicable policy;
- stale claim holders cannot commit after a newer claim generation has been issued;
- claim expiry does not itself prove that an external dispatch did not occur;
- recovery after worker termination never automatically re-dispatches an ambiguous attempt;
- idempotency uniqueness conflicts are handled by reloading authoritative persisted state, not by blind retry.

Lease duration, claim storage, fencing-token generation, and database isolation level are unresolved implementation choices. A lease alone is insufficient if an expired worker can still perform an external side effect; the adapter boundary must enforce the fencing/ownership contract or remain unavailable.

## 8. Crash-point matrix

| Crash point | Required safe interpretation | Forbidden behavior |
|---|---|---|
| Before action is durably accepted | No action accepted; caller may retry same idempotency key | Claim that an action exists |
| After action acceptance, before authorization event | PROPOSED | Dispatch |
| After authorization, before attempt marker | AUTHORIZED; revalidate before any later dispatch | Assume prior authorization remains fresh indefinitely |
| After attempt marker, before adapter call | Conservative UNKNOWN on recovery unless implementation proves adapter call did not begin | Automatically create a new attempt |
| During adapter call | UNKNOWN unless authoritative result is available | Treat timeout as definite failure |
| Adapter succeeded, response lost | UNKNOWN until authoritative reconciliation | Redispatch because no receipt was persisted |
| Adapter returned definite failure, before ledger outcome append | Recover using adapter-specific reconciliation; otherwise UNKNOWN | Assume FAILED from process-local memory |
| During reconciliation before evidence append | Remain UNKNOWN/RECONCILING according to durable event history | Discard prior UNKNOWN or fabricate resolution |
| Evidence accepted but projection update fails | Atomicity must ensure either both accepted or neither | Expose a resolved state without its event |

This matrix intentionally favors safety over availability. The adapter-specific contract must identify which observations are authoritative and which are merely suggestive.

## 9. Reconciliation contract

Reconciliation is not a retry mechanism. It is a separate, authorized operation that gathers and validates evidence for an existing attempt.

Evidence validation must bind at minimum to:

- action_id and attempt_id;
- tenant_id and canonical principal scope;
- immutable intent digest and digest version;
- adapter/provider identity;
- observed outcome and provider-side reference where available;
- evidence freshness and replay protection;
- authority class and validation result.

A receipt, webhook, provider query, or status response is authoritative only if an adapter-specific review establishes its authenticity, freshness, scope binding, and semantics. A local timeout, missing record, generic HTTP response, or operator assertion is not automatically authoritative.

Operator resolution must be a separate explicitly authorized and audited event. It must preserve the original UNKNOWN history and identify the operator, rationale, evidence reviewed, and resolution authority. It must not be mislabeled as provider evidence.

## 10. Error taxonomy

A future API should distinguish at least:

- INVALID_INPUT: request fails structural validation;
- UNAUTHENTICATED: caller identity cannot be verified;
- UNAUTHORIZED: caller lacks permission for the requested ledger operation;
- TENANT_SCOPE_MISMATCH: trusted scope does not match action;
- IDEMPOTENCY_CONFLICT: same scope/key used with a different intent digest;
- VERSION_CONFLICT: aggregate version or expected state is stale;
- CLAIM_CONFLICT: another valid owner holds the operation;
- INVALID_TRANSITION: lifecycle precondition is not satisfied;
- DECISION_STALE_OR_INVALID: decision cannot be revalidated;
- EVIDENCE_INVALID_OR_NONAUTHORITATIVE: reconciliation evidence fails validation;
- OUTCOME_UNKNOWN: outcome cannot safely be established;
- STORAGE_UNAVAILABLE: durable acceptance cannot be confirmed.

An infrastructure timeout after a write request must not be reported as a definite write failure unless the caller can determine whether the commit occurred. Return a retry-safe ambiguity response and require lookup by the same idempotency key.

## 11. Acceptance test plan (no database required at this proposal stage)

The contract should be considered testable only when a later implementation can provide evidence for:

- exhaustive state-transition table tests, including all illegal state pairs;
- same-key/same-digest replay returns one action identity and no new attempt;
- same-key/different-digest returns conflict and preserves original intent;
- concurrent first-writer race yields one accepted action;
- concurrent aggregate append yields one winner per expected version;
- terminal state cannot be rewritten;
- UNKNOWN replay cannot dispatch;
- claim expiry and stale fencing token cannot authorize a second dispatch;
- crash injection at every row in the crash-point matrix;
- reconciliation rejects wrong action, attempt, tenant, principal, digest, provider, stale evidence, and replayed evidence;
- operator resolution is distinguishable from provider-authoritative evidence;
- tenant isolation tests cover lookup, replay, append, claim, and reconciliation;
- database privilege tests prove runtime cannot perform DDL or rewrite/delete event history (only after DB-role decisions and explicit staging authorization);
- multi-process tests use independent processes and connections, not a shared in-process mutex;
- all test evidence records exact commit, test command, environment, and outcome.

No acceptance criterion may be marked PASS without reproducible evidence. Missing infrastructure or untestable paths are BLOCKED, not PASS.

## 12. Decisions still open

This proposal intentionally does not settle:

1. WP0 canonicalization algorithm, typed intent fields, and digest migration.
2. Idempotency key entropy, exact scope, and tombstone retention.
3. Verified identity and tenant-membership freshness/revocation semantics.
4. Policy decision reference format, maximum age, and final revalidation protocol.
5. Whether lifecycle event types need additional pre-dispatch rejection or cancellation states.
6. Database technology, transaction isolation, schema layout, and atomic projection strategy.
7. Claim/lease/fencing implementation and adapter enforcement.
8. Event integrity mechanism and database superuser threat model.
9. Reconciliation authority per adapter and operator-resolution governance.
10. Retention, archive, erasure, and backup policies.
11. Runtime, migration, and reconciliation database privilege matrix.
12. Staging topology, outbound network controls, and separate staging approval.

## 13. Scope guard and next gate

Until WP0 is explicitly ratified, this document and the existing pure lifecycle model are review artifacts only. No persistence implementation or integration work is authorized.

After WP0 ratification, a separate WP1 implementation plan should identify a pure repository interface and test doubles first. Persistent storage, PostgreSQL integration, roles, and staging tests remain separately gated by the relevant WP2 acceptance and explicit staging authorization.

**Merge of this proposal, review approval, CI success, or silence does not constitute WP0 ratification.**


---

## 14. Amendment v0.2 — review findings F-01 through F-09

**Status: PROPOSAL ONLY — NOT RATIFIED.** This amendment is part of the design contract for review. If this section conflicts with an earlier section, this amendment is the newer proposed interpretation; the conflict must be resolved in the ratification record rather than silently inferred. It does not authorize implementation or alter WP0's DRAFT / NOT RATIFIED status.

### 14.1 Separate action lifecycle from dispatch-attempt lifecycle (F-01)

The action and each dispatch attempt are distinct aggregates of meaning:

- **Action outcome** answers whether the requested unit of work is complete.
- **Attempt outcome** answers what happened during one uniquely identified invocation attempt.
- A failed attempt is not automatically a failed action.

Each attempt has a unique `attempt_id` and an independently recorded outcome. The proposed attempt outcomes are:

| Attempt outcome | Meaning | Retry implication |
|---|---|---|
| `SUCCEEDED` | Adapter-specific authoritative evidence proves the requested effect occurred | Action may resolve to `SUCCEEDED`; no retry |
| `DEFINITE_NOT_EXECUTED` | Evidence proves the adapter call/effect did not occur | May be considered for a separately authorized retry; not an automatic retry |
| `DEFINITE_FAILURE` | Evidence proves the provider processed the attempt and returned a final failure | Action outcome is resolved according to the action's semantics; retry requires an explicit policy decision and must not be inferred |
| `UNKNOWN` | Execution/effect cannot be established | No retry or new attempt until authoritative reconciliation resolves the uncertainty |

The action's `FAILED` state means the action is definitively complete with an unsuccessful outcome and is not retryable. A retryable action must not be represented as terminal `FAILED`. If retry is supported, model an explicit action-level `RETRY_ELIGIBLE` (or equivalent nonterminal condition) and a `CreateNextAttempt` command. That command must require: (1) a prior attempt resolved as `DEFINITE_NOT_EXECUTED` or an explicitly ratified retryable provider failure; (2) a distinct policy decision authorizing another attempt; (3) fresh final-boundary revalidation; (4) a new unique `attempt_id`; and (5) a durable link to the prior attempt and retry rationale. A timeout, lease expiry, process restart, missing provider record, or `UNKNOWN` state never establishes retry eligibility.

The existing pure lifecycle graph is not silently changed by this proposal. Its terminal-state semantics and any new action-level state/command require explicit WP0-05 ratification and a separately reviewed model change.

### 14.2 Durable dispatch uncertainty boundary (F-02)

The dispatch protocol must distinguish durable facts from process-local observations. The proposed ordered facts are:

1. `ATTEMPT_RESERVED`: a unique attempt is durably created and bound to action, tenant, principal, immutable intent digest/version, and authorization-decision reference. No adapter invocation is implied.
2. `FINAL_AUTHORIZATION_REVALIDATED`: the trusted gateway records the result and version/reference of a successful final authorization check, including its freshness boundary. A failed/indeterminate check prevents invocation.
3. `CALL_BOUNDARY_COMMITTED`: the gateway durably records that it is crossing the last controllable boundary into adapter invocation. This is the conservative uncertainty boundary.
4. `ADAPTER_INVOCATION_OBSERVED`: optional process-local telemetry; it is not a durable fact and cannot independently resolve recovery.
5. `ATTEMPT_OUTCOME_RECORDED`: a durable, validated outcome event for the exact attempt.

Steps 1–3 must be ordered and committed before the adapter can be invoked. No database transaction is held open across the adapter call. If the process crashes after `CALL_BOUNDARY_COMMITTED`, or the adapter response is lost, recovery treats the attempt as `UNKNOWN` unless authoritative evidence proves a different outcome. If the process crashes after reservation or final revalidation but before the call-boundary commit, the adapter must not have been invoked; recovery may safely expire/abandon that reservation only if the implementation proves the adapter boundary enforces this ordering.

A stale worker must be unable to invoke the adapter after losing ownership. A database fencing token alone is insufficient if the worker can call the adapter without presenting a currently valid fencing/ownership proof. The final gateway/adapter boundary must validate the current claim generation immediately before invocation. If the adapter cannot enforce this property, automatic dispatch remains unavailable.

### 14.3 Reconciliation operation identity and concurrency (F-03)

Every reconciliation operation has a unique `reconciliation_id`, authenticated actor, start time, and immutable scope binding to exactly one `action_id`, `attempt_id`, tenant, principal, intent digest/version, and adapter/provider identity.

The event model must distinguish these stages:

- **Raw observation:** untrusted data returned by a provider query, webhook, receipt, or other source. It does not change lifecycle state.
- **Validated evidence:** observation that passes authenticity, freshness, replay, scope, schema/version, and adapter-specific semantic validation.
- **Accepted resolution:** a durable decision that consumes validated evidence and resolves the referenced attempt/action.

Reconciliation workers require their own claim/fencing generation. Concurrent observations may be retained independently, but only one accepted resolution may win for a given unresolved attempt under the ratified conflict policy. Stale workers cannot append a resolution after losing their claim. Duplicate evidence is deduplicated by a stable evidence identity/digest within an explicitly defined scope. Conflicting authoritative evidence must produce an explicit conflict/quarantine condition and remain unresolved; do not select whichever response arrived last.

An operator resolution is a distinct event and authorization path. It must include operator identity, authority, rationale, evidence reviewed, and decision basis. It is never provider evidence and cannot overwrite the raw observations or earlier `UNKNOWN` history.

### 14.4 Deterministic reducer and projection integrity (F-04)

The event stream is the authoritative history; current state is a deterministic projection. A reducer must be a pure, deterministic function of the ordered event sequence and explicit event/schema versions.

Before accepting an event, validate at least:

- supported envelope, event, and digest versions;
- unique event identity under the ratified uniqueness scope;
- contiguous per-action sequence and expected aggregate version;
- legal transition and event-specific preconditions;
- trusted actor authority for the event type;
- action/tenant/principal/attempt/reconciliation binding;
- required intent, decision, evidence, and causation references;
- canonical encoding and integrity metadata where ratified.

Projection rebuild starts from genesis and applies every accepted event in sequence. Rebuilt state, aggregate version, and any projection digest must match the stored projection. A mismatch, sequence gap, unsupported security-relevant event, invalid transition, or integrity failure causes fail-closed behavior: mark the aggregate unavailable/quarantined, emit an operational alert, and do not dispatch or silently discard/reorder events. Any repair is a separately authorized, audited procedure that preserves the original evidence.

Acceptance tests must replay from genesis after every event, compare rebuilt and stored projections, inject sequence gaps/tampering/unknown versions, and prove readers and dispatch paths fail closed on inconsistency.

### 14.5 Ambiguous write acknowledgement and idempotent recovery (F-05)

For an ambiguous create acknowledgement, the authoritative resolution key is the complete ratified idempotency scope plus idempotency key. The lookup must return the authoritative action identity, immutable intent digest/version, event-stream integrity status, and current projection status.

- Same scope/key + same canonical digest: return the existing action and authoritative current state; never create another action or attempt.
- Same scope/key + different digest: return `IDEMPOTENCY_CONFLICT`; never mutate the original intent.
- Idempotency key exists but its action/event stream/projection is missing, unreadable, or inconsistent: return an explicit integrity/unavailable error and quarantine as appropriate; never create a replacement action.
- A caller retry after timeout uses the same key and digest. It must not mint a new key to bypass an unresolved write.
- The same semantics must hold across process restart and independent concurrent clients.

The write API must not claim definite failure merely because its acknowledgement timed out. It must return an ambiguity result instructing the caller to resolve using the same idempotency scope. Event append ambiguity similarly requires lookup by action identity and expected aggregate version/event identity; a retry must not append a duplicate event.

### 14.6 Time and ordering (F-06)

Per-action sequence is the sole authoritative event order. Neither `occurred_at` nor `recorded_at` may reorder events or determine lifecycle state.

The envelope must distinguish:
- `occurred_at`: service-observed occurrence time, or explicitly labeled actor/provider-reported time; its source must be recorded.
- `recorded_at`: trusted ledger service time at acceptance.
- `sequence`: authoritative aggregate order assigned atomically by the ledger.

Specify timestamp format (UTC RFC 3339 with fixed precision), clock source, and tolerated skew as operational metadata. Clock skew, duplicate timestamps, or out-of-order provider timestamps must not change reducer output. Tests must deliberately use reversed and identical timestamps while preserving sequence order.

### 14.7 Event identity and integrity threat model (F-07)

Event IDs are generated by trusted service code and are globally unique unless WP0 explicitly ratifies a narrower scope. Collision or duplicate-ID reuse with different content is an integrity error, not an update. The event ID, action ID, sequence, and canonical event bytes are immutable.

Before selecting an integrity mechanism, the threat model must identify protection against: ordinary runtime writers, compromised runtime credentials, migration-role misuse, database owner/superuser, backup/restore operators, and signing-key compromise. If cryptographic chaining/signatures are selected, define exactly which canonical bytes are covered (including schema/event version, aggregate identity, sequence, prior-event digest, and payload digest), key custody/rotation, verification behavior, and external anchoring assumptions. Do not describe the ledger as tamper-proof or tamper-evident until the chosen mechanism is independently verified against the stated threat model.

### 14.8 Unknown version compatibility (F-08)

Writers reject unsupported event types, required fields, schema versions, canonicalization/digest versions, and incompatible command versions. Readers and reducers must fail closed on unknown security-relevant event types or unsupported versions; they must never silently skip an event and continue to a permissive projection.

Forward compatibility is allowed only for explicitly designated non-security metadata fields whose semantics are guaranteed not to affect authorization, identity, ordering, state, or evidence. Version upgrades require versioned test vectors, deterministic old/new reader behavior, and an explicit migration/compatibility decision. An implementation must not reinterpret historical canonical bytes using a newer algorithm.

### 14.9 Provider facts versus operator decisions (F-09)

Use distinct event types and actor classes for provider-originated observations, validated provider evidence, accepted provider resolution, and operator resolution. Provider evidence must preserve source identity, raw-observation reference/digest, validation result, adapter contract version, and relevant provider reference. Operator resolution must preserve operator identity, authorization basis, rationale, evidence reviewed, and resolution scope.

An operator decision cannot be serialized as a provider receipt, cannot satisfy a provider-authoritative evidence requirement, and cannot erase or rewrite prior observations or `UNKNOWN` events. If operator resolution is permitted by policy, it is an explicitly exceptional terminal decision with its own authority and audit controls; its semantics must be ratified separately.

### 14.10 Consolidated acceptance gates

A future implementation is BLOCKED until reproducible evidence proves all applicable cases:

1. Attempt outcome and action outcome are separate; definite non-execution, provider-declared failure, success, and UNKNOWN are distinguishable.
2. No retry from UNKNOWN, timeout, lease expiry, missing record, or inconclusive reconciliation.
3. A new attempt requires explicit retry eligibility, a distinct policy authorization, final-boundary revalidation, unique attempt identity, and durable linkage to the prior attempt.
4. Crash injection at every boundary from reservation through adapter result; recovery never guesses.
5. Stale dispatch and reconciliation workers cannot invoke adapters or append resolutions after losing ownership/fencing.
6. Concurrent reconciliation cannot accept conflicting resolutions; duplicate evidence is deterministic.
7. Replay from genesis reconstructs projection exactly; tampered, missing, reordered, illegal, or unsupported events fail closed.
8. Ambiguous create/append acknowledgements resolve by the same idempotency/event identity without duplicate action, event, or attempt.
9. Clock skew and timestamp reordering do not alter sequence-based projection.
10. Cross-tenant, wrong-principal, wrong-digest, wrong-attempt, stale, replayed, or conflicting evidence is rejected.
11. Operator resolution is audibly distinct from provider-authoritative evidence.
12. Event integrity claims match a tested threat model and documented key/anchor assumptions.

Each test record must include exact commit SHA, test command, toolchain, environment, and result. No implementation path is PASS without reproducible evidence; missing infrastructure or unavailable adapter semantics remain BLOCKED.

### 14.11 Ratification and scope gate

This amendment refines the WP1 proposal but does not decide the open WP0 choices, including canonicalization, idempotency scope, identity/tenant trust, policy freshness, lifecycle semantics, dispatch ownership, adapter uncertainty boundary, reconciliation authority, DB roles, retention, staging topology, and evidence integrity. Each affected WP0 item still requires an explicit APPROVE / AMEND / REJECT decision with rationale, reviewer, and date.

Until that decision record is complete and explicitly ratified, this remains documentation-only. No runtime implementation, persistence, database/schema/role change, credential use, provisioning, staging connection, deployment, endpoint activation, provider/tool dispatch, or production activity is authorized. Merge, CI success, or silence is not ratification.


## 15. Ratification and precedence note

On 2026-12-20, the project owner ratified the separate WP1 contract amendment v0.1. That amendment resolves the blocking WP1-F01 through WP1-F05 findings and is the normative contract for WP1-C. Where this historical proposal differs from the ratified amendment, the ratified amendment takes precedence. This proposal is not independently ratified and must not be used to infer authorization for persistence or external side effects.
---

## 15. Maintainer ratification record — F-09 operator resolution

**Decision:** APPROVED / RATIFIED for F-09 only  
**Decision date:** 2026-12-05  
**Decision authority:** NAEOS maintainer, explicit approval recorded in the project decision conversation  
**Scope:** Governance semantics for recording an authenticated human operator's administrative resolution when a dispatch outcome remains `UNKNOWN`.

This ratification resolves the F-09 design question: an operator may record a separate administrative resolution for an `UNKNOWN` action only when all of the following controls are satisfied:

1. **Authenticated human principal:** the operator identity is verified using the native NAEOS JWT trust/validation path. An unverified token, provider token accepted without the NAEOS trust contract, static bearer token, agent-supplied identity, or caller-supplied subject is not sufficient.
2. **Dedicated authorization:** the authenticated operator must hold a dedicated, explicit NAEOS permission for operator resolution. General read, deploy, destroy, or ordinary reconciliation permissions do not imply this authority. Authorization is tenant-scoped and revalidated at the final controllable boundary.
3. **Explicit decision record:** the immutable event records the canonical operator issuer and subject, permission/authorization decision reference, action and attempt scope, rationale, decision basis, evidence reviewed (references and digests), timestamp, and correlation/causation references. Secrets and bearer tokens are prohibited from the event.
4. **Append-only semantics:** the operator decision is a new, durable event. It never edits, deletes, replaces, or backdates the original `UNKNOWN` event, raw observations, or provider evidence.
5. **Provider-fact separation:** operator resolution is never represented as a provider receipt, provider observation, validated provider evidence, or provider-authoritative success/failure. The provider outcome remains `UNKNOWN` unless separately resolved by valid provider-authoritative evidence.
6. **Separate administrative disposition:** any administrative closure, accepted-risk, or manual-handling disposition is represented separately from provider outcome and is explicitly labeled as an operator disposition. It cannot authorize redispatch, retry, or a new provider side effect.
7. **Fail-closed behavior:** missing/invalid identity, permission, tenant/action/attempt binding, rationale, evidence references, or durable append causes rejection. No local marker deletion, direct database edit, or natural-language assertion substitutes for the authorized event.

The ratification authorizes **design finalization and a separately reviewed pure-model/interface implementation plan only**. It does not itself authorize a reconciliation endpoint or CLI command, provider adapter invocation, retry, persistent storage, SQL/schema/role changes, staging connectivity, credential use, deployment, or production activity. Those remain subject to implementation review, reproducible tests, and their own explicit environment/operational gates.

### Required implementation evidence

Before any operator-resolution path is enabled, tests must prove:

- unauthenticated, invalid-signature, wrong-issuer/audience, expired, unsupported-algorithm, and unknown-key JWTs are rejected;
- a valid NAEOS JWT without the dedicated permission is denied;
- permission is tenant-scoped and revalidated immediately before append;
- operator identity cannot be supplied or overridden by an agent or request payload;
- missing rationale or evidence-reviewed references are rejected;
- accepted operator events are append-only and durably auditable;
- original `UNKNOWN` and provider observations remain unchanged;
- operator disposition cannot be consumed as provider evidence or trigger dispatch/retry;
- concurrent and stale operator resolutions cannot overwrite or duplicate a winning resolution;
- storage failure returns unavailable and cannot be reported as accepted.

**Decision boundary:** F-09 is ratified. All other unresolved WP0/WP1 decisions remain open unless separately recorded. This record does not convert the entire WP1 proposal into an implementation authorization.
