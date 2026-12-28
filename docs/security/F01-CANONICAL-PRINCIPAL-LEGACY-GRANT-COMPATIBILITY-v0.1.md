# F-01 Canonical Principal and Legacy Grant Compatibility Plan v0.1

**Status:** DESIGN PROPOSAL — NOT RATIFIED; NO MIGRATION OR PROVISIONING AUTHORIZED  
**Related:** NAEOS Identity and Authorization Architecture v1; PR #1007; PR #1009  
**Scope:** Compatibility between the new canonical principal key and existing Control Plane grant, approval, and ledger records.

## 1. Decision boundary

The production Control Plane currently persists grant, approval, and ledger attribution through the text `agent_id` field. PR #1007 changes the authenticated principal representation to the ratified six-part canonical principal key:

`(issuer, audience, token_profile_id, principal_kind, subject_id, client_id)`

The key is represented by the versioned `naeos-principal:v2:` opaque binding ID. The selected token profile version remains verified authentication context and audit provenance, not a seventh principal-key component.

A legacy `agent_id` is an opaque historical application identifier. It does not prove issuer, audience, profile, principal kind, subject, client ID, organization, workspace, or membership. No migration may derive those values from the legacy string or from a JWT `sub` alone.

This document is a compatibility design only. It does not approve SQL, schema changes, mapping, grant issuance, shared database access, migration, deployment, or cutover.

## 2. Current source-backed constraints

- `naeos_control_plane.grants.agent_id` is text and is indexed, but the source migration does not declare it unique.
- `PostgresGrantRepository.Create` serializes a check-then-insert by `agent_id`; `GetByAgent` performs an exact equality lookup.
- The repository stores a canonical grant JSON payload alongside indexed lifecycle fields.
- `approvals.agent_id` and `ledger_events.agent_id` are also text attribution fields.
- The ledger event stream is append-only. Existing event identity and attribution must not be rewritten to make historical data appear to have used a new identity format.
- PR #1009 contains a read-only aggregate inventory proposal. Its SQL/output contract remains subject to explicit R-01/R-02 owner ratification; a real isolated snapshot requires separate R-03/R-04 approval.

## 3. Required migration strategy

### Phase A — preserve fail-closed behavior

1. New authenticated requests use only the canonical v2 binding ID.
2. Do not fall back from a missing canonical grant to a bare `sub`, legacy `agent_id`, email, client ID, or caller-supplied alias.
3. A missing canonical grant returns deny/not-found; repository uncertainty returns indeterminate. Neither path creates or upgrades a grant.
4. Do not enable an active token profile until its issuer/audience/JWKS/algorithm/subject/client semantics are verified and ratified.
5. Membership authority remains a separate check. A principal binding does not prove organization/workspace membership or grant tenant capabilities.

### Phase B — inventory and quarantine

1. Ratify PR #1009 SQL and output contract (R-01/R-02).
2. Separately approve a disposable isolated snapshot and execution (R-03/R-04); never use production or shared staging.
3. Run with a dedicated SELECT-only inventory role and retain the exact snapshot identifier, source commit, query digest, operator, timestamp, and result digest.
4. Quarantine blank identifiers, duplicate legacy agent IDs, duplicate/conflicting grant rows, expired/revoked/inactive grants, missing policy snapshots, payload/index mismatches, malformed ledger metadata, and approval/ledger inconsistencies.
5. Inventory aggregates are triage signals only. They do not establish principal identity or authorize automated mapping.

### Phase C — explicit identity mapping proposal

If a later migration requires continuity for a specific legacy grant, use a separately reviewed additive mapping relation rather than rewriting historical ledger events or guessing from strings. The proposed mapping record must contain:

- all six canonical principal-key components and the computed v2 binding ID;
- the exact legacy `agent_id` being mapped;
- selected profile ID/version and trusted issuer configuration reference;
- independent identity evidence reference establishing the issuer-qualified subject and client-ID semantics;
- authoritative tenant-membership evidence reference and tenant scope;
- source grant ID and policy ID/version;
- mapping state (`proposed`, `verified`, `approved`, `rejected`, `revoked`);
- proposer, independent verifier, separate approver, timestamps, and immutable reason;
- migration batch ID, source snapshot/result digest, and rollback reference.

