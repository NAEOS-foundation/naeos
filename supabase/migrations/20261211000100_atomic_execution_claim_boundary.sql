-- Enforce execution-claim pairing at the database privilege boundary.
-- Runtime must not independently consume approvals or append execution lifecycle events.
-- Public runtime entry points are claim_execution, append_non_execution_event, and
-- append_execution_outcome; the lower-level append/consume functions remain internal.
-- Apply only to disposable PostgreSQL CI until the explicit staging/production cutover gate.

GRANT SELECT ON naeos_control_plane.policy_versions,
                naeos_control_plane.active_policies,
                naeos_control_plane.grants
  TO naeos_control_plane_function_owner;
-- PostgreSQL requires UPDATE privilege on at least one column for SELECT ... FOR SHARE.
-- These column grants exist only to acquire row locks; no UPDATE RLS policy is granted.
GRANT UPDATE (version) ON naeos_control_plane.active_policies
  TO naeos_control_plane_function_owner;
GRANT UPDATE (status) ON naeos_control_plane.grants
  TO naeos_control_plane_function_owner;
GRANT SELECT, UPDATE ON naeos_control_plane.approvals
  TO naeos_control_plane_function_owner;

DROP POLICY IF EXISTS control_plane_policy_versions_function_owner_read
  ON naeos_control_plane.policy_versions;
CREATE POLICY control_plane_policy_versions_function_owner_read
  ON naeos_control_plane.policy_versions
  FOR SELECT TO naeos_control_plane_function_owner USING (TRUE);

DROP POLICY IF EXISTS control_plane_active_policies_function_owner_read
  ON naeos_control_plane.active_policies;
CREATE POLICY control_plane_active_policies_function_owner_read
  ON naeos_control_plane.active_policies
  FOR SELECT TO naeos_control_plane_function_owner USING (TRUE);

-- Row-locking SELECTs also evaluate UPDATE RLS policies. The function-owner
-- role is NOLOGIN and has no members; these policies permit locks, not runtime DML.
DROP POLICY IF EXISTS control_plane_active_policies_function_owner_lock
  ON naeos_control_plane.active_policies;
CREATE POLICY control_plane_active_policies_function_owner_lock
  ON naeos_control_plane.active_policies
  FOR UPDATE TO naeos_control_plane_function_owner
  USING (TRUE) WITH CHECK (TRUE);

DROP POLICY IF EXISTS control_plane_grants_function_owner_read
  ON naeos_control_plane.grants;
CREATE POLICY control_plane_grants_function_owner_read
  ON naeos_control_plane.grants
  FOR SELECT TO naeos_control_plane_function_owner USING (TRUE);

DROP POLICY IF EXISTS control_plane_grants_function_owner_lock
  ON naeos_control_plane.grants;
CREATE POLICY control_plane_grants_function_owner_lock
  ON naeos_control_plane.grants
  FOR UPDATE TO naeos_control_plane_function_owner
  USING (TRUE) WITH CHECK (TRUE);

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



-- Runtime retains approval lifecycle writes, but only the atomic claim function
-- may move an approval into the consumed state.
CREATE OR REPLACE FUNCTION naeos_control_plane.guard_approval_consumption()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $function$
BEGIN
  IF NEW.status = 'consumed'
     AND OLD.status IS DISTINCT FROM 'consumed'
     AND CURRENT_USER <> 'naeos_control_plane_function_owner'
     AND NOT EXISTS (
       SELECT 1 FROM pg_catalog.pg_roles
       WHERE rolname = CURRENT_USER AND rolsuper
     ) THEN
    RAISE EXCEPTION 'approval consumption requires atomic execution claim'
      USING ERRCODE = '42501';
  END IF;
  RETURN NEW;
END
$function$;

DROP TRIGGER IF EXISTS approvals_consumption_guard
  ON naeos_control_plane.approvals;
CREATE TRIGGER approvals_consumption_guard
BEFORE UPDATE OF status ON naeos_control_plane.approvals
FOR EACH ROW EXECUTE FUNCTION naeos_control_plane.guard_approval_consumption();

