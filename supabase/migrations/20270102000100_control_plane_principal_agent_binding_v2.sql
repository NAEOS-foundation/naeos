-- Copyright 2027 NAEOS contributors
-- SPDX-License-Identifier: Apache-2.0
--
-- Principal-to-agent binding persistence v2.
-- This migration is repository-only until separately reviewed and approved.
-- It deliberately grants the runtime role read-only access; provisioning and
-- lifecycle mutation require a separately authorized administrative path.

CREATE TABLE naeos_control_plane.principal_agent_binding_revisions (
  binding_id UUID NOT NULL,
  revision BIGINT NOT NULL CHECK (revision > 0),
  canonical_binding_id TEXT NOT NULL CHECK (canonical_binding_id LIKE 'naeos-principal:v2:%'),
  issuer TEXT NOT NULL CHECK (issuer <> '' AND issuer = btrim(issuer)),
  audience TEXT NOT NULL CHECK (audience <> '' AND audience = btrim(audience)),
  token_profile_id TEXT NOT NULL CHECK (token_profile_id <> '' AND token_profile_id = btrim(token_profile_id)),
  principal_kind TEXT NOT NULL CHECK (principal_kind <> '' AND principal_kind = btrim(principal_kind)),
  subject_id TEXT NOT NULL CHECK (subject_id <> '' AND subject_id = btrim(subject_id)),
  client_id TEXT NOT NULL DEFAULT '' CHECK (client_id = btrim(client_id)),
  profile_version_at_bind BIGINT NOT NULL CHECK (profile_version_at_bind > 0),
  agent_id TEXT NOT NULL CHECK (agent_id <> '' AND agent_id = btrim(agent_id)),
  status TEXT NOT NULL CHECK (status IN ('active', 'disabled', 'revoked')),
  effective_from TIMESTAMPTZ NOT NULL,
  expires_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  evidence_ref TEXT NOT NULL CHECK (evidence_ref <> '' AND evidence_ref <> 'latest'),
  evidence_digest TEXT NOT NULL CHECK (evidence_digest ~ '^sha256:[0-9a-f]{64}$'),
  operation_id TEXT NOT NULL CHECK (operation_id <> ''),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (binding_id, revision),
  UNIQUE (operation_id),
  CHECK (expires_at IS NULL OR expires_at > effective_from),
  CHECK ((status = 'revoked' AND revoked_at IS NOT NULL) OR
         (status IN ('active', 'disabled') AND revoked_at IS NULL))
);

CREATE INDEX principal_agent_binding_revision_identity_idx
  ON naeos_control_plane.principal_agent_binding_revisions
    (issuer, audience, token_profile_id, principal_kind, subject_id, client_id, revision DESC);

CREATE TABLE naeos_control_plane.principal_agent_bindings_current (
  binding_id UUID PRIMARY KEY,
  revision BIGINT NOT NULL,
  canonical_binding_id TEXT NOT NULL CHECK (canonical_binding_id LIKE 'naeos-principal:v2:%'),
  issuer TEXT NOT NULL,
  audience TEXT NOT NULL,
  token_profile_id TEXT NOT NULL,
  principal_kind TEXT NOT NULL,
  subject_id TEXT NOT NULL,
  client_id TEXT NOT NULL DEFAULT '',
  profile_version_at_bind BIGINT NOT NULL CHECK (profile_version_at_bind > 0),
  agent_id TEXT NOT NULL CHECK (agent_id <> '' AND agent_id = btrim(agent_id)),
  status TEXT NOT NULL CHECK (status IN ('active', 'disabled', 'revoked')),
  effective_from TIMESTAMPTZ NOT NULL,
  expires_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  evidence_ref TEXT NOT NULL,
  evidence_digest TEXT NOT NULL CHECK (evidence_digest ~ '^sha256:[0-9a-f]{64}$'),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  FOREIGN KEY (binding_id, revision)
    REFERENCES naeos_control_plane.principal_agent_binding_revisions (binding_id, revision),
  CHECK (issuer <> '' AND issuer = btrim(issuer)),
  CHECK (audience <> '' AND audience = btrim(audience)),
  CHECK (token_profile_id <> '' AND token_profile_id = btrim(token_profile_id)),
  CHECK (principal_kind <> '' AND principal_kind = btrim(principal_kind)),
  CHECK (subject_id <> '' AND subject_id = btrim(subject_id)),
  CHECK (client_id = btrim(client_id)),
  CHECK (expires_at IS NULL OR expires_at > effective_from),
  CHECK ((status = 'revoked' AND revoked_at IS NOT NULL) OR
         (status IN ('active', 'disabled') AND revoked_at IS NULL))
);

