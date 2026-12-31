# Action Ledger Contract v2

This package contains pure Go contract values, structural validators, typed
errors, and declarations for future repository/verifier boundaries.

It does not authenticate actors, authorize commands, verify external evidence,
persist events, enforce distributed fencing, reserve durable idempotency keys,
or dispatch work. A structurally valid decision/evidence reference is not
proof that the referenced authority or evidence is authentic, current, or
correctly scoped.

## Immutable action and event scope

Every event is required to carry:
- action ID, tenant ID, and issuer-qualified principal;
- versioned immutable intent digest;
- unique event ID, positive sequence, and supported schema version;
- actor kind and actor reference.

ValidateDispatchOrder expects the complete action event stream in sequence
order. It rejects sequence gaps/reordering, duplicate event IDs, tenant,
principal, or intent drift, missing proposal/authorization, denial before
dispatch, expected-version/sequence mismatch, duplicate reservation/revalidation/boundary facts,
and a dispatch boundary that is not preceded by one matching reservation and
final authorization revalidation. Reservation, revalidation, and dispatch
events must carry the same adapter contract version and provider identity,
along with expected aggregate version and fencing generation. It remains a
local structural check only:
it cannot prove stream completeness, durable integrity, distributed fencing,
current authorization, or safe adapter invocation.

## Retry

RetryAuthorization binds the action, tenant, issuer-qualified principal,
immutable intent digest, adapter contract version, provider identity,
expected aggregate version, fencing generation, prior attempt, evidence
reference, fresh decision reference, and distinct new attempt ID. It accepts
only DEFINITE_NOT_EXECUTED. UNKNOWN is never retry permission.

Validation only checks required structure. Implementations must independently
verify that the non-execution evidence is authoritative and bound to the same
action, tenant, principal, intent, prior attempt, and adapter contract, and
that the fresh decision is current and authorizes the new attempt. A reference
string alone is not evidence or authority.

## Reconciliation

Reconciliation events and command values bind:
- reconciliation, action, and attempt IDs;
- tenant, issuer-qualified principal, and immutable intent digest;
- adapter contract version and provider identity;
- expected aggregate version and fencing generation;
- actor identity and authority-decision reference.

Observation commands require an immutable raw observation reference.
Validated-evidence commands bind that observation to the validated evidence.
Evidence-based resolution commands accept only a validated evidence reference
and require a trusted system actor. Caller principals cannot issue
reconciliation commands. Operator resolution uses a separate
OperatorResolutionCommand and repository method, requires the distinct
operator actor kind, authority-decision reference, rationale, and reviewed
evidence, and is never represented as provider evidence.

Event actor kinds are constrained by event type: a principal may propose an
action but cannot assert authorization or issue reconciliation resolution;
policy/ledger decisions are system-attributed; provider observations are
provider-attributed; operator adjudication is operator-attributed. These
structural checks do not authenticate the referenced identity or decision.

These are structural requirements. Trusted verifiers must authenticate the
actor/decision and validate evidence authenticity, freshness, provider scope,
and attempt binding. Repository implementations must atomically enforce
expected-version and fencing preconditions and single-resolution semantics.

## Version compatibility

The package is explicitly schema v2. The existing
internal/actionledger/model schema-v1 reducer remains unchanged and retains
its historical event semantics. No implicit v1/v2 conversion is provided.


## Full lifecycle transition validation

`ValidateLifecycle` validates ordered v2 event streams (including valid
prefixes) across action policy, dispatch attempts, outcomes, and reconciliation.
It rejects outcome observations before a dispatch boundary, duplicate outcome
facts, outcome acceptance without a prior observation, outcome acceptance after
reconciliation begins, reconciliation after an accepted outcome, multiple
reconciliation IDs for one attempt, reconciliation before an observed attempt outcome, observations/evidence outside the matching active
reconciliation, resolution without validated evidence, and duplicate
resolution. It also requires reconciliation evidence validation to reference
an observation recorded by that reconciliation.

The current v2 event vocabulary does not contain a retry-authorization event,
so the validator rejects a second attempt for the same action rather than
silently treating a structurally valid new attempt as an authorized retry.

The validator is a pure structural transition check. It does not infer whether
an observed outcome is UNKNOWN or definite because the current event envelope
does not encode that outcome classification; it does not verify evidence,
authorize the actor, enforce persistence/concurrency, or prove fencing at a
runtime boundary. Schema v1 remains handled by the unchanged v1 model reducer;
this package does not convert v1 events into v2 events.


### Reconciliation lifecycle binding (WP1-C)

The v2 lifecycle validator binds each reconciliation to its attempt, provider,
adapter contract version, and fencing generation. Every subsequent event in
that reconciliation must preserve those values. Evidence-based resolution must
reference the exact evidence reference recorded by the validation event, and
an attempt accepts at most one terminal resolution across all reconciliation
IDs. Events that carry an expected aggregate version must match the event's
contiguous lifecycle sequence. These are structural checks only: they do not
authenticate evidence, establish distributed fencing, or provide persistence
and concurrency guarantees.


The attempt-level outcome paths are mutually exclusive: an observed outcome
may be accepted, or the attempt may enter one reconciliation, but neither path
may be entered after the other has begun. A reconciliation ID is bound once
per attempt. An inconclusive event is non-terminal: the same reconciliation
remains active and may receive further observations and evidence. Evidence
resolution and operator resolution remain mutually exclusive terminal paths.
