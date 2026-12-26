# F-09A — Reconciliation Operator Authorization Contract

**Status:** implementation design / audit baseline  
**Disposition:** F-09 remains OPEN / NO-GO. This document does not authorize route activation, schema migration, shared-database access, merge, or deployment.

## Scope

F-09A establishes the trusted operator identity and authorization contract required before an execution reconciliation can be committed. It is deliberately separated from independent approval (F-09B) and the atomic PostgreSQL commit (F-09C).

The production reconciliation route must remain unmounted until all F-09 stages have passed their review gates.

## Verified implementation baseline

The current implementation on `feat/f01-production-profiled-identity` has these properties:

1. `ProductionRuntime.reconciliationHandler` validates the bearer token through the configured production identity validator, requires a canonical human principal with `user_subject` semantics and the `naeos:execution:reconcile` scope, verifies authoritative execution evidence, then calls `ExecutionReconciliationRepository.ReconcileExecution`.
2. The production router does not mount the reconciliation handler. Existing tests assert the route returns 404.
3. `PostgresLedgerRepository.ReconcileExecution` accepts `reconcilerID string`. It checks that the string is non-empty and writes it to `metadata.reconciler_id`; the repository itself cannot establish that this value is a currently authorized operator.
4. The SQL `naeos_control_plane.reconcile_execution(text,jsonb)` function validates the event envelope, original execution binding, evidence reference, outcome, ledger predecessor and terminal-state constraints. It appends the reconciliation event and advances the ledger head atomically.
5. That SQL function does not validate an operator grant or policy, persist an operator authorization decision, identify an independently authorized approver, or consume an approval.
6. The existing `grants` table and `Grant` model are agent-scoped (`agent_id`, policy, capability, status and expiry). Reusing an agent grant as a human operator grant would conflate principal classes and is not acceptable.
7. `Approval.Approver` is a string populated when an approval is created. `PostgresApprovalRepository.Transition` does not accept an authenticated actor and therefore cannot prove who approved the record.
8. `AuthorizationDecisionService.Authorize` authorizes the requested agent action through the agent grant/policy model. It is not an operator authorization service for `execution.reconcile`.

These findings are based on source inspection; no live database was queried.

## F-09A contract

### Trusted principal

- The operator principal must be obtained only from the configured trusted identity validator after cryptographic token validation and exact profile resolution.
- The application must retain the opaque `api.CanonicalPrincipal` value across the handler/service boundary. Do not reconstruct it from request JSON, headers other than the bearer credential, a caller-provided subject, or a free-form ID.
- The principal must be a valid human principal with `user_subject` semantics.
- The canonical binding identifier is an audit reference, not a substitute for revalidating the principal and current authority.
- Token scope is an early route filter only. It does not replace persisted grant and policy evaluation.

### Operator authority

The reconciliation action must be evaluated against a dedicated human/operator authority record, distinct from the existing agent `Grant`:

- principal binding (canonical identity binding);
- principal kind and trusted profile provenance sufficient to resolve the binding;
- capability exactly `execution.reconcile`;
- policy ID and immutable policy version;
- active/revoked state, creation time and expiry;
- tenant/organization binding where applicable under the ratified membership authority;
- grant ID and durable audit provenance.

The authorization request must bind the authority decision to the exact tuple:

`execution_id + requested_outcome + verified_evidence_digest`

A grant for a different execution, outcome, evidence digest, tenant, policy version, or principal must not authorize the operation.

The current persisted grant and active policy must be revalidated at the final database transaction boundary. A preflight check alone is insufficient because it can race with revocation or policy activation.

### Durable decision evidence

Before a reconciliation mutation is accepted, the system must persist an immutable authorization decision that identifies:

- canonical operator principal binding and human principal kind;
- operator grant ID;
- policy ID and version;
- capability `execution.reconcile`;
- execution ID, requested outcome and verified evidence digest;
- decision result, reason and server timestamp.

If durable decision evidence cannot be committed, reconciliation must fail closed.

## Explicit separation from F-09B and F-09C

F-09A does not implement or authorize:

- independent approver identity or approval lifecycle;
- self-approval prevention;
- action-bound approval digest or approval consumption;
- the final atomic transaction that consumes approval and appends the reconciliation event;
- route activation.

Those are separate gates. A successful F-09A operator decision alone must never enable reconciliation.

## Required F-09A tests

1. Missing operator grant is denied.
2. Revoked, inactive, expired, or stale-policy grant is denied.
3. Service and workload principals are denied even if they carry the reconciliation scope.
4. A human principal with only a token scope but no persisted grant is denied.
5. A grant for another principal, organization, execution, outcome, or evidence digest is denied.
6. Policy/grant revocation racing with commit is linearized so the operation either commits before revocation or observes revocation and is denied.
7. Authorization-ledger failure prevents the reconciliation mutation.
8. Request-supplied principal/grant/policy identifiers cannot override trusted identity or persisted authority.
9. Existing production route remains 404 and repository call count remains zero until all F-09 gates are ratified.

Tests must use isolated ephemeral PostgreSQL for transaction/concurrency behavior; no shared staging or production database is to be used for development tests.

## Implementation sequence

1. Add a dedicated operator-authority domain model and repository contract; do not overload agent `Grant`.
2. Resolve canonical human principal binding to the ratified membership authority without trusting caller-supplied identifiers.
3. Add a decision service for the exact action-bound tuple and durable decision evidence.
4. Add PostgreSQL integration tests for grant revocation/policy-version races and ledger failure.
5. Review the schema delta and least-privilege grants separately before authorizing any migration.
6. Hand off the resulting operator decision contract to F-09B (independent approver) and F-09C (atomic consume + event).

## Safety gates

- No database migration is applied by this work.
- No live/shared database is accessed by this work.
- No identity-provider credentials or trust profiles are changed.
- No reconciliation route is mounted or activated.
- No PR is merged and no deployment is performed.
- F-09 and overall production readiness remain OPEN / NO-GO until all evidence and explicit ratification gates pass.

## Source files inspected

- `internal/controlplane/production_auth.go`
- `internal/controlplane/production_runtime.go`
- `internal/controlplane/approval.go`
- `internal/controlplane/authorization_decision_service.go`
- `internal/controlplane/postgres_repositories.go`
- `internal/controlplane/postgres_ledger_repository.go`
- `supabase/migrations/20261111000100_production_control_plane.sql`
- `supabase/migrations/20261122000100_atomic_execution_reconciliation.sql`
- `internal/controlplane/production_reconciliation_http_test.go`