CREATE UNIQUE INDEX principal_agent_binding_one_active_principal
  ON naeos_control_plane.principal_agent_bindings_current
    (issuer, audience, token_profile_id, principal_kind, subject_id, client_id)
  WHERE status = 'active';

CREATE UNIQUE INDEX principal_agent_binding_one_active_agent
  ON naeos_control_plane.principal_agent_bindings_current (agent_id)
  WHERE status = 'active';

CREATE TABLE naeos_control_plane.principal_agent_binding_events (
  event_id UUID PRIMARY KEY,
  operation_id TEXT NOT NULL UNIQUE CHECK (operation_id <> ''),
  binding_id UUID NOT NULL,
  revision BIGINT NOT NULL CHECK (revision > 0),
  canonical_binding_id TEXT NOT NULL,
  operation_type TEXT NOT NULL CHECK (operation_type IN
    ('provision', 'disable', 'reactivate', 'revoke', 'replace')),
  prior_status TEXT CHECK (prior_status IS NULL OR prior_status IN ('active', 'disabled', 'revoked')),
  resulting_status TEXT NOT NULL CHECK (resulting_status IN ('active', 'disabled', 'revoked')),
  actor_principal_id TEXT NOT NULL CHECK (actor_principal_id <> ''),
  verifier_principal_id TEXT NOT NULL DEFAULT '',
  approver_principal_id TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL CHECK (reason <> ''),
  policy_version TEXT NOT NULL CHECK (policy_version <> ''),
  evidence_ref TEXT NOT NULL CHECK (evidence_ref <> '' AND evidence_ref <> 'latest'),
  evidence_digest TEXT NOT NULL CHECK (evidence_digest ~ '^sha256:[0-9a-f]{64}$'),
  occurred_at TIMESTAMPTZ NOT NULL,
  FOREIGN KEY (binding_id, revision)
    REFERENCES naeos_control_plane.principal_agent_binding_revisions (binding_id, revision)
);

CREATE INDEX principal_agent_binding_events_binding_idx
  ON naeos_control_plane.principal_agent_binding_events (binding_id, revision);

CREATE FUNCTION naeos_control_plane.reject_principal_binding_history_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $function$
BEGIN
  RAISE EXCEPTION 'principal-agent binding revisions and events are append-only';
END
$function$;

CREATE TRIGGER principal_agent_binding_revisions_immutable
  BEFORE UPDATE OR DELETE ON naeos_control_plane.principal_agent_binding_revisions
  FOR EACH ROW EXECUTE FUNCTION naeos_control_plane.reject_principal_binding_history_mutation();

CREATE TRIGGER principal_agent_binding_events_immutable
  BEFORE UPDATE OR DELETE ON naeos_control_plane.principal_agent_binding_events
  FOR EACH ROW EXECUTE FUNCTION naeos_control_plane.reject_principal_binding_history_mutation();

ALTER TABLE naeos_control_plane.principal_agent_binding_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE naeos_control_plane.principal_agent_bindings_current ENABLE ROW LEVEL SECURITY;
ALTER TABLE naeos_control_plane.principal_agent_binding_events ENABLE ROW LEVEL SECURITY;

CREATE POLICY principal_agent_binding_revisions_runtime_read
  ON naeos_control_plane.principal_agent_binding_revisions
  FOR SELECT TO naeos_control_plane_runtime USING (TRUE);
CREATE POLICY principal_agent_bindings_current_runtime_read
  ON naeos_control_plane.principal_agent_bindings_current
  FOR SELECT TO naeos_control_plane_runtime USING (TRUE);
CREATE POLICY principal_agent_binding_events_runtime_read
  ON naeos_control_plane.principal_agent_binding_events
  FOR SELECT TO naeos_control_plane_runtime USING (TRUE);

REVOKE ALL ON naeos_control_plane.principal_agent_binding_revisions FROM PUBLIC, anon, authenticated, service_role;
REVOKE ALL ON naeos_control_plane.principal_agent_bindings_current FROM PUBLIC, anon, authenticated, service_role;
REVOKE ALL ON naeos_control_plane.principal_agent_binding_events FROM PUBLIC, anon, authenticated, service_role;
GRANT SELECT ON naeos_control_plane.principal_agent_binding_revisions TO naeos_control_plane_runtime;
GRANT SELECT ON naeos_control_plane.principal_agent_bindings_current TO naeos_control_plane_runtime;
GRANT SELECT ON naeos_control_plane.principal_agent_binding_events TO naeos_control_plane_runtime;


