# Control Plane Policy, Grant, and Approval Mutation Authorization Contract

**Status:** PROPOSED — NOT RATIFIED  
**Scope:** Design contract and verification requirements only  
**Related blocker:** PR #924 — runtime direct-DML denial probes  
**Related contracts:** PR #928 — administrative binding and reconciliation authority  
**Environment:** Disposable PostgreSQL for verification; no shared environment changes

## 1. Purpose and non-goals

The current production Control Plane migration grants the ordinary runtime role direct mutation privileges on four authorization-bearing relations:

- `policy_versions`: INSERT
- `active_policies`: INSERT and UPDATE
- `grants`: INSERT and UPDATE
- `approvals`: INSERT and UPDATE

The corresponding RLS policies permit those operations for `naeos_control_plane_runtime`. The six negative probes in PR #924 correctly expose this privilege-boundary failure.

This contract defines the authority and transaction requirements for replacing those direct writes. It is deliberately documentation-only. It does not authorize migrations, role creation, grants, credentials, application changes, staging access, or production deployment.

This contract is distinct from PR #928. PR #928 defines who may administer principal-agent bindings and who may reconcile executions. It does not define policy publication, grant lifecycle, or approval lifecycle. Those authority domains must remain separate unless a separately reviewed decision explicitly combines them.

## 2. Security invariants

1. Ordinary decision runtime is read-only for policy, grant, and approval state.
2. Authentication is not authorization. A valid JWT, agent binding, provider scope, caller-supplied actor field, or database session variable is not by itself permission to mutate these records.
3. The actor is derived from a verified, explicit token profile and represented canonically as `(issuer, principal_kind, subject, client_id)`. Never substitute client_id for subject or treat an empty client_id as a wildcard.
4. Authority is operation-specific and scope-bound. Policy administration, grant administration, approval decision, and system approval consumption are separate capabilities.
5. Authorization is checked by a trusted service boundary using persisted authority, not by caller-provided JSON. The target resource and exact proposed transition are included in the authorization decision.
6. The final write boundary revalidates state/version and enforces invariants transactionally. It cannot accept arbitrary table/column names or generic SQL payloads.
7. Mutation and durable audit event commit atomically. No success response is returned without both.
8. A denied or invalid request produces no domain-state mutation and no success audit event. Denial telemetry, if retained, is a separately defined append-only security event and must not be confused with a committed mutation receipt.
9. A timeout or connection loss after commit may have occurred is UNKNOWN. Resolve through authoritative idempotency/receipt lookup; never blindly retry.
10. No direct mutation path remains for the ordinary runtime role after migration.

## 3. Separate operation authorities

| Domain | Permitted operation | Authority capability | Actor / initiator |
|---|---|---|---|
| Policy | Publish immutable policy version | `naeos:policy:publish` | Authorized policy administrator |
| Policy | Activate/deactivate policy version | `naeos:policy:activate` | Authorized policy administrator |
| Grant | Issue scoped grant | `naeos:grant:issue` | Authorized grant administrator/service |
| Grant | Revoke grant | `naeos:grant:revoke` | Authorized grant administrator/service |
| Approval | Create pending approval request | `naeos:approval:request` | Trusted decision service, bound to canonical pending decision |
| Approval | Approve or reject request | `naeos:approval:decide` | Authorized approver, distinct from requesting agent/service where policy requires |
| Approval | Consume an approved request for one execution | `naeos:approval:consume` | Trusted execution-claim boundary only |

These capabilities must resolve to persisted, active authority records scoped to the applicable policy, agent, tenant/environment, or approval domain. Provider scopes can be an input to the decision but are not sufficient without the NAEOS authority mapping.

No capability above implies another. In particular:
- a policy administrator cannot issue grants unless separately authorized;
- a grant administrator cannot approve an execution;
- an agent binding does not confer administrative authority;
- a decision service may create a pending approval but cannot approve it;
- an approver cannot consume an approval for execution;
- ordinary runtime cannot invoke administrative mutation operations.

First-administrator bootstrap is a separate unresolved ceremony. No public endpoint, default admin, caller self-grant, or automatic promotion is permitted.

## 4. Canonical operation contracts

Every operation must have a typed request and a fixed database operation. Requests include a server-generated request ID, idempotency key, expected version/state where applicable, canonical target identity, reason/change reference, and a payload hash. The actor and authority receipt are generated by trusted services, never accepted as effective identity from the request body.

### 4.1 Policy publication

- Accept a new policy ID/version and canonical policy document.
- Validate schema, canonical serialization, policy ID/version monotonicity, and payload hash.
- Enforce immutable snapshots: a version is inserted once and cannot be updated or deleted.
- Reject duplicate version, stale/non-monotonic version, payload mismatch, and unauthorized policy scope.
- Append an audit event identifying the publisher, policy ID/version, payload hash, prior active version if relevant, reason, and authorization decision reference.

