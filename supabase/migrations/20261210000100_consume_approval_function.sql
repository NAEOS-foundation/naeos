-- Narrow approval consumption to a single SECURITY DEFINER operation.
-- Runtime invokes this only inside the same transaction as the durable execution-start append.
-- Apply to isolated CI/staging first; production remains behind the explicit cutover gate.

GRANT SELECT, UPDATE ON naeos_control_plane.approvals
  TO naeos_control_plane_function_owner;

DROP POLICY IF EXISTS control_plane_approvals_function_owner_read
  ON naeos_control_plane.approvals;
CREATE POLICY control_plane_approvals_function_owner_read
  ON naeos_control_plane.approvals
  FOR SELECT TO naeos_control_plane_function_owner USING (TRUE);

DROP POLICY IF EXISTS control_plane_approvals_function_owner_update
  ON naeos_control_plane.approvals;
CREATE POLICY control_plane_approvals_function_owner_update
  ON naeos_control_plane.approvals
  FOR UPDATE TO naeos_control_plane_function_owner
  USING (TRUE) WITH CHECK (TRUE);

CREATE OR REPLACE FUNCTION naeos_control_plane.consume_approval_for_execution(
  p_approval_id TEXT,
  p_decision_id TEXT,
  p_agent_id TEXT,
  p_capability TEXT,
  p_policy_id TEXT,
  p_policy_version INTEGER,
  p_artifact_hash TEXT
)
RETURNS BOOLEAN
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog
AS $function$
DECLARE
  v_rows BIGINT;
BEGIN
  IF p_approval_id IS NULL OR pg_catalog.btrim(p_approval_id) = ''
     OR p_decision_id IS NULL OR pg_catalog.btrim(p_decision_id) = ''
     OR p_agent_id IS NULL OR pg_catalog.btrim(p_agent_id) = ''
     OR p_capability IS NULL OR pg_catalog.btrim(p_capability) = ''
     OR p_policy_id IS NULL OR pg_catalog.btrim(p_policy_id) = ''
     OR p_policy_version IS NULL OR p_policy_version < 1
     OR p_artifact_hash IS NULL THEN
    RAISE EXCEPTION 'invalid approval execution binding'
      USING ERRCODE = '22023';
  END IF;

  UPDATE naeos_control_plane.approvals
  SET status = 'consumed',
      consumed_at = pg_catalog.statement_timestamp()
  WHERE approval_id = p_approval_id
    AND decision_id = p_decision_id
    AND agent_id = p_agent_id
    AND capability = p_capability
    AND policy_id = p_policy_id
    AND policy_version = p_policy_version
    AND artifact_hash = p_artifact_hash
    AND status = 'approved'
    AND (expires_at IS NULL OR expires_at > pg_catalog.statement_timestamp());

  GET DIAGNOSTICS v_rows = ROW_COUNT;
  RETURN v_rows = 1;
END
$function$;

GRANT CREATE ON SCHEMA naeos_control_plane TO naeos_control_plane_function_owner;

ALTER FUNCTION naeos_control_plane.consume_approval_for_execution(
  TEXT, TEXT, TEXT, TEXT, TEXT, INTEGER, TEXT
) OWNER TO naeos_control_plane_function_owner;

REVOKE CREATE ON SCHEMA naeos_control_plane FROM naeos_control_plane_function_owner;

REVOKE ALL ON FUNCTION naeos_control_plane.consume_approval_for_execution(
  TEXT, TEXT, TEXT, TEXT, TEXT, INTEGER, TEXT
) FROM PUBLIC, anon, authenticated, service_role;
GRANT EXECUTE ON FUNCTION naeos_control_plane.consume_approval_for_execution(
  TEXT, TEXT, TEXT, TEXT, TEXT, INTEGER, TEXT
) TO naeos_control_plane_runtime;

DO $assert$
DECLARE
  v_owner_oid OID;
  v_runtime_oid OID;
  v_function_oid OID;
BEGIN
  SELECT oid INTO STRICT v_owner_oid FROM pg_catalog.pg_roles
    WHERE rolname = 'naeos_control_plane_function_owner';
  SELECT oid INTO STRICT v_runtime_oid FROM pg_catalog.pg_roles
    WHERE rolname = 'naeos_control_plane_runtime';
  SELECT p.oid INTO STRICT v_function_oid
  FROM pg_catalog.pg_proc p
  JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'naeos_control_plane'
    AND p.proname = 'consume_approval_for_execution'
    AND pg_catalog.pg_get_function_identity_arguments(p.oid) =
      'text, text, text, text, text, integer, text';

  IF EXISTS (
    SELECT 1 FROM pg_catalog.pg_auth_members
    WHERE roleid = v_owner_oid OR member = v_owner_oid
  ) THEN
    RAISE EXCEPTION 'function-owner role must have no memberships or members';
  END IF;

  IF NOT pg_catalog.has_table_privilege('naeos_control_plane_function_owner',
      'naeos_control_plane.approvals', 'SELECT')
     OR NOT pg_catalog.has_table_privilege('naeos_control_plane_function_owner',
      'naeos_control_plane.approvals', 'UPDATE') THEN
    RAISE EXCEPTION 'function owner lacks approval consumption table privileges';
  END IF;

  IF NOT pg_catalog.has_function_privilege(v_runtime_oid, v_function_oid, 'EXECUTE')
     OR pg_catalog.has_function_privilege('anon', v_function_oid, 'EXECUTE')
     OR pg_catalog.has_function_privilege('authenticated', v_function_oid, 'EXECUTE')
     OR pg_catalog.has_function_privilege('service_role', v_function_oid, 'EXECUTE') THEN
    RAISE EXCEPTION 'approval consumption function ACL is not runtime-only';
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM pg_catalog.pg_proc p
    WHERE p.oid = v_function_oid
      AND p.prosecdef
      AND p.proowner = v_owner_oid
      AND 'search_path=pg_catalog' = ANY(coalesce(p.proconfig, ARRAY[]::TEXT[]))
  ) THEN
    RAISE EXCEPTION 'approval consumption function metadata is unsafe';
  END IF;
END
$assert$;
