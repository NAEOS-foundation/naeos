# P0 Runtime Privilege Isolation — Authorization Boundary Design

**Status:** Design proposal; not an implementation authorization.  
**Baseline:** `main` after PR #960 merge (2026-12-11); PR #961 remains separate and unmerged.  
**Scope:** Policy publication/activation, grant lifecycle, approval issuance/decision, and runtime database privilege reduction.  
**Safety:** Documentation only. No database grants, RLS policies, credentials, staging, or production resources were changed.

## 1. Maintainer decision

Do not revoke runtime DML on `policy_versions`, `active_policies`, `grants`, or `approvals` until replacement operations and their negative tests exist.

The current source-level gap is confirmed: runtime has direct write privileges on active policy, grant, and approval state; broad RLS policies on those relations use permissive predicates. Repository-level checks are not a database authorization boundary when the same database principal can issue SQL directly.

PR #961 narrows execution-claim/approval-consumption and ledger append paths. It does not close policy administration, grant administration, approval issuance/decision, or trusted-approver identity. Keep those scopes separate.

## 2. Trust and authority model

| Principal / component | Authority | Explicitly prohibited |
|---|---|---|
| External identity issuer | Authenticate human/operator identity and issue signed identity tokens | Decide NAEOS policy or execute business actions |
| Trusted identity adapter | Validate issuer, signature, audience, expiry, subject and authentication context; map issuer+subject to stable principal ID | Accept actor/approver IDs supplied by request body as identity proof |
| Policy administrator | Publish immutable policy versions and activate a version through narrow audited operations | Grant itself runtime capabilities or bypass policy checks |
| Grant administrator | Create/revoke grants within an authorized administrative scope | Self-escalate, create grants outside scope, or bypass policy |
| Approval authority | Approve/reject a specific immutable approval binding | Approve an action initiated by the same principal where separation is required |
| Runtime | Read policy/grant state and request narrowly scoped operations | Directly mutate policy/grant/approval tables, impersonate an approver, perform DDL or assume function-owner role |
| Database function owner | Execute narrowly scoped SECURITY DEFINER operations with fixed search_path and minimum table privileges | LOGIN, membership by runtime, superuser, BYPASSRLS, general-purpose CRUD |
| Migrator | Apply reviewed migrations through controlled credentials | Serve application traffic or be reused as runtime identity |

**Identity rule:** conform to the ratified NAEOS Identity and Authorization Architecture v1. The canonical principal key is `(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`, with exact configured issuer/audience/profile semantics and opaque, case-sensitive subject/client identifiers. Map this key to a stable internal principal ID. Do not collapse identity to `(issuer, subject)` or infer principal kind/client ID. Display names, email strings, request fields, and agent IDs are not authentication evidence.

**No caller-asserted identity:** a body field such as `actor_id`, `approver_id`, `operator`, or `approved_by` must never establish identity. The adapter derives identity from a validated credential.

**No trust in a plain database session variable:** `SET LOCAL app.actor_id = ...` or equivalent GUC is context propagation only, not proof of identity. A runtime SQL principal able to execute arbitrary statements can generally set caller-controlled session variables. Do not use a plain GUC as the sole database authorization boundary.

## 3. Proposed authorization flow

1. The request presents a credential from a configured trusted issuer.
2. The identity adapter validates signature, issuer, audience, expiry/not-before, subject, and required authentication context. Unknown issuer, invalid signature, missing subject, expired token, or unsupported algorithm fails closed.
3. The adapter maps `(issuer, subject)` to an active principal record and resolves scoped roles/permissions from authoritative membership data. Token claims alone must not silently create administrative membership.
4. The service evaluates the requested operation against explicit policy: principal, action, resource, environment, scope, and separation-of-duties constraints.
5. The authorization decision is bound to a canonical request digest and a short expiry. The operation carries a verifiable assertion from a trusted authorization component; raw caller-supplied principal strings are rejected.
6. A narrow database function revalidates the assertion/binding and enforces state invariants inside the transaction. The function records actor principal, action, target, policy/version, assertion/key identifier, request digest, decision, and timestamp in durable audit evidence.
7. Runtime executes only the returned authorized operation. Observation records the actual result separately from the authorization decision.

**Important implementation gate:** the signed assertion verifier and key custody must be outside the arbitrary SQL control of the runtime principal. A shared secret stored in the runtime process or a caller-controlled GUC does not provide hostile-runtime containment. Select the concrete cryptographic verification mechanism only after confirming supported PostgreSQL extensions, key rotation, revocation, and operational ownership.

## 4. Database operation boundaries

