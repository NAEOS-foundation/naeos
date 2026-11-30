# Phase 3 Implementation Plan — Staging-Only Action Ledger

**Status: PROPOSAL — architecture approval required before implementation**  
**Baseline:** `9e81b4bf48993774aa87bc41219608be8bac7dfd`  
**Scope:** Design sequencing and acceptance criteria only. No DDL, schema changes, role grants, service provisioning, deployment, endpoint activation, or external side effects are authorized by this document.

## Decision to preserve

Implement the action lifecycle as a narrowly scoped persistence and orchestration layer. Keep the governance policy evaluator as the only policy authority. Do not retrofit unrelated idempotency/outbox tables or alter existing runtime gateway semantics without compatibility tests.

## Work packages

### WP0 — Design sign-off and boundary review (BLOCKING)
Review ADR-001, Stage 2 separation, and action-ledger persistence contract as a single design packet. Approve canonical request digest fields and canonicalization version; identity/tenant source; decision reference verification; lifecycle enum/transition graph; dispatch ownership; reconciliation evidence authority; DB role matrix; retention/archival; and staging topology. Record decisions as ADR amendments. No schema/code changes before this gate.

### WP1 — Repository interface + pure lifecycle model (non-persistent)
After WP0 approval, introduce typed invocation, transition, idempotency scope, digest/version, decision binding, dispatch attempt, and receipt structures. Add a transition validator with exhaustive legal/illegal edge tests. Avoid exported APIs until package ownership/callers are reviewed. Unit tests must establish:
- scoped key = tenant + verified principal + opaque idempotency key;
- same key/same canonical digest is idempotent;
- same key/different digest is typed conflict;
- unsupported canonicalization/schema versions fail closed;
- terminal transitions cannot be overwritten;
- UNKNOWN cannot dispatch/retry absent reconciliation authority;
- credentials and raw secret arguments are never persisted.

### WP2 — Storage interface and PostgreSQL integration harness (STAGING ONLY)
Implement repository abstraction and isolated test harness using ephemeral PostgreSQL, not production/staging service credentials. Add migrations only after schema/role matrix approved. Required tests use multiple connections and processes, not Go mutexes:
- scoped unique-key races (same and different digest);
- transaction rollback when event append fails;
- state CAS concurrency, one winner;
- restart/reconnect durability;
- tenant-isolated reads;
- append-only runtime-role restrictions;
- schema constraints and integrity verification.
No external tool/provider dispatch in WP2.

### WP3 — Intent + authorization binding
Create intent atomically with initial lifecycle event and idempotency claim. Verify decision binding to tenant, principal, action, target/request digest, policy version, grant/approval reference, and expiry. Deny dispatch if decision lookup/validation or persistence is indeterminate. Test no tool-body invocation on all failures.

### WP4 — Dispatch coordinator, synthetic adapter only
Add a coordinator that revalidates the exact immutable intent at the last controllable boundary and dispatches only through the existing guarded runtime gateway and explicit adapter grant. The first adapter is synthetic and records side effects in an isolated test counter. Persist a dispatch attempt before calling the synthetic body. Never hold DB transactions across the body/network call. Fault-inject crash/timeout at every boundary. Ambiguous post-dispatch outcomes remain UNKNOWN and suppress retries.

### WP5 — Reconciliation
Implement reconciliation as separately authorized, evidence-bound append-only transitions. Test authoritative success/failure evidence, duplicate reconciliation, evidence digest tampering, tenant/principal authorization, and inconclusive results remaining UNKNOWN. Operator resolution must be explicit, audited, and never silently mutate prior events.

### WP6 — Staging readiness (explicit later authorization)
Only after WP0-WP5 tests and security gates pass, propose a staging-only deployment plan. Staging deployment itself requires a separate explicit approval and verified staging identity/credentials. Do not deploy by CI previews. Production is excluded.

## Acceptance gate (PASS/FAIL/BLOCKED, no soft PASS)

- [ ] WP0 design decisions approved and recorded
- [ ] Durable intent + idempotency binding atomic
- [ ] Scoped same-key/same-digest produces one canonical invocation
- [ ] Same-key/different-digest conflict leaves original immutable
- [ ] Independent processes/connections prove concurrency correctness
- [ ] Failed intent persistence yields zero dispatch
- [ ] Final authorization revalidation uses exact immutable digest
- [ ] Deny/approval-required/indeterminate/stale/revoked all zero side effects
- [ ] Crash before dispatch vs after dispatch ambiguity is correctly classified
- [ ] UNKNOWN cannot auto-retry; reconciliation is authoritative and append-only
- [ ] Runtime DB role cannot administer policies/grants or mutate event history
- [ ] Tenant isolation and secret redaction are integration-tested
- [ ] CI and security gates pass on exact PR head
- [ ] Staging deployment separately authorized and verified
- [ ] Production deployment or mutation remains out of scope

## Current evidence and blockers

The readiness audit in PR #902 is source-level and documents partial foundations plus gaps. Existing runtime replay protection, in-process serialization, fake restart tests, and opt-in control-plane PostgreSQL tests are not accepted as proof of the complete gateway action-ledger contract.

## Next action

Seek architecture review of WP0. Until design decisions are ratified, advance only documentation, test planning, and isolated non-persistent model work that cannot dispatch side effects or alter authority. No database changes or runtime dispatch are permitted.
