# NAEOS Critical Boundary Audit — Reconciliation Operator Authority v0.1

**Audit ID:** NAEOS-CBA-RECONCILIATION-001  
**Status:** Static source audit; no runtime or database changes  
**Date:** 2026-12-20  
**Repository:** NAEOS-foundation/naeos  
**Baseline:** main at inspection time

## 1. Executive result

**F-04 is confirmed: the production reconciliation handler enforces a JWT scope and verifies supporting execution evidence, but the inspected route does not perform a separate persisted operator-authority decision or action-bound approval.**

This distinction is explicit in the repository's own design:
- P1.8 states that the caller must authenticate and authorize the reconciler before invoking Ledger.ReconcileExecution.
- The in-memory Ledger.ReconcileExecution comment says callers must authenticate and authorize the reconciler separately.
- The Postgres repository says reconcilerID must be supplied by an authenticated/authorized service boundary.

The production HTTP route currently treats possession of the naeos:execution:reconcile scope as sufficient route authorization, then passes claims.Sub as reconcilerID. It does not consult an operator grant/role repository, persisted authorization decision, or action-bound approval.

## 2. Evidence inspected

| Artifact | Relevant observation |
|---|---|
| internal/controlplane/production_auth.go | reconciliationHandler validates JWT, calls hasReconciliationScope, verifies execution evidence, then invokes ReconcileExecution with trimmed claims.Sub. |
| internal/controlplane/production_auth.go | hasReconciliationScope accepts the exact scope in either claims.Scope or claims.Scopes. No second operator-authority lookup occurs in the handler. |
| internal/controlplane/production_reconciliation_http_test.go | Tests prove missing scope is denied, valid scope reaches repository, evidence verifier output is used, and unknown request fields are rejected. The positive test uses only a JWT scope and a token subject as the operator identity. |
| internal/controlplane/repository.go | ExecutionReconciliationRepository accepts reconcilerID as a string supplied by the calling service boundary; the repository interface does not itself authenticate or authorize that identity. |
| internal/controlplane/postgres_ledger_repository.go | ReconcileExecution persists the supplied reconciler ID and verified evidence reference. Its comment requires the ID to be supplied by an authenticated/authorized service boundary. |
| supabase/migrations/20261122000100_atomic_execution_reconciliation.sql | SQL function validates event type, execution binding, evidence reference, reconciler ID, outcome and terminal-state concurrency. It does not establish the caller's operator identity or authorization. |
| docs/control-plane/p1-8-atomic-execution.md | Explicitly says caller must authenticate and authorize the reconciler before invoking Ledger.ReconcileExecution; identity and evidence reference are assertions, not cryptographic proof by themselves. |
| docs/architecture/NAEOS-IDENTITY-AND-AUTHORIZATION-ARCHITECTURE-V1.md | Records that reconciliation route lacks separate persisted operator-authority decision and profiled canonical-principal attribution. |

## 3. What is already enforced

The current route has meaningful protections:
1. Requires bearer token and successful JWKS token validation.
2. Requires the exact reconciliation scope.
3. Requires execution ID and a strictly decoded request body.
4. Allows only COMMITTED or NOT_COMMITTED outcomes.
5. Requires the configured authoritative evidence verifier to return a non-empty verified reference.
6. Persists the reconciliation through a repository/SQL function that checks execution binding, terminal state, single reconciliation and ledger serialization.

These protections should be preserved. The finding is not that reconciliation is unauthenticated in every sense or that evidence verification is absent. The gap is the missing independent operator-authority decision and canonical-principal attribution.

## 4. Missing authorization layer

A JWT scope is a token-carried permission claim. It can be an input to authorization, but the current implementation does not establish:
- a persisted operator identity/role or grant bound to issuer-qualified canonical principal;
- an explicit decision that this operator may reconcile this particular execution;
- an action-bound approval for the selected execution and terminal outcome;
- policy/version and approval provenance in the durable reconciliation event;
- a revocation/freshness check at the final reconciliation boundary.

The database function correctly enforces ledger integrity and execution binding. It should not be expected to infer whether the actor is an authorized human/operator or service principal from the supplied reconciler_id string.

## 5. Required minimal design

### 5.1 Principal identity

- First close the F-01 production profile-adapter wiring.
- Use the resulting issuer-qualified CanonicalPrincipal, including profile ID/version and principal kind.
- Reject unsupported principal kinds for operator reconciliation. Do not assume every service token subject represents a human operator.

### 5.2 Independent operator authorization

Before evidence verification and ledger mutation, require a repository-backed authorization service to evaluate:
- canonical operator principal;
- requested operation: execution reconciliation;
- execution ID and bound request/decision/action;
- requested terminal outcome;
- evidence reference/digest or verified evidence identity;
- current policy/grant version and expiry;
- required approval and approval consumption semantics.

The decision must be server-derived, persisted and fail-closed. Do not accept an operator ID, role, approval or decision supplied in the request body.

### 5.3 Durable attribution

