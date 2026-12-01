# Remote Execution Protocol — WP0 Decision Matrix & WP1 Entry Gates

- **Status:** WP0 baseline ratified; protocol-specific detail and operational gates remain open (not implementation authorization)
- **Date:** 2026-12-01
- **Scope:** PR #914 docs-only; staging/test design; no migrations, runtime, credential, deployment, or production changes

The project owner explicitly ratified WP0-01 through WP0-12 in the Phase 3 architecture ratification record on 2026-11-30. This matrix translates that baseline into protocol-specific implementation details. Ratification is architectural only; it does not authorize infrastructure changes, migrations, staging access, deployment, credentials, external dispatch, or production activity. See `docs/phase3/WP0-architecture-ratification-proposal.md`.

## 1. Decision matrix

| Topic | Recommended baseline | Status | Required evidence / gate |
|---|---|---|---|
| Policy authority | Reuse existing governance control-plane policy contract; no parallel remote policy engine | RATIFIED baseline | Trace compatibility and confirm one authority in implementation |
| Identity | Trusted verified identity; derive issuer/subject and tenant membership server-side; never trust request body identity | RATIFIED baseline; provider/audience details open | Identity-provider/topology review and spoofing tests |
| Tenant | Server-side trusted tenant membership derivation | RATIFIED baseline; exact mapping implementation open | Tenant mapping contract; isolation tests |
| Candidate binding | Versioned deterministic canonical intent digest, typed immutable fields, SHA-256 over deterministic canonical bytes | RATIFIED baseline | Canonicalization profile/test vectors for remote wire format |
| Candidate scope | Bind exact typed immutable intent, tenant/principal, action/target, environment and decision/approval references as defined by contract | RATIFIED baseline at architecture level; wire-field list open | Exact field list, normalization and test vectors |
| Secret handling | Avoid secrets in intent/evidence; enforce scoped credentials and redaction | PROPOSED implementation detail | Secret-reference provider, access and redaction tests |
| Idempotency | Scope tenant + verified issuer + subject + key; same digest replays intent, different digest conflicts | RATIFIED baseline | PostgreSQL uniqueness and cross-process race proof |
| Key lifecycle | 365-day minimal idempotency tombstone design target; never discard active/UNKNOWN bindings in a way that permits duplicate effects | RATIFIED design target; validation required | Retention/archive/restore review and edge-case rules |
| Effect classification | Registry classifies read-only, idempotent, non-idempotent, compensatable effects; retries only with explicit gateway/provider guarantee | PROPOSED | Tool catalog and per-effect retry rules |
| Dispatch | Durable intent + unique attempt committed before dispatch; dispatch only via guarded gateway; no adapter-local fallback | PROPOSED | Crash/response-loss test and bypass test |
| State machine | Distinguish dispatch accepted/started, executor outcome, confirmed failure, UNKNOWN, and independently reconciled outcomes; executor success is not proof of external effect | PROPOSED | Final transition graph, CAS/version rules |
| UNKNOWN | Never auto-retry side-effecting action on timeout/lease expiry; reconcile from trusted evidence or governed operator process | PROPOSED | Evidence sources, authority and operator workflow |
| Evidence | Evidence bound to invocation ID + candidate digest + executor/provider identity + provenance/time; verifier independent of caller | PROPOSED | Verifier contract, provider authority matrix and tamper tests |
| Receipt integrity | Append-only audit envelope with integrity metadata; verify threat model/mechanism before claiming integrity | RATIFIED baseline (integrity mechanism open) | Signing format, key custody, rotation and recovery |
| Approval | Approval bound to exact candidate digest, tenant/principal, scope, policy version and expiry; consumption/replay rules explicit | PROPOSED | Approval-service semantics and tests |
| Status access | Invocation ID is not a bearer secret; enforce explicit scoped access | PROPOSED implementation detail | Cross-tenant and cross-principal denial tests |
| Payload transport | Bounded inline payload or encrypted immutable reference; no raw secret values | PROPOSED implementation detail | Storage/provider selection, authorization and lifecycle |
| Transport | Authenticated service-to-service; audience/scope/environment validated; reject unsupported protocol versions | PROPOSED | Deployment topology, identity and endpoint contract |
| Storage | Atomic invocation/idempotency claim + initial event; append-only events; transitions via transactional CAS/state_version | PROPOSED | Schema review and PostgreSQL integration tests |
| DB roles | Runtime, verifier/reconciliation, policy admin, and migrator separation; runtime DDL denied; no policy authoring via runtime role | PROPOSED | Exact privilege matrix and role tests |
| Retention | 90-day detailed-event online and 365-day minimal tombstone design targets | RATIFIED design target; validation required | Legal/security/operations validation before implementation/enforcement |
| Operator resolution | UNKNOWN resolution via authoritative evidence or explicit governed operator workflow; no free-form outcome override | BLOCKED | Operator identity, approvals, evidence and audit contract |
| Deployment topology | Co-located executor vs isolated worker, network trust boundaries, queueing and availability model | BLOCKED | Architecture/topology review |
| Staging database | Dedicated isolated PostgreSQL/Supabase staging topology; synthetic-first; outbound deny-by-default; verify identity/isolation before access; CI ephemeral PG | RATIFIED baseline; access still blocked | Test target, ownership, credentials and isolation verification |
| Production | No production deployment, migrations, secrets, traffic or enablement in this work | DECIDED (scope boundary) | Separate explicit production authorization required |

