-- Persist explicit, issuer-qualified JWT subject to NAEOS agent bindings.
-- Apply only to isolated staging/CI after review. This migration is not applied by this PR.
-- Runtime receives SELECT only; binding lifecycle writes belong to a separately authorized
-- provisioning/control-plane administration path.
CREATE TABLE IF NOT EXISTS naeos_control_plane.principal_agent_bindings (
  binding_id TEXT PRIMARY KEY,
  issuer TEXT NOT NULL CHECK (length(btrim(issuer)) > 0),
  subject_id TEXT NOT NULL CHECK (length(btrim(subject_id)) > 0),
  client_id TEXT NOT NULL DEFAULT '',
  agent_id TEXT NOT NULL CHECK (length(btrim(agent_id)) > 0),
  status TEXT NOT NULL CHECK (status IN ('active', 'disabled', 'revoked')),
  valid_from TIMESTAMPTZ NOT NULL DEFAULT now(),
  valid_until TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (valid_until IS NULL OR valid_until > valid_from)
);

-- The 20261118000100 migration created the same table with the older
-- principal_kind/principal_id schema. Add the canonical subject/client
-- columns and preserve old rows before applying the newer index.
ALTER TABLE naeos_control_plane.principal_agent_bindings
  ADD COLUMN IF NOT EXISTS subject_id TEXT,
  ADD COLUMN IF NOT EXISTS client_id TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS binding_id TEXT,
  ADD COLUMN IF NOT EXISTS valid_from TIMESTAMPTZ NOT NULL DEFAULT now(),
  ADD COLUMN IF NOT EXISTS valid_until TIMESTAMPTZ;

DO $backfill$
BEGIN
  IF EXISTS (
    SELECT 1 FROM pg_catalog.pg_attribute
    WHERE attrelid = 'naeos_control_plane.principal_agent_bindings'::regclass
      AND attname = 'principal_id'
      AND attnum > 0
      AND NOT attisdropped
  ) THEN
    EXECUTE 'UPDATE naeos_control_plane.principal_agent_bindings
      SET subject_id = principal_id
      WHERE subject_id IS NULL';
    EXECUTE 'UPDATE naeos_control_plane.principal_agent_bindings
      SET binding_id = issuer || ''|'' || principal_kind || ''|'' ||
                       principal_id || ''|'' || agent_id
      WHERE binding_id IS NULL';
  END IF;
END
$backfill$;

ALTER TABLE naeos_control_plane.principal_agent_bindings
  ALTER COLUMN subject_id SET NOT NULL,
  ALTER COLUMN client_id SET NOT NULL,
  ALTER COLUMN binding_id SET NOT NULL,
  ALTER COLUMN valid_from SET NOT NULL;

-- A revoked binding remains immutable history. Permit a new binding_id for the
-- same issuer/subject/client tuple after revocation, while preventing two rows
-- for that tuple from being active concurrently. Disabled rows may be retained;
-- re-enabling one while another is active is rejected by this same index.
ALTER TABLE naeos_control_plane.principal_agent_bindings
  DROP CONSTRAINT IF EXISTS principal_agent_binding_identity_unique;
CREATE UNIQUE INDEX IF NOT EXISTS principal_agent_binding_one_active_identity
  ON naeos_control_plane.principal_agent_bindings (issuer, subject_id, client_id)
  WHERE status = 'active';

COMMENT ON TABLE naeos_control_plane.principal_agent_bindings IS
  'Explicit issuer + JWT sub + client_id to NAEOS agent bindings. Runtime is read-only; no token claim alone creates an agent binding. Revoked rows are retained as history; at most one active binding exists per principal tuple.';

ALTER TABLE naeos_control_plane.principal_agent_bindings ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON naeos_control_plane.principal_agent_bindings FROM PUBLIC, anon, authenticated, service_role;
GRANT SELECT ON naeos_control_plane.principal_agent_bindings TO naeos_control_plane_runtime;

DROP POLICY IF EXISTS principal_agent_bindings_runtime_read
  ON naeos_control_plane.principal_agent_bindings;
CREATE POLICY principal_agent_bindings_runtime_read
  ON naeos_control_plane.principal_agent_bindings
  FOR SELECT TO naeos_control_plane_runtime USING (TRUE);

DO $assert$
BEGIN
  IF NOT pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime',
    'naeos_control_plane.principal_agent_bindings',
    'SELECT'
  ) THEN
    RAISE EXCEPTION 'Control Plane runtime must be able to read principal-agent bindings';
  END IF;
  IF pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime',
    'naeos_control_plane.principal_agent_bindings',
    'INSERT'
  ) OR pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime',
    'naeos_control_plane.principal_agent_bindings',
    'UPDATE'
  ) OR pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime',
    'naeos_control_plane.principal_agent_bindings',
    'DELETE'
  ) THEN
    RAISE EXCEPTION 'Control Plane runtime must not mutate principal-agent bindings';
  END IF;
END
$assert$;
