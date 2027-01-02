-- Copyright 2027 NAEOS contributors
-- SPDX-License-Identifier: Apache-2.0
--
-- Immutable PostgreSQL evidence revisions for principal-agent binding v2.
-- Repository-only migration; never apply to staging or production without separate approval.

CREATE TABLE naeos_control_plane.principal_agent_binding_evidence_revisions (
  evidence_ref TEXT PRIMARY KEY
    CHECK (evidence_ref <> '' AND evidence_ref <> 'latest'),
  binding_id UUID NOT NULL,
  binding_revision BIGINT NOT NULL CHECK (binding_revision > 0),
  payload_canonical BYTEA NOT NULL CHECK (octet_length(payload_canonical) > 0),
  digest TEXT NOT NULL CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (evidence_ref, digest),
  UNIQUE (binding_id, binding_revision)
);

ALTER TABLE naeos_control_plane.principal_agent_binding_revisions
  ADD CONSTRAINT principal_agent_binding_revision_exact_evidence_fk
  FOREIGN KEY (evidence_ref, evidence_digest)
  REFERENCES naeos_control_plane.principal_agent_binding_evidence_revisions
    (evidence_ref, digest)
  ON UPDATE RESTRICT ON DELETE RESTRICT;

ALTER TABLE naeos_control_plane.principal_agent_binding_events
  ADD CONSTRAINT principal_agent_binding_event_exact_evidence_fk
  FOREIGN KEY (evidence_ref, evidence_digest)
  REFERENCES naeos_control_plane.principal_agent_binding_evidence_revisions
    (evidence_ref, digest)
  ON UPDATE RESTRICT ON DELETE RESTRICT;

CREATE FUNCTION naeos_control_plane.enforce_binding_evidence_identity()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $function$
DECLARE
  v_evidence_binding_id UUID;
  v_evidence_revision BIGINT;
BEGIN
  SELECT binding_id, binding_revision
    INTO v_evidence_binding_id, v_evidence_revision
  FROM naeos_control_plane.principal_agent_binding_evidence_revisions
  WHERE evidence_ref = NEW.evidence_ref AND digest = NEW.evidence_digest;

  IF NOT FOUND
     OR v_evidence_binding_id IS DISTINCT FROM NEW.binding_id
     OR v_evidence_revision IS DISTINCT FROM NEW.revision THEN
    RAISE EXCEPTION 'binding revision must reference evidence for the exact binding ID and revision';
  END IF;
  RETURN NEW;
END
$function$;

CREATE TRIGGER principal_agent_binding_revision_evidence_identity
  BEFORE INSERT ON naeos_control_plane.principal_agent_binding_revisions
  FOR EACH ROW EXECUTE FUNCTION naeos_control_plane.enforce_binding_evidence_identity();

CREATE FUNCTION naeos_control_plane.reject_principal_binding_evidence_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $function$
BEGIN
  RAISE EXCEPTION 'principal-agent binding evidence revisions are immutable';
END
$function$;

CREATE TRIGGER principal_agent_binding_evidence_immutable
  BEFORE UPDATE OR DELETE ON naeos_control_plane.principal_agent_binding_evidence_revisions
  FOR EACH ROW EXECUTE FUNCTION naeos_control_plane.reject_principal_binding_evidence_mutation();

CREATE TRIGGER principal_agent_binding_evidence_no_truncate
  BEFORE TRUNCATE ON naeos_control_plane.principal_agent_binding_evidence_revisions
  FOR EACH STATEMENT EXECUTE FUNCTION naeos_control_plane.reject_principal_binding_evidence_mutation();

ALTER TABLE naeos_control_plane.principal_agent_binding_evidence_revisions
  ENABLE ROW LEVEL SECURITY;

CREATE POLICY principal_agent_binding_evidence_runtime_read
  ON naeos_control_plane.principal_agent_binding_evidence_revisions
  FOR SELECT TO naeos_control_plane_runtime USING (TRUE);

REVOKE ALL ON naeos_control_plane.principal_agent_binding_evidence_revisions
  FROM PUBLIC, anon, authenticated, service_role;
GRANT SELECT ON naeos_control_plane.principal_agent_binding_evidence_revisions
  TO naeos_control_plane_runtime;
REVOKE ALL ON FUNCTION naeos_control_plane.enforce_binding_evidence_identity()
  FROM PUBLIC, anon, authenticated, service_role;
REVOKE ALL ON FUNCTION naeos_control_plane.reject_principal_binding_evidence_mutation()
  FROM PUBLIC, anon, authenticated, service_role;

COMMENT ON TABLE naeos_control_plane.principal_agent_binding_evidence_revisions IS
  'Immutable exact-revision evidence payloads; payload_canonical is RFC 8785 UTF-8 JSON and digest is SHA-256 over those bytes.';
