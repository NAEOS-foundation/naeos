-- Pin Control Plane SECURITY DEFINER functions to a dedicated least-privilege owner.
-- Apply only to isolated staging/CI until the explicit production cutover gate.
-- The migration executor must be authorized to create roles and alter function ownership.

DO $role$
DECLARE
  v_role RECORD;
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'naeos_control_plane_function_owner'
  ) THEN
    EXECUTE 'CREATE ROLE naeos_control_plane_function_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS';
  END IF;

  SELECT rolcanlogin, rolsuper, rolcreatedb, rolcreaterole, rolinherit,
         rolreplication, rolbypassrls
    INTO v_role
  FROM pg_catalog.pg_roles
  WHERE rolname = 'naeos_control_plane_function_owner';

  IF v_role.rolcanlogin OR v_role.rolsuper OR v_role.rolcreatedb OR
     v_role.rolcreaterole OR v_role.rolinherit OR v_role.rolreplication OR
     v_role.rolbypassrls THEN
    RAISE EXCEPTION 'naeos_control_plane_function_owner has unsafe role attributes';
  END IF;
END
$role$;

-- Function ownership requires CREATE on the containing schema. Grant it only
-- for this migration, transfer ownership, then remove it.
GRANT USAGE, CREATE ON SCHEMA naeos_control_plane TO naeos_control_plane_function_owner;

-- The functions need only the rows/operations below. RLS remains enabled and
-- is enforced because the owner is explicitly NOBYPASSRLS.
GRANT SELECT, INSERT ON naeos_control_plane.ledger_events
  TO naeos_control_plane_function_owner;
GRANT SELECT, UPDATE ON naeos_control_plane.ledger_head
  TO naeos_control_plane_function_owner;

DROP POLICY IF EXISTS control_plane_ledger_events_function_owner_read
  ON naeos_control_plane.ledger_events;
CREATE POLICY control_plane_ledger_events_function_owner_read
  ON naeos_control_plane.ledger_events
  FOR SELECT TO naeos_control_plane_function_owner USING (TRUE);

DROP POLICY IF EXISTS control_plane_ledger_events_function_owner_insert
  ON naeos_control_plane.ledger_events;
CREATE POLICY control_plane_ledger_events_function_owner_insert
  ON naeos_control_plane.ledger_events
  FOR INSERT TO naeos_control_plane_function_owner WITH CHECK (TRUE);

DROP POLICY IF EXISTS control_plane_ledger_head_function_owner_read
  ON naeos_control_plane.ledger_head;
CREATE POLICY control_plane_ledger_head_function_owner_read
  ON naeos_control_plane.ledger_head
  FOR SELECT TO naeos_control_plane_function_owner USING (TRUE);

DROP POLICY IF EXISTS control_plane_ledger_head_function_owner_update
  ON naeos_control_plane.ledger_head;
CREATE POLICY control_plane_ledger_head_function_owner_update
  ON naeos_control_plane.ledger_head
  FOR UPDATE TO naeos_control_plane_function_owner
  USING (TRUE) WITH CHECK (TRUE);

ALTER FUNCTION naeos_control_plane.append_ledger_event(JSONB, TEXT, TEXT)
  OWNER TO naeos_control_plane_function_owner;
ALTER FUNCTION naeos_control_plane.read_ledger_head()
  OWNER TO naeos_control_plane_function_owner;
ALTER FUNCTION naeos_control_plane.reconcile_execution(TEXT, JSONB)
  OWNER TO naeos_control_plane_function_owner;

REVOKE CREATE ON SCHEMA naeos_control_plane FROM naeos_control_plane_function_owner;
GRANT USAGE ON SCHEMA naeos_control_plane TO naeos_control_plane_function_owner;

-- Runtime can invoke the narrow functions but must never inherit their owner.
REVOKE naeos_control_plane_function_owner FROM naeos_control_plane_runtime;
REVOKE ALL ON SCHEMA naeos_control_plane FROM naeos_control_plane_function_owner;
GRANT USAGE ON SCHEMA naeos_control_plane TO naeos_control_plane_function_owner;

-- Fail migration if any privileged membership or unexpected direct table
-- privilege has been introduced.
DO $assert$
DECLARE
  v_owner_oid OID;
  v_runtime_oid OID;
BEGIN
  SELECT oid INTO STRICT v_owner_oid FROM pg_catalog.pg_roles
    WHERE rolname = 'naeos_control_plane_function_owner';
  SELECT oid INTO STRICT v_runtime_oid FROM pg_catalog.pg_roles
    WHERE rolname = 'naeos_control_plane_runtime';

  IF EXISTS (
    SELECT 1 FROM pg_catalog.pg_auth_members
    WHERE roleid = v_owner_oid OR member = v_owner_oid
  ) THEN
    RAISE EXCEPTION 'function-owner role must have no role memberships or members';
  END IF;

  IF EXISTS (
    SELECT 1 FROM pg_catalog.pg_auth_members
    WHERE roleid = v_owner_oid AND member = v_runtime_oid
  ) THEN
    RAISE EXCEPTION 'runtime must not be a member of function-owner role';
  END IF;

  IF NOT pg_catalog.has_table_privilege('naeos_control_plane_function_owner',
      'naeos_control_plane.ledger_events', 'SELECT')
     OR NOT pg_catalog.has_table_privilege('naeos_control_plane_function_owner',
      'naeos_control_plane.ledger_events', 'INSERT')
     OR NOT pg_catalog.has_table_privilege('naeos_control_plane_function_owner',
      'naeos_control_plane.ledger_head', 'SELECT')
     OR NOT pg_catalog.has_table_privilege('naeos_control_plane_function_owner',
      'naeos_control_plane.ledger_head', 'UPDATE') THEN
    RAISE EXCEPTION 'function-owner table privileges are incomplete';
  END IF;

  IF pg_catalog.has_table_privilege('naeos_control_plane_runtime',
      'naeos_control_plane.ledger_events', 'INSERT')
     OR pg_catalog.has_table_privilege('naeos_control_plane_runtime',
      'naeos_control_plane.ledger_head', 'SELECT')
     OR pg_catalog.has_table_privilege('naeos_control_plane_runtime',
      'naeos_control_plane.ledger_head', 'UPDATE') THEN
    RAISE EXCEPTION 'runtime has direct ledger mutation/head access';
  END IF;
END
$assert$;