Required uniqueness: one canonical binding maps to at most one legacy identity, and one legacy identity maps to at most one canonical binding. Any duplicate, conflicting, missing, stale, or non-authoritative evidence blocks that mapping. A database uniqueness constraint and transactional insert must enforce the single mapping; application-only checks are insufficient.

The mapping relation must not itself grant capabilities. Authorization must still resolve current membership, current grant status, policy, expiry, revocation, and any action-bound approval at the final decision boundary.

### Phase D — grant and approval treatment

- Do not rewrite immutable ledger events or historical approval actors.
- Do not silently change an old approval's `agent_id`, approver, decision, or artifact binding.
- Pending approvals tied to a legacy identity must be expired/rejected and reissued under a new canonical decision after separate authorization; they are not transferable by default.
- Active grants may be migrated only after the mapping is independently verified and approved, the source grant/policy is still valid, duplicate inventory is clean, and a reversible migration has passed disposable PostgreSQL tests.
- Prefer creating a new canonical grant with explicit provenance and revoking the legacy grant in one transaction, with idempotency and an append-only migration event. If the current schema cannot represent that atomically, add a reviewed schema/API contract before attempting the migration.
- Never auto-grant early access because a participant has Genesis points or eligibility status.

### Phase E — rollout and rollback

1. Produce a dry-run mapping report with counts and opaque batch references; do not expose raw identity values in general reports.
2. Require two-person verification/approval for every mapping batch and a separate owner decision for any privileged grant.
3. Apply only to a disposable isolated PostgreSQL snapshot first.
4. Test transaction rollback, concurrent migration attempts, duplicate mappings, stale policy/grant, revoked principal, expired approval, and recovery after ambiguous commit.
5. Preserve source grant and ledger evidence; retain a complete mapping/adjustment audit trail.
6. Staging execution and production cutover require their own explicit approvals, credentials, backup/restore proof, role checks, and deployment gates.

## 4. Required negative tests

- No canonical mapping: deny; do not fall back to legacy `sub`.
- Same legacy ID proposed for two canonical principals: reject both as ambiguous.
- Same canonical principal proposed for two legacy IDs: reject unless a separately ratified model explicitly supports it.
- Issuer, audience, profile, principal kind, subject, or client ID differs: mapping mismatch.
- Profile version retired/disabled: authentication fails before mapping lookup; do not infer a replacement.
- Missing tenant membership, stale/revoked membership, or workspace mismatch: deny.
- Grant revoked/expired/inactive or policy snapshot missing: deny/indeterminate as appropriate.
- Pending/consumed/expired/mismatched approval: deny.
- Historical ledger events remain byte-for-byte unchanged.
- Duplicate or concurrent migration batch cannot create a second mapping or grant.
- Ambiguous transaction acknowledgement is resolved by the same batch/idempotency identity; never rerun blindly.

## 5. Acceptance gates

This compatibility plan is not complete until:

- PR #1009 R-01/R-02 are explicitly ratified and R-03/R-04 separately approved before any real snapshot work.
- The exact legacy schema and grant lifecycle are verified against an authorized isolated snapshot.
- A concrete mapping schema, repository contract, migration, rollback plan, and test fixtures are reviewed in a separate PR.
- Every mapped principal has authoritative identity and membership evidence; no inferred mapping is accepted.
- PostgreSQL integration tests prove uniqueness, idempotency, concurrency, rollback, and immutable historical ledger behavior.
- F-09 operator authority and INV-04 execution-path controls remain separately closed before production use.

**Current disposition:** NO-GO for any real mapping, grant provisioning, migration, or cutover. The canonical identity implementation may be reviewed independently while the embedded profile registry remains empty and the runtime remains fail-closed.
