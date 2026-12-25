-- NAEOS F-01 legacy grant inventory
-- SPDX-License-Identifier: Apache-2.0
--
-- DESIGN ARTIFACT ONLY. Review before execution.
-- Intended target: isolated, disposable staging snapshot or ephemeral PostgreSQL.
-- NEVER point this script at production or shared staging.
-- This script is read-only: no DDL, DML, temp objects, extension, or role changes.
-- Run with a dedicated inventory principal that has SELECT only on the required
-- naeos_control_plane relations. Do not use a service_role or runtime credential.
--
-- Output contains aggregate counts and keyed pseudonyms only. It intentionally
-- omits raw agent_id, grant payloads, approval actors, artifact hashes, and tokens.
-- Supply a per-run random HMAC key out-of-band as psql variable : 'pseudonym_key'.
-- Do not commit or log that key. If unavailable, omit pseudonymized detail output.

BEGIN TRANSACTION READ ONLY;
SET LOCAL statement_timeout = '30s';
SET LOCAL lock_timeout = '2s';
SET LOCAL idle_in_transaction_session_timeout = '60s';

-- 0. Guard: assert expected schema and relation names exist before inventory.
SELECT
  to_regclass('naeos_control_plane.grants') IS NOT NULL AS grants_relation_present,
  to_regclass('naeos_control_plane.approvals') IS NOT NULL AS approvals_relation_present,
  to_regclass('naeos_control_plane.policy_versions') IS NOT NULL AS policy_versions_relation_present,
  to_regclass('naeos_control_plane.ledger_events') IS NOT NULL AS ledger_events_relation_present;

-- 1. Grant lifecycle counts. "expired_by_time" is derived independently from
-- stored status so stale active rows are visible without changing them.
SELECT
  status,
  count(*) AS row_count,
  count(*) FILTER (WHERE status = 'active' AND expires_at <= statement_timestamp()) AS active_but_expired_by_time,
  count(*) FILTER (WHERE revoked_at IS NOT NULL) AS rows_with_revoked_at,
  count(*) FILTER (WHERE policy_id = '' OR policy_version < 1) AS invalid_policy_reference_fields
FROM naeos_control_plane.grants
GROUP BY status
ORDER BY status;

-- 2. Policy/version distribution and broken references.
SELECT
  g.policy_id,
  g.policy_version,
  count(*) AS grant_count,
  count(*) FILTER (WHERE pv.policy_id IS NULL) AS missing_policy_snapshot_count
FROM naeos_control_plane.grants AS g
LEFT JOIN naeos_control_plane.policy_versions AS pv
  ON pv.policy_id = g.policy_id AND pv.version = g.policy_version
GROUP BY g.policy_id, g.policy_version
ORDER BY g.policy_id, g.policy_version;

-- 3. Agent key cardinality and duplicates. Raw identifiers are not returned.
SELECT
  count(*) AS grant_rows,
  count(DISTINCT agent_id) AS distinct_agent_ids,
  count(*) - count(DISTINCT agent_id) AS duplicate_row_excess,
  count(*) FILTER (WHERE agent_id IS NULL OR btrim(agent_id) = '') AS blank_agent_ids
FROM naeos_control_plane.grants;

SELECT
  count(*) AS duplicated_agent_id_groups,
  coalesce(sum(group_size - 1), 0) AS rows_in_excess_of_one_per_agent
FROM (
  SELECT agent_id, count(*) AS group_size
  FROM naeos_control_plane.grants
  GROUP BY agent_id
  HAVING count(*) > 1
) AS duplicates;

