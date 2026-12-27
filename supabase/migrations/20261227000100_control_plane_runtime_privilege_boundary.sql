-- Enforce the P0 runtime privilege boundary for the disposable CI probe.
-- Runtime may read canonical policy/grant/approval state but may not mutate
-- policy, grant, or approval tables directly.

REVOKE ALL ON TABLE
  naeos_control_plane.policy_versions,
  naeos_control_plane.active_policies,
  naeos_control_plane.grants,
  naeos_control_plane.approvals
FROM naeos_control_plane_runtime;

GRANT SELECT ON TABLE
  naeos_control_plane.policy_versions,
  naeos_control_plane.active_policies,
  naeos_control_plane.grants,
  naeos_control_plane.approvals
TO naeos_control_plane_runtime;

DO $assert$
BEGIN
  IF pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime', 'naeos_control_plane.policy_versions', 'INSERT'
  ) OR pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime', 'naeos_control_plane.active_policies', 'UPDATE'
  ) OR pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime', 'naeos_control_plane.grants', 'INSERT'
  ) OR pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime', 'naeos_control_plane.grants', 'UPDATE'
  ) OR pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime', 'naeos_control_plane.approvals', 'INSERT'
  ) OR pg_catalog.has_table_privilege(
    'naeos_control_plane_runtime', 'naeos_control_plane.approvals', 'UPDATE'
  ) THEN
    RAISE EXCEPTION 'runtime retains direct policy/grant/approval mutation privilege';
  END IF;
END
$assert$;