| Domain | Existing repository behavior / invariant | Target database boundary |
|---|---|---|
| Policy version | `PutVersion`: immutable snapshot insert, active-pointer read/lock, monotonic version, per-policy serialization | Narrow `publish_policy_version` / `activate_policy_version` operation(s); preserve immutable snapshot equality, monotonic version and serialized activation |
| Grant create | `Create`: advisory lock + check-then-insert by agent | Narrow `create_grant`; enforce uniqueness at database level where compatible; bind administrator scope and audit actor |
| Grant revoke | `Revoke`: row lock and active-state transition | Narrow `revoke_grant`; preserve serialization against execution claim and emit durable audit evidence |
| Approval issue | `Create`: pending row with decision, agent, capability, policy/version, artifact hash, approver and expiry metadata | Narrow `issue_approval`; bind exact immutable request and intended approver principal; requester cannot choose an arbitrary approver |
| Approval decision | `Transition`: conditional state transition / expiry guard; repository SQL alone does not prove actor is authorized approver | Narrow `decide_approval`; derive approver from verified assertion; require approver != initiating actor where policy requires; enforce pending/expiry/CAS/replay semantics |
| Approval consumption | PR #961 atomic claim function | Keep consumption inseparable from execution claim; no independent runtime consume path |
| Ledger | Controlled append and read functions | Preserve append-only chain, function owner, fixed search_path, ACL assertions and rollback semantics |

The database functions must not become generic CRUD wrappers. Each function should accept a narrow typed operation, validate its complete binding, enforce permitted state transitions, and append the corresponding audit event in the same transaction where feasible.

## 5. Required audit event contract

For every administrative mutation, record at minimum:

- stable actor principal ID and issuer reference (not raw bearer token);
- action and target resource;
- before/after state digests or immutable version references;
- policy ID/version and authorization decision reference;
- request/correlation ID and canonical request digest;
- timestamp and outcome;
- assertion key ID / verifier version (never the assertion secret);
- for approval decisions: initiating actor, designated approver, approval ID, decision, expiry, and artifact digest.

Audit events must distinguish proposal, authorization decision, state mutation, and observed outcome. Failed authorization attempts should be observable without leaking credentials or sensitive token contents.

## 6. Threat model and negative verification matrix

| Test | Probe | Required result |
|---|---|---|
| Identity forgery | Supply `actor_id` / `approver_id` in body without valid assertion | Reject; no state change |
| Invalid identity | Wrong issuer/audience/signature, expired token, unsupported algorithm, missing subject | Fail closed |
| Role escalation | Runtime asks to create policy/grant or alter membership outside scope | Reject; no state change |
| Direct DML | Runtime INSERT/UPDATE/DELETE on protected policy/grant/approval relations | Permission denied; row counts and state digests unchanged |
| Self-grant | Principal attempts to grant itself or expand own authority | Reject |
| Self-approval | Initiating principal attempts to approve its own protected action | Reject where separation applies |
| Wrong approver | A different but unauthorized principal decides approval | Reject |
| Approval replay | Reuse an already decided/consumed/expired approval | Reject; exactly one winner |
| Binding substitution | Change artifact digest, capability, policy/version, agent, decision, or target after approval | Reject |
| Concurrent transitions | Race approval decision, grant revoke, policy activation, and execution claim | Serializable invariant; no partial state |
| Rollback | Force failure after state update but before audit append | Entire transaction rolls back |
| Runtime impersonation | Set custom GUC / session variable or pass a forged principal string | Does not satisfy identity verification |
| Function bypass | Runtime invokes internal low-level function or assumes function-owner role | Permission denied |
| Key lifecycle | Rotate/revoke assertion verification key; replay old assertion | Old/revoked assertion rejected after defined overlap window |
| Runtime DDL | CREATE/ALTER/DROP, CREATE ROLE, SET ROLE to privileged principal | Permission denied |

Every denied operation must assert no side effect by comparing protected row state, audit sequence/head, and relevant event count/hash before and after.

## 7. Disposable PostgreSQL test topology

Use three distinct identities in CI:

- **Admin/migrator fixture:** creates disposable database, roles, schemas and applies migrations; catalog assertions and cleanup only.
- **Runtime login:** inherits only the runtime group; runs repository lifecycle and negative probes. Must not inherit admin, function-owner, migrator, or API roles.
- **Function owner:** NOLOGIN, NOINHERIT, NOBYPASSRLS; owns only approved SECURITY DEFINER functions and has minimum table/column privileges.

The integration workflow must fail closed unless the database target is explicitly disposable (CI service hostname/database marker), and must never accept staging/production URLs. Test both clean migration and upgrade path. Keep credentials ephemeral and separate.

