-- Disposable PostgreSQL security probes for the Control Plane runtime.
-- Run only against the ephemeral CI database after applying migrations.
-- This script intentionally fails while runtime retains direct policy/grant/approval writes.
\set ON_ERROR_STOP on

INSERT INTO naeos_control_plane.policy_versions(policy_id, version, policy)
VALUES ('ci-denial-probe', 1, '{"probe":true}'::jsonb)
ON CONFLICT (policy_id, version) DO NOTHING;

INSERT INTO naeos_control_plane.active_policies(policy_id, version, updated_at)
VALUES ('ci-denial-probe', 1, TIMESTAMPTZ '2000-01-01 00:00:00+00')
ON CONFLICT (policy_id) DO UPDATE SET version = EXCLUDED.version, updated_at = EXCLUDED.updated_at;

INSERT INTO naeos_control_plane.grants(
  grant_id, agent_id, policy_id, policy_version, status, expires_at, grant_payload
) VALUES (
  'ci-denial-probe-grant', 'ci-denial-agent', 'ci-denial-probe', 1,
  'active', now() + interval '1 day', '{"probe":true}'::jsonb
) ON CONFLICT (grant_id) DO NOTHING;

INSERT INTO naeos_control_plane.approvals(
  approval_id, decision_id, agent_id, capability, policy_id, policy_version,
  approver, status, created_at, expires_at
) VALUES (
  'ci-denial-probe-approval', 'ci-denial-decision', 'ci-denial-agent',
  'ci-denial-capability', 'ci-denial-probe', 1, 'ci-denial-approver',
  'pending', now(), now() + interval '1 day'
) ON CONFLICT (approval_id) DO NOTHING;

SET ROLE naeos_control_plane_runtime;

DO $probe$
DECLARE
  v_allowed TEXT[] := ARRAY[]::TEXT[];
  v_denied BOOLEAN;
BEGIN
  -- INSERT immutable policy snapshot must be denied to runtime.
  v_denied := FALSE;
  BEGIN
    INSERT INTO naeos_control_plane.policy_versions(policy_id, version, policy)
    VALUES ('ci-denial-insert-policy', 1, '{"probe":true}'::jsonb);
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'INSERT policy_versions'); END IF;

  -- UPDATE active policy pointer must be denied to runtime.
  v_denied := FALSE;
  BEGIN
    UPDATE naeos_control_plane.active_policies
    SET updated_at = now() WHERE policy_id = 'ci-denial-probe';
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'UPDATE active_policies'); END IF;

  -- INSERT and UPDATE grants must be denied to runtime.
  v_denied := FALSE;
  BEGIN
    INSERT INTO naeos_control_plane.grants(
      grant_id, agent_id, policy_id, policy_version, status, expires_at, grant_payload
    ) VALUES (
      'ci-denial-insert-grant', 'ci-denial-agent', 'ci-denial-probe', 1,
      'active', now() + interval '1 day', '{"probe":true}'::jsonb
    );
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'INSERT grants'); END IF;

  v_denied := FALSE;
  BEGIN
    UPDATE naeos_control_plane.grants
    SET status = 'revoked', revoked_at = now()
    WHERE grant_id = 'ci-denial-probe-grant';
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'UPDATE grants'); END IF;

  -- INSERT and UPDATE approvals must be denied to runtime.
  v_denied := FALSE;
  BEGIN
    INSERT INTO naeos_control_plane.approvals(
      approval_id, decision_id, agent_id, capability, policy_id, policy_version,
      approver, status, created_at
    ) VALUES (
      'ci-denial-insert-approval', 'ci-denial-decision', 'ci-denial-agent',
      'ci-denial-capability', 'ci-denial-probe', 1, 'ci-denial-approver',
      'pending', now()
    );
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'INSERT approvals'); END IF;

  v_denied := FALSE;
  BEGIN
    UPDATE naeos_control_plane.approvals
    SET status = 'rejected'
    WHERE approval_id = 'ci-denial-probe-approval';
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'UPDATE approvals'); END IF;

  -- Runtime must not be able to create objects or roles.
  v_denied := FALSE;
  BEGIN
    EXECUTE 'CREATE TABLE naeos_control_plane.ci_runtime_ddl_probe(id integer)';
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'CREATE TABLE'); END IF;

  v_denied := FALSE;
  BEGIN
    EXECUTE 'CREATE ROLE ci_runtime_role_probe NOLOGIN';
    RAISE EXCEPTION USING ERRCODE = 'P0001', MESSAGE = 'probe_write_succeeded';
  EXCEPTION
    WHEN insufficient_privilege THEN v_denied := TRUE;
    WHEN SQLSTATE 'P0001' THEN
      IF SQLERRM <> 'probe_write_succeeded' THEN RAISE; END IF;
  END;
  IF NOT v_denied THEN v_allowed := array_append(v_allowed, 'CREATE ROLE'); END IF;

  -- Preserve the findings in a session GUC so the role can be reset and
  -- post-probe state can be checked before the job is failed.
  PERFORM pg_catalog.set_config('naeos.runtime_denial_allowed', array_to_string(v_allowed, ','), FALSE);
END
$probe$;

-- A successful run reaches here only if every attempted operation was denied.
-- Probe subtransactions roll back any unexpectedly successful write before failing.
RESET ROLE;

DO $state$
BEGIN
  IF EXISTS (SELECT 1 FROM naeos_control_plane.policy_versions WHERE policy_id = 'ci-denial-insert-policy')
     OR EXISTS (SELECT 1 FROM naeos_control_plane.grants WHERE grant_id = 'ci-denial-insert-grant')
     OR EXISTS (SELECT 1 FROM naeos_control_plane.approvals WHERE approval_id = 'ci-denial-insert-approval')
     OR EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE relname = 'ci_runtime_ddl_probe')
     OR EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'ci_runtime_role_probe') THEN
    RAISE EXCEPTION 'zero-side-effect assertion failed after runtime denial probes';
  END IF;

  IF (SELECT status FROM naeos_control_plane.grants WHERE grant_id = 'ci-denial-probe-grant') <> 'active'
     OR (SELECT status FROM naeos_control_plane.approvals WHERE approval_id = 'ci-denial-probe-approval') <> 'pending'
     OR (SELECT version FROM naeos_control_plane.active_policies WHERE policy_id = 'ci-denial-probe') <> 1
     OR (SELECT updated_at FROM naeos_control_plane.active_policies WHERE policy_id = 'ci-denial-probe') <> TIMESTAMPTZ '2000-01-01 00:00:00+00' THEN
    RAISE EXCEPTION 'seeded policy/grant/approval state changed during denial probes';
  END IF;
END
$state$;

DO $result$
DECLARE
  v_allowed TEXT := current_setting('naeos.runtime_denial_allowed', TRUE);
BEGIN
  IF coalesce(v_allowed, '') <> '' THEN
    RAISE EXCEPTION 'runtime privilege boundary FAILED; unexpectedly allowed: %', v_allowed;
  END IF;
END
$result$;