CREATE OR REPLACE FUNCTION naeos_control_plane.claim_execution(
  p_event JSONB,
  p_approval_id TEXT
)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog
AS $function$
DECLARE
  v_policy JSONB;
  v_policy_id TEXT;
  v_policy_version INTEGER;
  v_agent_id TEXT;
  v_capability TEXT;
  v_grant_id TEXT;
  v_artifact_hash TEXT;
  v_requires_approval BOOLEAN;
  v_rows BIGINT;
  v_sequence BIGINT;
BEGIN
  IF p_event IS NULL OR pg_catalog.jsonb_typeof(p_event) <> 'object'
     OR p_event->>'event_type' <> 'EXECUTION_STARTED' THEN
    RAISE EXCEPTION 'claim requires an EXECUTION_STARTED event'
      USING ERRCODE = '22023';
  END IF;

  v_policy_id := NULLIF(pg_catalog.btrim(p_event #>> '{metadata,policy_id}'), '');
  v_policy_version := NULLIF(pg_catalog.btrim(p_event #>> '{metadata,policy_version}'), '')::INTEGER;
  v_agent_id := NULLIF(pg_catalog.btrim(p_event->>'agent_id'), '');
  v_capability := NULLIF(pg_catalog.btrim(p_event->>'capability'), '');
  v_grant_id := NULLIF(pg_catalog.btrim(p_event #>> '{metadata,grant_id}'), '');
  v_artifact_hash := p_event->>'artifact_hash';

  IF v_policy_id IS NULL OR v_policy_version IS NULL OR v_policy_version < 1
     OR v_agent_id IS NULL OR v_capability IS NULL OR v_grant_id IS NULL
     OR NULLIF(pg_catalog.btrim(p_event->>'decision_id'), '') IS NULL
     OR NULLIF(pg_catalog.btrim(p_event->>'execution_id'), '') IS NULL
     OR NULLIF(pg_catalog.btrim(p_event->>'id'), '') IS NULL
     OR NULLIF(pg_catalog.btrim(p_event->>'timestamp'), '') IS NULL
     OR NULLIF(pg_catalog.btrim(p_event->>'event_hash'), '') IS NULL
     OR NULLIF(pg_catalog.btrim(p_event->>'previous_hash'), '') IS NULL THEN
    RAISE EXCEPTION 'invalid execution claim binding'
      USING ERRCODE = '22023';
  END IF;

  SELECT pv.policy INTO STRICT v_policy
  FROM naeos_control_plane.active_policies ap
  JOIN naeos_control_plane.policy_versions pv
    ON pv.policy_id = ap.policy_id AND pv.version = ap.version
  WHERE ap.policy_id = v_policy_id
    AND ap.version = v_policy_version
  FOR SHARE OF ap;

  IF v_policy->>'id' IS DISTINCT FROM v_policy_id
     OR (v_policy->>'version')::INTEGER IS DISTINCT FROM v_policy_version
     OR v_policy->>'status' IS DISTINCT FROM 'active'
     OR NOT (COALESCE(v_policy->'allowed_capabilities', '[]'::JSONB) ? v_capability)
     OR COALESCE(v_policy->'denied_capabilities', '[]'::JSONB) ? v_capability
     OR COALESCE(v_policy->'protected_capabilities', '[]'::JSONB) ? v_capability THEN
    RAISE EXCEPTION 'execution claim rejected by active policy'
      USING ERRCODE = '42501';
  END IF;

  v_requires_approval :=
    COALESCE(v_policy->'approval_required', '[]'::JSONB) ? v_capability;

  PERFORM 1
  FROM naeos_control_plane.grants g
  WHERE g.grant_id = v_grant_id
    AND g.agent_id = v_agent_id
    AND g.policy_id = v_policy_id
    AND g.policy_version = v_policy_version
    AND g.status = 'active'
    AND g.expires_at > pg_catalog.statement_timestamp()
    AND g.grant_payload->>'grant_id' = v_grant_id
    AND g.grant_payload->>'agent_id' = v_agent_id
    AND g.grant_payload->>'policy_id' = v_policy_id
    AND (g.grant_payload->>'policy_version')::INTEGER = v_policy_version
    AND g.grant_payload->>'status' = 'active'
    AND COALESCE((g.grant_payload->>'revoked')::BOOLEAN, TRUE) = FALSE
    AND (g.grant_payload->'capabilities') ? v_capability
  FOR SHARE;

  IF NOT FOUND THEN
    RAISE EXCEPTION 'execution claim rejected by active grant'
      USING ERRCODE = '42501';
  END IF;

  IF p_event #>> '{metadata,approval_id}' IS DISTINCT FROM p_approval_id THEN
    RAISE EXCEPTION 'execution claim approval metadata mismatch'
      USING ERRCODE = '42501';
  END IF;

  IF v_requires_approval AND (p_approval_id IS NULL OR pg_catalog.btrim(p_approval_id) = '') THEN
    RAISE EXCEPTION 'execution claim requires approval'
      USING ERRCODE = '42501';
  END IF;

  IF p_approval_id IS NOT NULL AND pg_catalog.btrim(p_approval_id) <> '' THEN
    UPDATE naeos_control_plane.approvals
    SET status = 'consumed',
        consumed_at = pg_catalog.statement_timestamp()
    WHERE approval_id = p_approval_id
      AND decision_id = p_event->>'decision_id'
      AND agent_id = v_agent_id
      AND capability = v_capability
      AND policy_id = v_policy_id
      AND policy_version = v_policy_version
      AND artifact_hash = COALESCE(v_artifact_hash, '')
      AND status = 'approved'
      AND (expires_at IS NULL OR expires_at > pg_catalog.statement_timestamp());

    GET DIAGNOSTICS v_rows = ROW_COUNT;
    IF v_rows <> 1 THEN
      RAISE EXCEPTION 'execution claim approval binding rejected'
        USING ERRCODE = '42501';
    END IF;
  END IF;

  v_sequence := naeos_control_plane.append_ledger_event(
    p_event,
    p_event->>'previous_hash',
    p_event->>'event_hash'
  );
  RETURN v_sequence;
END
$function$;



-- Runtime may append an execution outcome only when it is bound to one existing
-- unresolved EXECUTION_STARTED event. The ledger-head lock serializes this check
-- with concurrent outcome writers.
CREATE OR REPLACE FUNCTION naeos_control_plane.append_execution_outcome(
  p_event JSONB,
  p_previous_hash TEXT,
  p_event_hash TEXT
)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog
AS $function$
DECLARE
  v_execution_id TEXT;
  v_decision_id TEXT;
  v_agent_id TEXT;
  v_capability TEXT;
  v_event_type TEXT;
  v_locked_sequence BIGINT;
BEGIN
  IF p_event IS NULL OR pg_catalog.jsonb_typeof(p_event) <> 'object' THEN
    RAISE EXCEPTION 'execution outcome must be a JSON object'
      USING ERRCODE = '22023';
  END IF;

  v_event_type := p_event->>'event_type';
  IF v_event_type NOT IN ('EXECUTION_ALLOWED', 'EXECUTION_UNKNOWN') THEN
    RAISE EXCEPTION 'unsupported execution outcome event type'
      USING ERRCODE = '22023';
  END IF;

  v_execution_id := NULLIF(pg_catalog.btrim(p_event->>'execution_id'), '');
  v_decision_id := NULLIF(pg_catalog.btrim(p_event->>'decision_id'), '');
  v_agent_id := NULLIF(pg_catalog.btrim(p_event->>'agent_id'), '');
  v_capability := NULLIF(pg_catalog.btrim(p_event->>'capability'), '');
  IF v_execution_id IS NULL OR v_decision_id IS NULL OR
     v_agent_id IS NULL OR v_capability IS NULL THEN
    RAISE EXCEPTION 'execution outcome binding is incomplete'
      USING ERRCODE = '22023';
  END IF;

  SELECT last_sequence INTO STRICT v_locked_sequence
  FROM naeos_control_plane.ledger_head
  WHERE singleton = TRUE
  FOR UPDATE;

  IF NOT EXISTS (
    SELECT 1
    FROM naeos_control_plane.ledger_events e
    WHERE e.execution_id = v_execution_id
      AND e.decision_id = v_decision_id
      AND e.agent_id = v_agent_id
      AND e.request_id = COALESCE(p_event->>'request_id', '')
      AND e.event_type = 'EXECUTION_STARTED'
      AND e.event_payload->>'capability' = v_capability
      AND e.event_payload->>'artifact_hash' IS NOT DISTINCT FROM p_event->>'artifact_hash'
      AND e.event_payload #>> '{metadata,policy_id}' IS NOT DISTINCT FROM p_event #>> '{metadata,policy_id}'
      AND e.event_payload #>> '{metadata,grant_id}' IS NOT DISTINCT FROM p_event #>> '{metadata,grant_id}'
  ) THEN
    RAISE EXCEPTION 'execution outcome has no matching start claim'
      USING ERRCODE = '42501';
  END IF;

  IF EXISTS (
    SELECT 1
    FROM naeos_control_plane.ledger_events e
    WHERE e.execution_id = v_execution_id
      AND e.event_type IN ('EXECUTION_ALLOWED', 'EXECUTION_UNKNOWN', 'EXECUTION_RECONCILED')
  ) THEN
    RAISE EXCEPTION 'execution already has a terminal outcome'
      USING ERRCODE = '42501';
  END IF;

  RETURN naeos_control_plane.append_ledger_event(
    p_event, p_previous_hash, p_event_hash
  );
END
$function$;

CREATE OR REPLACE FUNCTION naeos_control_plane.append_non_execution_event(
  p_event JSONB,
  p_previous_hash TEXT,
  p_event_hash TEXT
)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog
AS $function$
DECLARE
  v_event_type TEXT;
BEGIN
  IF p_event IS NULL OR pg_catalog.jsonb_typeof(p_event) <> 'object' THEN
    RAISE EXCEPTION 'ledger event must be a JSON object'
      USING ERRCODE = '22023';
  END IF;

  v_event_type := p_event->>'event_type';
  IF v_event_type LIKE 'EXECUTION_%' THEN
    RAISE EXCEPTION 'execution lifecycle events require a dedicated workflow'
      USING ERRCODE = '42501';
  END IF;

  RETURN naeos_control_plane.append_ledger_event(
    p_event, p_previous_hash, p_event_hash
  );
END
$function$;

GRANT CREATE ON SCHEMA naeos_control_plane TO naeos_control_plane_function_owner;

ALTER FUNCTION naeos_control_plane.claim_execution(JSONB, TEXT)
  OWNER TO naeos_control_plane_function_owner;
ALTER FUNCTION naeos_control_plane.append_non_execution_event(JSONB, TEXT, TEXT)
  OWNER TO naeos_control_plane_function_owner;
ALTER FUNCTION naeos_control_plane.append_execution_outcome(JSONB, TEXT, TEXT)
  OWNER TO naeos_control_plane_function_owner;

REVOKE CREATE ON SCHEMA naeos_control_plane FROM naeos_control_plane_function_owner;

REVOKE ALL ON FUNCTION naeos_control_plane.consume_approval_for_execution(
  TEXT, TEXT, TEXT, TEXT, TEXT, INTEGER, TEXT
) FROM PUBLIC, anon, authenticated, service_role, naeos_control_plane_runtime;
REVOKE ALL ON FUNCTION naeos_control_plane.append_ledger_event(JSONB, TEXT, TEXT)
  FROM PUBLIC, anon, authenticated, service_role, naeos_control_plane_runtime;
REVOKE ALL ON FUNCTION naeos_control_plane.claim_execution(JSONB, TEXT)
  FROM PUBLIC, anon, authenticated, service_role;
REVOKE ALL ON FUNCTION naeos_control_plane.append_non_execution_event(JSONB, TEXT, TEXT)
  FROM PUBLIC, anon, authenticated, service_role;
REVOKE ALL ON FUNCTION naeos_control_plane.append_execution_outcome(JSONB, TEXT, TEXT)
  FROM PUBLIC, anon, authenticated, service_role;

GRANT EXECUTE ON FUNCTION naeos_control_plane.claim_execution(JSONB, TEXT)
  TO naeos_control_plane_runtime;
GRANT EXECUTE ON FUNCTION naeos_control_plane.append_non_execution_event(JSONB, TEXT, TEXT)
  TO naeos_control_plane_runtime;
GRANT EXECUTE ON FUNCTION naeos_control_plane.append_execution_outcome(JSONB, TEXT, TEXT)
  TO naeos_control_plane_runtime;

DO $assert$
DECLARE
  v_owner_oid OID;
  v_runtime_oid OID;
  v_append_oid OID;
  v_consume_oid OID;
  v_claim_oid OID;
  v_non_execution_oid OID;
  v_outcome_oid OID;
BEGIN
  SELECT oid INTO STRICT v_owner_oid FROM pg_catalog.pg_roles
    WHERE rolname = 'naeos_control_plane_function_owner';
  SELECT oid INTO STRICT v_runtime_oid FROM pg_catalog.pg_roles
    WHERE rolname = 'naeos_control_plane_runtime';

  SELECT p.oid INTO STRICT v_append_oid
  FROM pg_catalog.pg_proc p
  JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'naeos_control_plane'
    AND p.proname = 'append_ledger_event' AND p.pronargs = 3;
  SELECT p.oid INTO STRICT v_consume_oid
  FROM pg_catalog.pg_proc p
  JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'naeos_control_plane'
    AND p.proname = 'consume_approval_for_execution' AND p.pronargs = 7;
  SELECT p.oid INTO STRICT v_claim_oid
  FROM pg_catalog.pg_proc p
  JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'naeos_control_plane'
    AND p.proname = 'claim_execution' AND p.pronargs = 2;
  SELECT p.oid INTO STRICT v_outcome_oid
  FROM pg_catalog.pg_proc p
  JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'naeos_control_plane'
    AND p.proname = 'append_execution_outcome' AND p.pronargs = 3;
  SELECT p.oid INTO STRICT v_non_execution_oid
  FROM pg_catalog.pg_proc p
  JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'naeos_control_plane'
    AND p.proname = 'append_non_execution_event' AND p.pronargs = 3;

  IF pg_catalog.has_function_privilege(v_runtime_oid, v_append_oid, 'EXECUTE')
     OR pg_catalog.has_function_privilege(v_runtime_oid, v_consume_oid, 'EXECUTE')
     OR NOT pg_catalog.has_function_privilege(v_runtime_oid, v_claim_oid, 'EXECUTE')
     OR NOT pg_catalog.has_function_privilege(v_runtime_oid, v_non_execution_oid, 'EXECUTE')
     OR NOT pg_catalog.has_function_privilege(v_runtime_oid, v_outcome_oid, 'EXECUTE') THEN
    RAISE EXCEPTION 'runtime execution-claim function ACL is unsafe';
  END IF;

  IF EXISTS (
    SELECT 1 FROM pg_catalog.pg_auth_members
    WHERE roleid = v_owner_oid OR member = v_owner_oid
  ) THEN
    RAISE EXCEPTION 'function-owner role must have no memberships or members';
  END IF;

  IF EXISTS (
    SELECT 1 FROM pg_catalog.pg_proc p
    WHERE p.oid IN (v_claim_oid, v_non_execution_oid, v_outcome_oid)
      AND (NOT p.prosecdef OR p.proowner <> v_owner_oid
        OR NOT ('search_path=pg_catalog' = ANY(COALESCE(p.proconfig, ARRAY[]::TEXT[]))))
  ) THEN
    RAISE EXCEPTION 'execution boundary wrapper metadata is unsafe';
  END IF;
END
$assert$;
