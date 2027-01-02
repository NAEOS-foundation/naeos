-- Additive canonical principal-to-agent binding persistence.
-- Apply only through the separately approved migration workflow. This file is
-- intentionally not executed against staging or production by this change.

CREATE TABLE naeos_control_plane.principal_agent_bindings (
  binding_id TEXT PRIMARY KEY,
  issuer TEXT NOT NULL CHECK (issuer <> ''),
  audience TEXT NOT NULL CHECK (audience <> ''),
  token_profile_id TEXT NOT NULL CHECK (token_profile_id <> ''),
  profile_version_at_binding BIGINT NOT NULL CHECK (profile_version_at_binding > 0),
  principal_kind TEXT NOT NULL CHECK (principal_kind IN ('human', 'service', 'workload')),
  subject_id TEXT NOT NULL CHECK (subject_id <> ''),
  client_id TEXT NOT NULL DEFAULT '',
  agent_id TEXT NOT NULL CHECK (agent_id <> ''),
  status TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'revoked')),
  version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at TIMESTAMPTZ,
  CONSTRAINT principal_agent_binding_revocation_consistency
    CHECK ((status = 'revoked' AND revoked_at IS NOT NULL) OR
           (status <> 'revoked' AND revoked_at IS NULL))
);

-- Profile version is provenance, not part of the stable identity key.
-- A principal may bind to multiple agents; only one active/suspended row may
-- exist for a given stable principal key and exact agent target.
CREATE UNIQUE INDEX principal_agent_bindings_live_unique
  ON naeos_control_plane.principal_agent_bindings (
    issuer, audience, token_profile_id, principal_kind, subject_id, client_id, agent_id
  )
  WHERE status IN ('active', 'suspended');

CREATE INDEX principal_agent_bindings_principal_idx
  ON naeos_control_plane.principal_agent_bindings (
    issuer, audience, token_profile_id, principal_kind, subject_id, client_id
  );

ALTER TABLE naeos_control_plane.principal_agent_bindings ENABLE ROW LEVEL SECURITY;

CREATE POLICY principal_agent_bindings_runtime_read
  ON naeos_control_plane.principal_agent_bindings
  FOR SELECT TO naeos_control_plane_runtime USING (TRUE);

REVOKE ALL ON TABLE naeos_control_plane.principal_agent_bindings
  FROM PUBLIC, anon, authenticated, service_role;
GRANT SELECT ON TABLE naeos_control_plane.principal_agent_bindings
  TO naeos_control_plane_runtime;