### 4.2 Policy activation

- Require policy ID, target version, expected current active version (including explicit expected-absent state), idempotency key, and reason.
- Verify the target immutable version exists.
- Use database-enforced compare-and-set / row locking so concurrent activation cannot overwrite a newer state.
- Activation and audit event commit in one transaction.
- A stale expected version returns conflict with no state/audit mutation.

### 4.3 Grant issuance

- Require canonical agent identity, policy ID/version, exact capability set, validity interval, scope/tenant/environment, reason, and idempotency key.
- Verify policy version is eligible and active at the authoritative commit point.
- Enforce capability subset and scope constraints from the policy and administrator authority.
- Enforce database uniqueness for any invariant such as one active grant per agent/scope; application-only prechecks are insufficient.
- Record issuer actor and authorization receipt. Do not accept an arbitrary grant payload as authority.

### 4.4 Grant revocation

- Require grant ID, expected version/status, reason, idempotency key, and canonical revoking actor.
- Revoke only an eligible active grant; repeated revocation is an idempotent replay only when the same idempotency key and canonical request match.
- Revalidate grant and authority at commit. Revocation must be visible to authorization reads at the documented commit/consistency boundary.
- Grant state and audit event commit atomically.

### 4.5 Approval request creation

- Only the trusted decision service may create a pending approval.
- Bind it to an existing canonical pending decision: decision ID, request ID, agent, capability, policy ID/version, artifact hash, requester identity, and expiry.
- Do not accept a caller-supplied approver or approved status.
- Enforce uniqueness/idempotency for a decision and approval request so retries cannot create ambiguous pending approvals.

### 4.6 Approval decision

- Only a separately authenticated approver with `naeos:approval:decide` authority may approve or reject.
- Require approval ID, expected status/version, decision (approve/reject), reason, idempotency key, and canonical approver identity.
- Reject self-approval when prohibited by the applicable policy; enforce separation of duties at the trusted authorization boundary.
- Validate expiry and artifact/decision binding at commit.
- A pending-to-approved/rejected transition and audit event commit atomically. Stale or replayed transitions cannot create a second event.

### 4.7 Approval consumption

- Only the trusted execution-claim boundary may consume an approved approval.
- Consumption is bound to the exact canonical decision and execution claim, and is single-use.
- Claiming the execution and consuming the approval must be atomic with the durable execution-start event or equivalent idempotent receipt.
- A caller cannot mark an approval consumed by direct DML or by invoking an administrative approval endpoint.

## 5. Trusted writer and database boundary

The preferred implementation is a separately authenticated trusted mutation service with a dedicated database role, distinct from ordinary decision runtime. The service authenticates the external actor, resolves operation-specific authority, canonicalizes the exact operation, and then invokes one narrowly scoped typed mutation function or equivalent transactional repository operation.

The database boundary enforces:
- fixed operation-specific entry points (no generic table/column mutation function);
- strict typed input validation and canonical payload hashing;
- CAS/version and state-transition rules;
- uniqueness, foreign-key, and concurrency invariants;
- one-time idempotency receipt storage;
- atomic domain mutation plus append-only audit event;
- no update/delete path for immutable policy snapshots or audit events.

The database function cannot infer the external human/service actor merely from a supplied text field. The trusted writer identity is established by the separately held database credential; the canonical external actor and authorization decision are assertions made by the trusted service. If independent database verification of those assertions is required, the implementation must specify and test a verifiable signed authorization receipt (issuer, audience, operation, target, payload hash, actor tuple, expiry, nonce) and its verifier. Until such a verifier exists, do not claim that PostgreSQL independently authenticates the external actor.

A `SECURITY DEFINER` function is not inherently safe. If selected, each function must:
- be owned by a dedicated NOLOGIN, NOINHERIT, non-superuser, non-creator, non-BYPASSRLS role;
- use a fixed safe `search_path` and schema-qualified objects;
- have explicit, minimal EXECUTE ACLs;
- expose no generic dynamic SQL or arbitrary JSON-to-table write path;
- be tested for owner privileges, RLS behavior, function ACLs, and role membership;
- be inaccessible to ordinary runtime unless the ordinary runtime's authority to call that exact operation is independently and non-forgeably constrained.

Do not grant ordinary runtime membership in the function-owner role. Do not use caller-settable GUCs, request headers, arbitrary session variables, or client-controlled claims as authenticated actor identity. RLS supplements grants; it does not replace least-privilege ACLs.

## 6. Audit and idempotency receipt

