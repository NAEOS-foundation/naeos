# NAEOS Control Plane Operations Runbook v1

- Status: operational procedure baseline; not a production deployment authorization
- Owner: NAEOS maintainers
- Last reviewed: 2026-12-27
- Applies to: NAEOS production Control Plane runtime introduced by the profiled-identity implementation
- Change authority: repository PR review plus separate environment/change approval

## 1. Operating principles

1. Treat Local, Staging, and Production as separate trust and persistence boundaries.
2. Select the environment explicitly. Never fall back from a failed environment to another database or identity profile.
3. A successful build, CI run, local demo, or staging probe is not production-readiness evidence.
4. Keep the Control Plane route set read-only except for the explicitly documented authorization-decision endpoint. Execution reconciliation remains unavailable until F-09 is closed.
5. Do not apply migrations, seed grants, enable an issuer profile, change credentials, or deploy without the required separate approval.
6. Never print or paste database URLs, bearer tokens, JWKS credentials, evidence-verifier tokens, or secret values into terminal transcripts, issues, PRs, or logs.
7. Treat an unavailable dependency as Unknown/Unavailable, never as an empty successful dataset.

## 2. Current operational boundary

The profiled-identity implementation provides:

- environment-target validation and TLS enforcement for the Control Plane database URL;
- verification of the dedicated least-privilege PostgreSQL runtime role and private schema compatibility;
- full ledger verification during startup;
- exact token profile ID/version selection from the embedded registry;
- JWKS warmup before the HTTP listener binds;
- liveness and readiness endpoints;
- authenticated, scope-gated read-only overview and decision endpoints;
- bounded HTTP server timeouts and graceful shutdown;
- no production reconciliation route.

The embedded token-profile registry is intentionally empty until issuer, audience, JWKS endpoint, signing algorithms, principal kind, and subject semantics are verified and ratified. Consequently, the production identity runtime must remain not-ready until an approved profile is supplied in a reviewed code change.

Current release blockers include F-09 reconciliation authorization and INV-04 execution-surface containment. PRs #1007, #1012, and #1013 are draft work and must not be treated as merged or deployed. Their CI status is scoped to the exact commit tested.

## 3. Environment contract

The runtime reads the following environment variables. Values must be injected by the deployment secret manager or protected runtime configuration, never committed.

| Variable | Purpose | Handling |
|---|---|---|
| `NAEOS_CONTROLPLANE_DATABASE_URL` | PostgreSQL connection URL | Secret; TLS required; environment target validated |
| `NAEOS_CONTROLPLANE_ENVIRONMENT` | Exact environment identity | Non-secret; must match the database target |
| `NAEOS_CONTROLPLANE_TOKEN_PROFILE_ID` | Exact embedded trusted profile ID | Non-secret identifier; profile must be ratified |
| `NAEOS_CONTROLPLANE_TOKEN_PROFILE_VERSION` | Exact positive profile version | Non-secret integer; must match embedded registry |
| `NAEOS_CONTROLPLANE_EVIDENCE_VERIFIER_URL` | Authoritative evidence verifier URL | Configure only when the verifier is approved |
| `NAEOS_CONTROLPLANE_EVIDENCE_VERIFIER_TOKEN` | Verifier service credential | Secret; only needed for verifier integration |
| `NAEOS_CONTROLPLANE_ADDR` | HTTP listen address | Bind to a private interface behind approved ingress |

The CLI may accept `--addr`; when omitted it reads `NAEOS_CONTROLPLANE_ADDR`, then defaults to `:8080`. Do not expose the service directly to the public internet. Put it behind an approved TLS-terminating ingress and network policy.

### Environment separation

- Local: disposable local PostgreSQL and local-only identity fixtures.
- Staging: isolated staging project/database `naeos.db`, its own runtime login and approved staging identity profile.
- Production: dedicated production database target, runtime login, identity profile, secret set, ingress and backup/restore evidence.
- No cross-environment fallback, shared login, shared token, or implicit database selection is permitted.

## 4. Pre-deployment gate

Run this sequence against an isolated local or staging environment only.