## 2. Canonical digest proposal

Use a documented canonicalization profile/version (JCS/RFC 8785 is a candidate, subject to validation against NAEOS field types and implementation constraints) and SHA-256. The gateway is authoritative for normalization and digest generation.

Digest binding must cover at least:
- protocol and schema versions;
- canonical tenant and verified principal (issuer, subject, audience);
- tool/adapter registry identity and version;
- action, resource, environment and requested scope;
- normalized arguments and relevant context;
- capability/grant and approval references;
- canonicalization profile/version.

Avoid including secret values. Include only secret-reference identifiers plus required immutable/version binding. Define whether and how request expiry/nonce is bound.

## 3. Idempotency and lifecycle baseline

- A PostgreSQL unique constraint is the authoritative cross-process claim, not a preflight SELECT or in-process lock.
- Store candidate digest and canonicalization version beside the scoped key.
- Same scoped key and digest: return existing canonical invocation and current lifecycle.
- Same scoped key with different digest/version: typed conflict; preserve original binding.
- Invocation row and initial event commit atomically.
- State transitions use expected-state and state_version compare-and-set; event and transition commit together.
- Persist a stable dispatch attempt ID before crossing the side-effect boundary.
- Lease timeout or worker restart after dispatch can imply UNKNOWN; it does not authorize another dispatch.
- Provider-level idempotency can permit retry only if guarantee is documented, tested and bound to same candidate.

## 4. State vocabulary recommendation

Final names are subject to API/schema review. Semantics should remain distinct:

- INTENT_RECORDED: immutable invocation + idempotency binding committed.
- READY_TO_DISPATCH: final checks passed; dispatch not yet proven started.
- DISPATCHING: dispatch boundary crossed or cannot be distinguished from crossing.
- SUCCEEDED: executor reported success with receipt; does not itself prove external effect.
- FAILED_CONFIRMED: failure is authoritative and effect absence/failed outcome established under executor contract.
- CANCELLED_BEFORE_DISPATCH: cancellation proven before dispatch.
- UNKNOWN: effect cannot be determined safely.
- RECONCILING: reconciliation attempt in progress.
- RECONCILED_SUCCEEDED / RECONCILED_FAILED: independent evidence verifier established matching outcome.

A crash/timeout around dispatch must resolve to UNKNOWN unless authoritative evidence proves a safe alternative. Do not use EXECUTED as synonym for independently observed effect.

## 5. WP1 entry plan — isolated PostgreSQL proof

WP1 is test-only until its gates are approved. Implement against an ephemeral isolated PostgreSQL instance using synthetic actions and test identities only.