## 8. Implementation sequence and acceptance gates

### WP1 — Source and identity call-site audit
- Trace every constructor and service/HTTP call site for policy, grant and approval mutations.
- Record exact principal propagation, authorization check, scope, and repository method.
- Confirm whether any endpoint is reachable without trusted identity validation.
- Produce a complete method-to-query matrix and mark unknown paths BLOCKED.

### WP2 — Identity contract
- Select trusted issuer(s), audience, subject mapping, principal lifecycle, admin membership source, and revocation behavior.
- Specify signed assertion claims, canonicalization, expiry, replay protection, key rotation, and verifier trust boundary.
- Prove the runtime process cannot mint or alter an assertion accepted by the database boundary.
- Do not use email/display name as stable identity.

### WP3 — Narrow database operations
- Implement policy publish/activate, grant create/revoke, approval issue/decision functions only after WP1/WP2 contracts are approved.
- Pin SECURITY DEFINER ownership, fixed search_path, explicit ACLs, minimum privileges, and catalog assertions.
- Preserve existing advisory/row-lock and CAS invariants or replace them with stronger database constraints.
- Keep execution approval consumption inside PR #961's atomic claim path.

### WP4 — Privilege reduction
- Add positive repository workflow tests through replacement functions.
- Add direct-DML/DDL, impersonation, self-grant, self-approval, replay, rollback and concurrency negative tests.
- Revoke direct runtime DML incrementally only after every replacement path passes.
- Remove broad `FOR ALL USING (TRUE)` policies where no longer required; do not mistake RLS enablement for authorization.

### WP5 — Release evidence
- Fresh CI on exact head SHA, DCO/sign-off, independent security review, migration replay, upgrade/rollback and catalog assertions.
- No shared staging/production database changes until a separate explicit release authorization.
- Record migration checksum, commit SHA, workflow run IDs, test outcomes, and rollback evidence.

## 9. Current status and explicit non-claims

| Work item | Status |
|---|---|
| Source-confirmed broad runtime write surface | CONFIRMED in existing migration/source audit |
| PR #961 atomic execution claim boundary | Implemented in its branch; not merged |
| Policy/grant/approval administrative call-site audit | INCOMPLETE |
| Trusted approver identity and principal propagation | UNRESOLVED |
| Signed assertion mechanism / key custody | DESIGN GATE |
| Narrow policy/grant/approval database APIs | NOT IMPLEMENTED |
| Runtime direct DML revocation | NOT IMPLEMENTED |
| Disposable PostgreSQL identity split and full negative matrix | NOT YET PROVEN |
| Staging/production changes | NOT PERFORMED; NOT AUTHORIZED |

**Maintainer disposition:** P0 remains OPEN / BLOCKED. This document is a design baseline, not proof of implementation or runtime security. Do not merge implementation or reduce database privileges until all applicable acceptance gates have evidence.


## 10. Conformance with ratified NAEOS identity architecture

This design is subordinate to `docs/architecture/NAEOS-IDENTITY-AND-AUTHORIZATION-ARCHITECTURE-V1.md` (RATIFIED 2026-12-05). It does not create a competing token protocol or select an issuer, algorithm, KMS/HSM vendor, or new credential.

- Use standard JWTs and explicit, versioned issuer/audience trust profiles. Do not invent a token format or cryptographic primitive.
- Human authentication remains delegated to a reviewed OIDC provider in v1. Supabase may remain the provider only after its actual issuer, audience, subject stability, JWKS, algorithm, and claim contract are verified.
- Use the ratified canonical principal key: `(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`. Preserve the existing binding schema until a separately reviewed migration defines collision analysis, mapping, rollback, and disposable PostgreSQL tests.
- Treat the existing JWKS validator and profiled-token primitives as building blocks, not as proof that canonical principal resolution is already wired into ProductionRuntime. The architecture records that gap.
- JWT scopes/roles are not sufficient NAEOS authority. Resolve privileged operator membership from authoritative NAEOS state and revalidate authorization at the final mutation boundary.
- Do not put private signing keys in application configuration, source code, container images, or tokens. Key custody and any issuer operation remain separately gated.
- The signed administrative assertion described in this document is a design requirement only. Its concrete format/verifier must use established standards and reviewed libraries, and must be reconciled with the ratified token-profile model before implementation. No custom signing scheme is authorized here.

**Related baseline:** `docs/architecture/REMOTE-EXECUTION-WP1D-SOURCE-AUDIT-GAP-REGISTER.md` remains the source-of-truth record for the known runtime DML gaps and current verification blockers. This document adds the administrative identity/authorization boundary; it does not replace that register or claim the source call-site audit is complete.