The reconciliation event should preserve enough provenance to audit:
- issuer-qualified canonical principal identity;
- profile ID and version;
- principal kind and subject semantics;
- authorization decision ID and policy/version;
- approval ID where required;
- execution ID, outcome and verified evidence reference/digest;
- server timestamp and append-only ledger sequence.

Do not overload the current reconcilerID string with unrecorded semantics. Any ledger schema change needs a separate compatibility/migration review.

## 6. Required tests

1. Scope present but no persisted operator grant: deny; repository not called.
2. Valid service identity but unsupported principal kind: deny.
3. Operator grant exists but is expired/revoked: deny.
4. Operator grant does not cover the execution/action: deny.
5. Required approval missing, mismatched or already consumed: deny.
6. Approval and grant are bound to the exact execution and outcome.
7. Concurrent duplicate reconciliation remains rejected by the database.
8. Canonical-principal issuer/profile provenance reaches durable audit without trusting caller input.
9. Evidence verification failure or authorization uncertainty fails closed and does not append a reconciliation event.
10. Reconciliation authorization is revalidated at the final controllable boundary.

Existing HTTP tests cover scope/evidence/strict-body behavior, but not the missing operator grant/approval layer. They must be extended rather than replaced.

## 7. Change boundary

No runtime code, database schema, migration, credential, route configuration or production state was modified. No tests or CI workflows were executed in this audit. This document records static source and test-path evidence only.

## 8. Acceptance decision

**F-04 remains OPEN (P0).** Do not treat the reconciliation endpoint as operationally authorized merely because a valid JWT contains naeos:execution:reconcile. Close only after canonical identity, independent persisted operator authorization, action-bound approval, durable attribution, route-level negative tests and current-head CI evidence are in place.


## 9. Updated implementation audit — 26 December 2026

### Route containment

PR #1007 removes the reconciliation handler from `ProductionRuntime.ProductionHandler()`. A regression test verifies that the route returns 404 even when identity, evidence verifier, and repository dependencies are populated, and that the repository is not called. The lower-level handler remains available for direct contract tests only.

The lower-level reconciliation handler also now rejects a verified service or workload principal: it requires both `PrincipalKind=human` and `SubjectSemantics=user_subject`, in addition to the dedicated reconciliation scope. A regression test proves that a service principal carrying the scope is denied before the repository is called. This is only a principal-type guard; it does not establish a persisted operator grant, current policy/revocation state, an independent approver, or atomic approval consumption.

This closes the immediate exposure path and adds a fail-closed principal-kind guard; it does not close F-04/F-09 or authorize operational reconciliation.

### Additional source findings in the approval path

The current approval implementation has further gaps that must be resolved before route reactivation:

1. `Approval.Approver` is populated when a pending approval is created. It is not proven to be a canonical authenticated principal.
2. `PostgresApprovalRepository.Transition(..., "approved", ...)` changes status and timestamps but does not bind the approving actor to a verified principal or persist an authorization decision for that actor.
3. `AuthorizationDecisionService.Authorize` checks approval decision/agent/capability/policy/artifact/status/expiry bindings, but does not verify that the approver is a current authorized human principal distinct from the reconciler.
4. `reconcile_execution(p_execution_id, p_event)` validates the original execution-start binding, evidence reference, outcome, ledger head, and single terminal reconciliation. It does not check the reconciler's current grant/policy, verify a durable reconciliation authorization event, validate an authenticated approver, or consume an approval in the same transaction.
5. The current `ExecutionReconciliationRepository` accepts `reconcilerID` as a string. The database cannot infer authenticated identity or operator authority from that value.

### Required F-09 implementation contract

Before reactivation, the implementation must:

- Accept only an opaque canonical principal produced by the trusted profile validator; require a supported human/operator principal kind and preserve profile ID/version and subject semantics as audit provenance.
- Resolve a current persisted operator grant and active policy for `execution.reconcile`, bound to the exact execution, requested outcome, and verified evidence digest.
- Persist the authorization decision before the final mutation and revalidate policy/grant/revocation at the final database boundary.
- Require a separate action-bound approval for the exact reconciliation digest. The approval actor must be a distinct, currently authorized human principal with an `approval.approve` grant; a caller-supplied approver string is not authority.
- Record both the reconciliation authorization decision and approval authorization decision durably, with canonical principal/profile provenance.
- Consume the approved record and append the reconciliation event atomically in one PostgreSQL transaction, with a single-winner concurrency guarantee.
- Preserve provider observations and UNKNOWN history. Operator resolution must use a distinct event/metadata classification and must never be represented as provider evidence or manufacture a provider receipt.
- Test missing/revoked/expired grant, wrong principal kind, same-person approval, mismatched execution/outcome/evidence digest, stale policy, reused approval, concurrent consume, authorization ledger failure, and DB rollback.

### Current disposition

**F-04/F-09 remains OPEN / NO-GO for operational reconciliation.** Route containment is implemented in PR #1007; the operator approval and atomic consumption contract is not yet implemented or verified. No migration was applied, no database was accessed, and no reconciliation endpoint was re-enabled.
