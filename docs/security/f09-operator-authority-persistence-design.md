# F-09 operator entitlement and pre-audit persistence contract

Status: implementation design only. This document does not authorize applying a
migration, provisioning an entitlement, changing a database role/grant, wiring a
production route, or enabling reconciliation.

## Required ordering

The service uses two committed database transactions. It does not keep a
transaction open across the pre-audit and final mutation boundary.

1. Resolve the entitlement by ID and perform an early fail-closed validation
   against the already verified canonical human principal and exact
   tenant/execution/action/attempt binding.
2. Append the complete reconciliation intent to an append-only pre-audit store.
   The append call must return only after the transaction commits.
3. Start the final reconciliation transaction. Lock and revalidate the exact
   entitlement ID and version; check principal, permission, tenant, execution,
   action, attempt, validity window, and revocation state again.
4. Verify that the exact pre-audit intent is durably present and matches the
   final request.
5. Append the reconciliation event through the existing atomic
   `naeos_control_plane.reconcile_execution` ledger function, in the same
   transaction as the final entitlement and intent checks.
6. Commit. If any check fails, no reconciliation event is committed. The
   already committed pre-audit record remains as evidence of the attempted
   operation.

The service performs no provider calls, retries, redispatch, or execution
replay. The pre-audit and final mutation are separate commits by design: a
revocation between them leaves an immutable intent but blocks the mutation.

## Proposed persistence objects

### `naeos_control_plane.operator_entitlements`

Immutable, versioned entitlement rows. Each row binds:

- entitlement ID and version;
- tenant ID;
- issuer, audience, token profile ID and profile version;
- principal kind (must be `human`), subject ID, and client ID;
- exact permission;
- execution ID, action, and attempt ID;
- not-before and expiry timestamps;
- canonical entitlement JSON payload and creation timestamp.

An entitlement version is never updated in place. A changed grant is a new
version or a new entitlement ID. Runtime access is read through a narrowly
scoped function; the runtime role receives no direct INSERT, UPDATE, or DELETE.

### `naeos_control_plane.operator_entitlement_revocations`

Append-only revocation records keyed by entitlement ID and version. A
revocation writer must lock the parent entitlement row FOR UPDATE before
inserting the revocation. This serializes revocation against the final
reconciliation transaction, which holds the entitlement row FOR SHARE. Runtime
cannot insert, update, or delete revocation records.

### `naeos_control_plane.reconciliation_intents`

Append-only pre-audit records containing the complete validated
`ReconciliationIntent`: canonical principal binding, entitlement ID/version,
decision ID, tenant/execution/action/attempt, rationale, immutable evidence
reference and lowercase SHA-256 digest, correlation/causation IDs, intent ID,
and server timestamp.

Enforce uniqueness for intent ID and for the exact
tenant/execution/action/attempt tuple. Repeated requests must resolve to the
same exact intent or fail with a conflict; they must not overwrite or amend an
existing pre-audit record. No bearer token, provider credential, or secret is
stored.

## Database function boundary

All functions must be SECURITY DEFINER with a fixed safe search_path, fully
qualified object references, explicit owner, and EXECUTE revoked from PUBLIC,
anon, authenticated, and service_role.

- Read function: returns the exact entitlement version for the service's early
  check; no direct table privileges.
- Pre-audit append function: locks and validates the entitlement, checks no
  revocation exists, inserts one immutable intent, and returns its sequence
  only after the caller commits.
- Final reconciliation function: locks and revalidates the entitlement,
  verifies the committed pre-audit intent and exact binding, then invokes the
  existing atomic reconciliation function within the same transaction.
- Provision/revoke functions: separate administrative authority, not callable
  by the application runtime role. Their ownership, operator identity, and
  approval process require a separately approved provisioning/backfill design.

The final function must use database server time for expiry/revocation checks.
The entitlement row lock and revocation writer's conflicting lock establish a
single serialization order: either revocation commits first and reconciliation
is denied, or reconciliation holds the lock first and revocation follows it.

## Fail-closed and test requirements

- Missing, stale, malformed, ambiguous, revoked, or unavailable entitlement:
  no pre-audit append if detected before it; no final mutation if detected at
  the final boundary.
- Pre-audit insert/commit failure: final reconciliation function is never
  called.
- Pre-audit succeeds but final entitlement revalidation fails: intent remains
  append-only; no reconciliation event is committed.
- Missing or mismatched intent, decision, tenant, execution, action, attempt,
  principal, evidence digest, or entitlement version: no mutation.
- Concurrent revocation and reconciliation: exactly one serial order, with no
  stale-authority success.
- Concurrent/replayed reconciliation: at most one terminal reconciliation;
  identical post-commit retry may return the already committed exact event,
  while any changed assertion is a conflict.
- DENY/UNKNOWN and infrastructure failure: zero provider side effects. The
  service must not retry or redispatch.
- Integration tests use disposable ephemeral PostgreSQL with independent
  connections/processes. They must not use staging or production credentials.

## Current implementation boundary

`OperatorReconciliationService` now enforces the application-level ordering
through narrow interfaces and fail-closed result validation. The PostgreSQL
adapter, migration, provisioning/revocation administration path, and
production composition/route wiring are not implemented by this slice. This
design is a prerequisite for those later steps, not proof that persistence is
already active.