-- 4. Grant payload/index consistency. Compare textual JSON scalar values to
-- indexed columns; malformed or absent fields are counted, never repaired.
SELECT
  count(*) AS total_grants,
  count(*) FILTER (WHERE jsonb_typeof(grant_payload) IS DISTINCT FROM 'object') AS non_object_payloads,
  count(*) FILTER (WHERE NOT (grant_payload ? 'grant_id')) AS missing_payload_grant_id,
  count(*) FILTER (WHERE NOT (grant_payload ? 'agent_id')) AS missing_payload_agent_id,
  count(*) FILTER (WHERE NOT (grant_payload ? 'policy_id')) AS missing_payload_policy_id,
  count(*) FILTER (WHERE NOT (grant_payload ? 'policy_version')) AS missing_payload_policy_version,
  count(*) FILTER (WHERE NOT (grant_payload ? 'status')) AS missing_payload_status,
  count(*) FILTER (WHERE NOT (grant_payload ? 'expires_at')) AS missing_payload_expires_at,
  count(*) FILTER (WHERE grant_payload->>'grant_id' IS DISTINCT FROM grant_id) AS grant_id_mismatch,
  count(*) FILTER (WHERE grant_payload->>'agent_id' IS DISTINCT FROM agent_id) AS agent_id_mismatch,
  count(*) FILTER (WHERE grant_payload->>'policy_id' IS DISTINCT FROM policy_id) AS policy_id_mismatch,
  count(*) FILTER (WHERE grant_payload->>'policy_version' IS DISTINCT FROM policy_version::text) AS policy_version_mismatch,
  count(*) FILTER (WHERE grant_payload->>'status' IS DISTINCT FROM status) AS status_mismatch,
  count(*) FILTER (WHERE (grant_payload->>'expires_at') IS DISTINCT FROM expires_at::text) AS expires_at_text_mismatch
FROM naeos_control_plane.grants;

-- 5. Approval lifecycle counts, expiry observations, and policy reference health.
SELECT
  a.status,
  count(*) AS approval_count,
  count(*) FILTER (WHERE a.status = 'pending' AND a.expires_at IS NOT NULL AND a.expires_at <= statement_timestamp()) AS pending_but_expired_by_time,
  count(*) FILTER (WHERE a.status = 'approved' AND a.expires_at IS NOT NULL AND a.expires_at <= statement_timestamp()) AS approved_but_expired_by_time,
  count(*) FILTER (WHERE pv.policy_id IS NULL) AS missing_policy_snapshot_count,
  count(*) FILTER (WHERE a.decision_id = '' OR a.agent_id = '' OR a.approver = '') AS missing_required_identity_or_link_fields
FROM naeos_control_plane.approvals AS a
LEFT JOIN naeos_control_plane.policy_versions AS pv
  ON pv.policy_id = a.policy_id AND pv.version = a.policy_version
GROUP BY a.status
ORDER BY a.status;

-- 6. Approval-to-ledger decision/agent consistency.
-- A mismatch is a review signal, not proof of corruption: a decision may have
-- multiple events. No raw identifiers are emitted.
SELECT
  count(*) AS approvals_with_matching_decision_and_agent_event,
  count(*) FILTER (WHERE matching_event_count = 0) AS approvals_without_matching_event,
  count(*) FILTER (WHERE conflicting_agent_event_count > 0) AS approvals_with_conflicting_agent_events
FROM (
  SELECT
    a.approval_id,
    count(le.sequence) FILTER (WHERE le.agent_id = a.agent_id) AS matching_event_count,
    count(le.sequence) FILTER (WHERE le.agent_id <> a.agent_id) AS conflicting_agent_event_count
  FROM naeos_control_plane.approvals AS a
  LEFT JOIN naeos_control_plane.ledger_events AS le
    ON le.decision_id = a.decision_id
  GROUP BY a.approval_id
) AS approval_event_checks;

-- 7. Ledger inventory: event types, blank agent IDs, and overall integrity signals.
SELECT
  event_type,
  count(*) AS event_count,
  count(*) FILTER (WHERE btrim(agent_id) = '') AS blank_agent_id_count,
  min(occurred_at) AS first_event_at,
  max(occurred_at) AS last_event_at
FROM naeos_control_plane.ledger_events
GROUP BY event_type
ORDER BY event_type;

SELECT
  count(*) AS ledger_event_count,
  count(DISTINCT event_id) AS distinct_event_ids,
  count(*) FILTER (WHERE btrim(agent_id) = '') AS blank_agent_id_count,
  count(*) FILTER (WHERE event_hash !~ '^[0-9a-f]{64}$') AS malformed_event_hash_count
FROM naeos_control_plane.ledger_events;

-- 8. Optional, keyed pseudonymous duplicate-agent detail.
-- Uncomment only after supplying a fresh, secret HMAC key via a protected
-- psql variable. Never substitute a plain hash: low-entropy IDs are guessable.
-- SELECT
--   encode(hmac(agent_id, :'pseudonym_key', 'sha256'), 'hex') AS agent_id_hmac,
--   count(*) AS grant_count
-- FROM naeos_control_plane.grants
-- GROUP BY agent_id
-- HAVING count(*) > 1
-- ORDER BY grant_count DESC;

COMMIT;