1. Pin the exact commit SHA under evaluation.
2. Confirm the PR is approved for the target environment and all required CI checks are green on that exact SHA.
3. Confirm DCO and repository policy checks.
4. Confirm the environment's database URL is TLS-protected and points to the expected isolated project.
5. Confirm the runtime login is a dedicated LOGIN role, inherits only `naeos_control_plane_runtime`, is not superuser, does not bypass RLS, and has no create/replication privileges.
6. Confirm schema compatibility and ledger integrity using the read-only preflight command.
7. Confirm the exact token profile ID/version exists in the embedded registry and has an approved provenance record.
8. Confirm JWKS warmup succeeds before serving traffic.
9. Confirm backup and restore evidence, rollback owner, incident contact, and change window.
10. Confirm all global production blockers are closed. If any required item is unknown, stop and record NO-GO.

Build and test commands:

```sh
go version
go build ./cmd/naeos
go test ./internal/controlplane ./internal/api ./internal/identity
```

Control Plane preflight (connects to the selected database but performs read-only checks; it does not migrate or mutate data):

```sh
naeos control-plane preflight
```

The preflight requires `NAEOS_CONTROLPLANE_DATABASE_URL` and `NAEOS_CONTROLPLANE_ENVIRONMENT`. Use only the explicitly approved local or staging environment during development. Do not run it against production as an exploratory check.

## 5. Startup and health verification

Start only after the pre-deployment gate passes:

```sh
naeos control-plane serve --addr 127.0.0.1:8080
```

For a deployed service, use the private interface and ingress configuration approved for that environment. Do not copy production secrets into a local shell history.

Probe semantics:

| Probe | Expected behavior | Operator interpretation |
|---|---|---|
| `GET /health/live` | HTTP 200 when process is alive | Process liveness only; not dependency readiness |
| `GET /health/ready` | HTTP 200 only after DB, schema, runtime role, identity and gateway are initialized and dependency probes pass | Readiness to receive traffic |
| `GET /api/control-plane/overview` | Authenticated bearer token with `control-plane:read`; verified ledger summary | Read-only operational overview |
| `GET /api/control-plane/decisions` | Same scope; bounded page size and ledger cursor | Read-only decision history |

Read API responses are marked `Cache-Control: no-store`. The overview and decisions endpoints are not public status endpoints. Do not place bearer credentials in URL query parameters.

A 200 liveness response with a 503 readiness response means the process is alive but must not receive traffic. A 503 from a read endpoint means the ledger is unavailable or failed verification; it must not be rendered as zero decisions.

## 6. Normal operations

### Start of shift

- Check deployment commit SHA and environment label.
- Check liveness and readiness separately.
- Confirm latest successful backup evidence from the approved backup system.
- Inspect error rate, request latency, database pool saturation, ledger verification, and identity/JWKS availability using the deployment's approved telemetry.
- Review recent authorization DENY and INDETERMINATE events for unexpected spikes.
- Record operator, timestamp, environment, and any deviation in the operations log.

### During operation

- Keep the service private behind approved ingress.
- Do not change issuer profiles, grants, policy versions, or database roles through ad-hoc SQL.
- Do not replay an invocation after an ambiguous result unless the stable invocation ID and replay store confirm that the operation is safe to retry.
- Preserve UNKNOWN execution states and provider observations. Do not infer success from a timeout.
- Do not manually alter ledger rows, ledger head, approval state, or replay-store contents.

### End of shift

- Record outstanding incidents, degraded dependencies, unresolved UNKNOWN outcomes, and pending changes.
- Verify no secret or personal data was copied into the operations log.
- Hand over active incidents with owner, next action, and evidence links.

## 7. Incident response