### Required artifacts
1. Schema/repository design reviewed against current migration conventions and existing action ledger.
2. Invocation and idempotency binding with DB uniqueness.
3. Atomic CreateIntent transaction: invocation + idempotency claim + initial event.
4. Immutable candidate digest/version binding.
5. Append-only lifecycle event table and state-version CAS transition.
6. Tenant/principal-scoped read/query.
7. Typed repository errors: not found, idempotency conflict, state conflict, unavailable, integrity error, unsupported version.
8. Privilege matrix: runtime least-privilege; event update/delete denied; policy/grant authoring denied; migrator separate.
9. Cross-process concurrency, commit-ambiguity, crash-recovery, restart and fault-injection tests.
10. Test evidence records exact source SHA, PostgreSQL version, test command, non-secret configuration, and results.

### WP1 acceptance gates
- Concurrent same-key/same-digest submissions result in one canonical invocation and one initial event.
- Same key/different digest or canonicalization version conflicts without mutating original binding.
- Different tenant/principal scopes do not collide.
- Invocation and initial event transaction rollback together on injected failure.
- Commit ambiguity recovers through scoped idempotency lookup; no blind second dispatch.
- Concurrent transitions: exactly one CAS winner and matching event.
- Expired dispatch worker lease never causes automatic re-dispatch of an ambiguous side effect.
- Runtime cannot UPDATE/DELETE append-only events or author policy/grants.
- Tenant-scoped query cannot reveal another tenant's records.
- Restart/reconnect preserves durable state/event ordering.
- Tamper, sequence gap, illegal transition, missing decision binding and unsupported canonicalization version fail closed.
- Tests use real isolated PostgreSQL; in-memory fakes do not satisfy durability/concurrency gates.

### Explicit WP1 prohibitions
- No production or staging schema migrations.
- No live credentials, provider dispatch, external side effects, or network-facing API.
- No modification of existing runtime gateway semantics.
- No claims of production readiness.

## 6. Remaining WP0 blockers

Implementation gate closure still requires explicit owners and decisions for:
- identity provider/workload credential, audience and rotation/attestation;
- trusted tenant mapping;
- canonicalization profile, field set and test vectors;
- payload reference storage, encryption, access and retention;
- receipt signing/integrity and key custody;
- approval lifecycle/consumption;
- tool effect-classification catalog and retry/compensation guarantees;
- provider evidence authority and reconciliation sources;
- operator resolution governance;
- database target/topology and least-privilege role matrix;
- retention, archival, restore and audit access policy.

The architecture baseline is ratified, but these implementation-specific details remain unresolved. WP1 may proceed as isolated test design; execution requires the verified ephemeral PostgreSQL target and the applicable scoped engineering gate. No staging/production work is authorized.


## 7. Ratification and execution boundary

**WP0-01 through WP0-12 baseline: RATIFIED by explicit project-owner confirmation on 2026-11-30**, as recorded in `docs/phase3/WP0-architecture-ratification-proposal.md`. The ratification establishes the architecture baseline, not operational authorization. WP0-10 retention values remain design targets pending stakeholder validation. WP0-11 requires test/staging environment verification before connection. No migrations, DB role/schema creation, credential provisioning, staging access, deployment, endpoint activation, external/provider/tool actions, or production activities are authorized by this document.

## 8. WP1 entry plan — isolated PostgreSQL proof

WP1 design may proceed. Execution requires a verified isolated CI PostgreSQL harness or isolated ephemeral test instance, synthetic-only actions, and outbound deny-by-default. No staging connection or migration is authorized by this plan.

Required: transactional invocation + idempotency claim + initial event; immutable digest/version binding; append-only events; CAS state transitions; tenant/principal-scoped reads; least-privilege tests; concurrency, rollback, commit-ambiguity, restart and crash-recovery fault tests; exact SHA/version/command/result evidence.

Acceptance gates: same scoped key/digest creates one canonical invocation; mismatched digest conflicts; tenant/principal scopes isolate; initial transaction rolls back atomically; CAS has one winner; ambiguous dispatch remains UNKNOWN and is never blindly retried; runtime event/policy/grant write restrictions enforced; tenant reads cannot leak; tamper/illegal state/version fail closed. In-memory mocks do not establish durability.
