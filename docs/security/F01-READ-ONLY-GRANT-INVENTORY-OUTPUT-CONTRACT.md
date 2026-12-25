# F-01 Read-only Grant Inventory — Output Contract

**Status:** Draft for owner ratification; not approved for execution against any shared database.  
**SQL:** `F01-READ-ONLY-GRANT-INVENTORY.sql`  
**Source baseline:** `main` at `a0f2bd0574569bebc8f1a6cc61133d0e135098f3`  
**Scope:** Read-only aggregates over the existing Control Plane grants, approvals, policy versions, and ledger events.

## Safety boundary

- Execute only against an isolated disposable PostgreSQL database populated with synthetic fixtures, or an explicitly approved isolated snapshot in a later phase.
- Never use production or shared staging connection strings.
- Use a dedicated SELECT-only inventory principal. Do not use runtime, service-role, owner, or superuser credentials.
- The SQL opens a read-only transaction and applies statement, lock, and idle-transaction timeouts. It performs no DDL, DML, temp-table creation, extension installation, or role changes.
- It returns aggregate values and policy identifiers/versions only. It does not return raw `agent_id`, grant payloads, approval actors, artifact hashes, tokens, or other personal data.
- If the relation-presence guard returns any false value, stop. Do not adapt the script by guessing at schema names.
- Inventory observations are not canonical identity mappings. A legacy `agent_id` cannot establish issuer, subject, principal kind, organization, or workspace.

## Result-set contract

| Sequence | Purpose | Expected columns |
|---|---|---|
| 0 | Required relation presence | `grants_relation_present`, `approvals_relation_present`, `policy_versions_relation_present`, `ledger_events_relation_present` |
| 1 | Grant lifecycle and stale-active counts | `status`, `row_count`, `active_but_expired_by_time`, `rows_with_revoked_at`, `invalid_policy_reference_fields` |
| 2 | Policy/version distribution and missing snapshots | `policy_id`, `policy_version`, `grant_count`, `missing_policy_snapshot_count` |
| 3a | Grant key cardinality | `grant_rows`, `distinct_agent_ids`, `duplicate_row_excess`, `blank_agent_ids` |
| 3b | Duplicate key group counts | `duplicated_agent_id_groups`, `rows_in_excess_of_one_per_agent` |
| 4 | Indexed columns vs JSON payload | `total_grants`, `non_object_payloads`, missing payload-field counters, and per-field mismatch counters |
| 5 | Approval lifecycle, expiry, policy and required-field checks | `status`, `approval_count`, `pending_but_expired_by_time`, `approved_but_expired_by_time`, `missing_policy_snapshot_count`, `missing_required_identity_or_link_fields` |
| 6 | Approval decision/agent consistency against ledger events | `approvals_with_matching_decision_and_agent_event`, `approvals_without_matching_event`, `approvals_with_conflicting_agent_events` |
| 7a | Ledger event type distribution | `event_type`, `event_count`, `blank_agent_id_count`, `first_event_at`, `last_event_at` |
| 7b | Ledger aggregate/hash-shape checks | `ledger_event_count`, `distinct_event_ids`, `blank_agent_id_count`, `malformed_event_hash_count` |

## Interpretation constraints

1. `active_but_expired_by_time` and approval expiry counters are derived from the current timestamp; they do not update stored lifecycle status.
2. Duplicate `agent_id` counts are inventory signals. They must not be interpreted as identity collisions or resolved by choosing one row.
3. A missing policy snapshot or payload/index mismatch is a quarantine signal requiring investigation, not an automatic repair instruction.
4. Approval-to-ledger mismatch is only a review signal. A decision may have multiple event types and the query does not claim to reconstruct the complete decision lifecycle.
5. The ledger hash check validates only the stored hash's textual shape; it does not recompute or verify the event hash chain.
6. The output does not identify which legacy values map to a trusted principal. Any mapping requires independent authoritative issuer/subject/principal-kind evidence, profile ID/version, provenance, and separately verified tenant membership.
7. This inventory does not authorize grant creation, grant updates, approval migration, ledger mutation, schema changes, runtime activation, or production cutover.

## Validation evidence

- The SQL's relation names and column references were statically checked against the initial Control Plane migration at the source baseline.
- Runtime validation was performed in two newly created, isolated Neon PostgreSQL 17 projects with synthetic-only tables and fixtures. Neither project was cloned from an NAEOS database; both were deleted after testing.
- All inventory query shapes/result groups were executed under a transaction using a dedicated `NOLOGIN` role with schema `USAGE` and table `SELECT` only. The relation-presence guard passed and the aggregate outputs matched the synthetic fixture conditions.
- A write attempt under the inventory role was rejected with PostgreSQL SQLSTATE `42501`; post-test fixture counts remained unchanged (4 grants, 2 approvals, 2 ledger events).
- Exercised fixture cases: active, expired-by-time, revoked, inactive, duplicate agent IDs, grant payload ID/status mismatch, expired pending and approved approvals, and matching/missing/conflicting approval-to-ledger links.
- The second synthetic fixture specifically exercised a missing policy snapshot and malformed ledger hash; the inventory reported one missing policy snapshot and one malformed hash. A non-object grant payload was not exercised because the source migration constrains grant payloads to JSON objects; the defensive check remains for schema drift.
- No NAEOS staging or production database was queried. No real grant mapping or provisioning was performed.

## Acceptance gates before broader use

- [x] SQL query shapes and all result groups executed against a fresh ephemeral PostgreSQL instance.
- [x] Synthetic coverage for missing policy snapshots and malformed ledger hash values passed; non-object payload coverage remains schema-drift-only because the source migration constrains the payload type.
- [x] A read-only transaction test proved attempted writes are rejected and fixture row counts remain unchanged.
- [x] A dedicated SELECT-only inventory role was used; runtime and admin credentials were not used for inventory queries.
- [x] Output was reviewed for absence of raw identifiers and sensitive payload values.
- [ ] Owner ratifies the final SQL and output contract before any isolated snapshot inventory.