| Signal | Immediate action | Do not |
|---|---|---|
| Readiness 503 | Remove instance from traffic; inspect sanitized startup and dependency errors | Restart-loop or route traffic to another environment |
| Ledger verification failure | Stop serving; preserve logs and DB snapshot metadata; escalate to Control Plane maintainer | Repair ledger rows or reset ledger head manually |
| JWKS warmup/validation failure | Keep service not-ready; verify approved issuer/profile and network reachability | Add an unverified key, issuer, audience, or algorithm |
| Database role/schema mismatch | Stop startup; compare approved migration and role evidence | Grant broad privileges or run migrations ad hoc |
| Authorization DENY spike | Preserve event IDs and correlation IDs; check policy/grant change history | Disable authorization middleware |
| Replay conflict | Preserve invocation ID and durable replay evidence; investigate the original outcome | Generate a new invocation ID to bypass replay protection |
| Unknown provider outcome | Keep outcome UNKNOWN until authoritative evidence is independently verified | Mark committed or not-committed based only on a timeout |
| Suspected credential exposure | Revoke/rotate through the secret manager and incident procedure; preserve evidence | Paste the exposed value into a ticket or chat |

Incident record minimum fields: incident ID, severity, environment, first observed UTC timestamp, affected commit, correlation/request IDs, impact, evidence references, containment action, owner, next update, and closure criteria.

## 8. Rollback and recovery

1. Declare the incident/change and freeze unrelated releases.
2. Identify the last known-good commit and deployment receipt for the same environment.
3. Confirm rollback compatibility with the currently deployed schema and immutable ledger contract.
4. Roll back the application artifact through the approved deployment platform; do not reverse ledger events or delete audit records.
5. If a schema migration has occurred, use the separately reviewed forward-recovery or restore procedure. Do not assume a destructive down migration is safe.
6. Restore data only from a verified backup under the approved recovery plan. Record backup ID, restore point, integrity result, and approver.
7. Re-run role/schema/ledger checks and health probes before returning traffic.
8. Close only after the cause, impact, evidence, and preventive action are documented.

No backup, restore, migration, rollback, or production deployment is performed by this runbook itself.

## 9. Security and change control

- All changes to token profiles, authorization contracts, SQL migrations, runtime privileges, ingress, or secret references require a reviewed PR and explicit environment approval.
- Keep secrets out of Git, CI artifacts, logs, command arguments, and issue comments.
- Keep production and staging credentials separate.
- Use least-privilege database roles and deny runtime DDL.
- Preserve append-only ledger and evidence records.
- Require stable invocation IDs and durable replay protection on direct CLI execution paths.
- Keep native Go plugins disabled unless a separately approved threat model and deployment boundary exist; native plugins execute in-process and are not OS-isolated.
- Treat WASM host imports, plugin lifecycle, egress/SSRF controls, and ingress controls as explicit security work items, not implied guarantees.

## 10. Production go/no-go checklist

A production release is NO-GO unless every applicable item is evidenced:

- [ ] Exact release commit, CI, DCO, dependency/security scans and release artifacts verified.
- [ ] F-01 trusted identity profile has authoritative issuer/audience/JWKS/algorithm/principal evidence and explicit ratification.
- [ ] Grant provisioning and legacy identity mapping/backfill design approved; no inferred principal mappings.
- [ ] R-01/R-02 SQL and output contract ratification complete.
- [ ] R-03/R-04 isolated snapshot approval and execution evidence complete, if applicable.
- [ ] F-09 operator grant, distinct approver, durable decisions, atomic approval consumption and reconciliation tests complete.
- [ ] INV-04 execution-surface inventory and containment evidence complete, including residual plugin/WASM/egress/ingress boundaries.
- [ ] Dedicated production database login, runtime grants, TLS, schema and ledger verification pass.
- [ ] Backup and restore drill evidence, RPO/RTO and recovery owner approved.
- [ ] Ingress, rate limits, network policy, TLS, alert routing and telemetry verified.
- [ ] Load, soak, failure-injection and graceful-shutdown tests meet approved SLOs.
- [ ] Incident owner, escalation path, change window and rollback/forward-recovery plan confirmed.
- [ ] Explicit production cutover authorization recorded by the authorized owner.

Current known disposition at this runbook revision: **NO-GO**. The trusted identity profile registry is intentionally empty; F-09 and INV-04 remain open; draft PRs are not deployment evidence.

## 11. Change record

Every operational change records: change ID, PR, exact commit SHA, environment, risk classification, reviewer/approver, pre-check evidence, deployment receipt, post-check evidence, rollback point, and outcome.

**Architecture Drives Engineering.**