Each successful mutation has exactly one durable append-only audit event and a durable idempotency receipt committed in the same transaction. The event includes:
- event ID and monotonic sequence;
- operation type and schema version;
- canonical actor tuple and trusted writer identity;
- target resource and prior/resulting state/version;
- canonical request hash and idempotency key;
- reason/change reference;
- server timestamp and request correlation ID;
- authority decision/receipt reference;
- outcome and resulting resource version.

The idempotency key is scoped to actor + operation + target domain. Reuse with the same canonical request returns the original receipt; reuse with a different payload is rejected. Retention and uniqueness constraints are database-enforced.

Audit records are append-only. Ordinary runtime, trusted writer application roles, and administrative application roles cannot update/delete prior audit events. Audit retention, export, tamper evidence, and incident response must be specified before production.

## 7. Verification matrix

All tests run on fresh disposable PostgreSQL 17.6 (or the explicitly pinned project baseline) with distinct migration, ordinary-runtime, trusted-writer, and read-only verifier credentials. Never use shared staging or production as a test fixture.

| Area | Positive test | Negative test / required assertion |
|---|---|---|
| Runtime isolation | Runtime reads required policy/grant/approval views | All six PR #924 DML probes denied; DDL/role creation denied; zero domain/audit side effects |
| Policy publish | Authorized publisher inserts next immutable version | Missing/wrong scope, duplicate/stale version, malformed payload denied |
| Policy activate | Correct expected version activates target | stale CAS, missing target, unauthorized policy scope denied |
| Grant issue | Authorized grant within policy scope committed | invalid capability, inactive policy, duplicate active grant, expired admin denied |
| Grant revoke | Current active grant revoked | stale version, wrong scope, terminal replay with different request denied |
| Approval request | Trusted decision service creates one pending request | arbitrary caller, non-pending decision, mismatched artifact/agent/policy denied |
| Approval decision | Authorized distinct approver approves/rejects pending item | self-approval (where prohibited), expired item, wrong actor/scope, stale CAS denied |
| Approval consume | Exact approved item consumed once with execution claim | direct runtime DML, wrong decision, second consume, unauthorized caller denied |
| Audit atomicity | Each success has exactly one audit receipt | force audit insert failure; domain mutation must roll back |
| Idempotency | Exact replay returns original receipt | same key with changed payload rejected; no duplicate event |
| Concurrency | Concurrent valid CAS yields one winner | losing writer leaves no mutation or success event |
| UNKNOWN outcome | Authoritative receipt lookup resolves commit state | timeout after possible commit does not blindly retry |
| Function security | Only intended writer role can execute typed functions | runtime cannot execute admin functions; owner has no login/membership; unsafe search_path/ACL fails |
| Actor attribution | Canonical verified actor stored | caller-provided actor spoofing and missing authority denied |

Every negative case must assert both expected denial and zero state/audit side effects. A skipped test is BLOCKED, not PASS. A green unit test cannot substitute for PostgreSQL role/privilege tests.

## 8. Implementation sequence and release gates

1. Ratify this contract and identify accountable owners for policy administration, grant administration, approval authority, trusted writer operations, bootstrap, and audit retention.
2. Define exact token profiles, canonical actor tuple, persisted authority schema, scope model, and separation-of-duties rules.
3. Decide whether trusted writer is a separate service/database role or a cryptographically verifiable authorization-receipt design. Document its threat model and credential custody.
4. Implement typed operation interfaces and repositories without changing shared environments.
5. Add disposable PostgreSQL migrations and integration tests for positive operations and all six PR #924 denials.
6. Prove transaction atomicity, audit immutability, idempotency, CAS/concurrency, and UNKNOWN recovery.
7. Obtain independent security review and migration/rollback review.
8. Only then request explicit approval for a shared staging migration. Production requires a separate release decision, backup/restore proof, monitoring, incident procedures, and explicit production authorization.

Until these gates pass, policy publication/activation, grant lifecycle, and approval lifecycle remain unavailable through production runtime. PR #924 must remain a red security gate against the existing baseline until a reviewed implementation changes the baseline and all probes pass.

## 9. Open decisions — ratification required

- Named owners and approver eligibility for each operation domain.
- Human and service token profiles, principal-kind registry, issuer allowlist, and audience.
- Scope granularity (tenant, environment, policy, agent, capability) and whether delegation is permitted.
- Trusted writer topology, database credential isolation, and break-glass access.
- Whether approval request creation and execution consumption share a service or use separate identities.
- Idempotency retention and conflict semantics.
- Audit retention, export, tamper-evidence, and incident response.
- Policy rollback semantics and grant behavior when an active policy changes.
- Revocation visibility/consistency bound across runtime replicas.

No implementation should guess these decisions.

Implementation PRs must map every existing Go write call site to exactly one operation in this contract before any privilege is revoked. Any unmapped call site is a release blocker; do not preserve it through a generic writer function.