-- A current projection may reference only the exact immutable revision whose
-- identity, lifecycle state, validity window, and evidence fields it exposes.
CREATE FUNCTION naeos_control_plane.enforce_principal_binding_projection_revision()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $function$
DECLARE
  v_revision naeos_control_plane.principal_agent_binding_revisions%ROWTYPE;
BEGIN
  SELECT * INTO STRICT v_revision
  FROM naeos_control_plane.principal_agent_binding_revisions
  WHERE binding_id = NEW.binding_id AND revision = NEW.revision;

  IF NEW.canonical_binding_id IS DISTINCT FROM v_revision.canonical_binding_id
     OR NEW.issuer IS DISTINCT FROM v_revision.issuer
     OR NEW.audience IS DISTINCT FROM v_revision.audience
     OR NEW.token_profile_id IS DISTINCT FROM v_revision.token_profile_id
     OR NEW.principal_kind IS DISTINCT FROM v_revision.principal_kind
     OR NEW.subject_id IS DISTINCT FROM v_revision.subject_id
     OR NEW.client_id IS DISTINCT FROM v_revision.client_id
     OR NEW.profile_version_at_bind IS DISTINCT FROM v_revision.profile_version_at_bind
     OR NEW.agent_id IS DISTINCT FROM v_revision.agent_id
     OR NEW.status IS DISTINCT FROM v_revision.status
     OR NEW.effective_from IS DISTINCT FROM v_revision.effective_from
     OR NEW.expires_at IS DISTINCT FROM v_revision.expires_at
     OR NEW.revoked_at IS DISTINCT FROM v_revision.revoked_at
     OR NEW.evidence_ref IS DISTINCT FROM v_revision.evidence_ref
     OR NEW.evidence_digest IS DISTINCT FROM v_revision.evidence_digest THEN
    RAISE EXCEPTION 'current binding projection does not match immutable revision';
  END IF;

  IF TG_OP = 'UPDATE' THEN
    IF NEW.binding_id IS DISTINCT FROM OLD.binding_id
       OR NEW.revision <> OLD.revision + 1 THEN
      RAISE EXCEPTION 'binding projection update must advance exactly one revision';
    END IF;
  ELSIF NEW.revision <> 1 THEN
    RAISE EXCEPTION 'initial binding projection must start at revision one';
  END IF;
  RETURN NEW;
END
$function$;

CREATE TRIGGER principal_agent_binding_projection_revision_guard
  BEFORE INSERT OR UPDATE ON naeos_control_plane.principal_agent_bindings_current
  FOR EACH ROW EXECUTE FUNCTION naeos_control_plane.enforce_principal_binding_projection_revision();

-- A binding revision cannot commit unless its corresponding immutable
-- lifecycle event is present in the same transaction.
CREATE FUNCTION naeos_control_plane.require_principal_binding_lifecycle_event()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $function$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM naeos_control_plane.principal_agent_binding_events
    WHERE operation_id = NEW.operation_id
      AND binding_id = NEW.binding_id
      AND revision = NEW.revision
      AND canonical_binding_id = NEW.canonical_binding_id
      AND resulting_status = NEW.status
      AND evidence_ref = NEW.evidence_ref
      AND evidence_digest = NEW.evidence_digest
  ) THEN
    RAISE EXCEPTION 'binding revision requires matching lifecycle event in the same transaction';
  END IF;
  RETURN NULL;
END
$function$;

CREATE CONSTRAINT TRIGGER principal_agent_binding_revision_requires_event
  AFTER INSERT ON naeos_control_plane.principal_agent_binding_revisions
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION naeos_control_plane.require_principal_binding_lifecycle_event();

REVOKE ALL ON FUNCTION naeos_control_plane.reject_principal_binding_history_mutation() FROM PUBLIC, anon, authenticated, service_role;
REVOKE ALL ON FUNCTION naeos_control_plane.enforce_principal_binding_projection_revision() FROM PUBLIC, anon, authenticated, service_role;
REVOKE ALL ON FUNCTION naeos_control_plane.require_principal_binding_lifecycle_event() FROM PUBLIC, anon, authenticated, service_role;

COMMENT ON TABLE naeos_control_plane.principal_agent_binding_revisions IS
  'Immutable versioned history for six-part canonical principal-to-agent bindings; profile version is provenance, not key material.';
COMMENT ON TABLE naeos_control_plane.principal_agent_bindings_current IS
  'Current binding projection; active principal and agent identities are each unique.';
COMMENT ON TABLE naeos_control_plane.principal_agent_binding_events IS
  'Append-only lifecycle evidence index. The referenced immutable evidence object must be verified by the application.';
