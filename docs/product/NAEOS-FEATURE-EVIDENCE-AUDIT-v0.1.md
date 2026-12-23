# NAEOS Feature Evidence Audit v0.1

**Document ID:** NAEOS-PROD-AUD-001  
**Status:** Working audit — static source and test-path inspection; not release acceptance  
**Audit date:** 2026-12-23  
**Audited repositories:** NAEOS Core and NAEOS Intelligence  
**Core baseline:** c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d (delta-reviewed from e6b3a28a31c1028de44c8cfa6b2134246c08bf71)  
**Intelligence baseline:** 42693b89599595a4e4ba5818b2e1ff9c84c60a1c



## Current-head delta review (2026-12-23)

Core was rechecked against `c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d` after the Kenari Model Lab and inventory merges. The bounded comparison from the prior Core snapshot `e6b3a28a31c1028de44c8cfa6b2134246c08bf71` contains only isolated Kenari experiment/client files and Kenari-specific workflows/tests; it contains no changes to the Core product implementation paths assessed in this registry. The additional delta from `ff1a37325dcf178ffc5822fb8ce32855fea9b0af` to `c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d` is limited to the manual-only model-inventory workflow and its isolated Model Lab test update merged in PR #984. Therefore the feature classifications below remain unchanged by this delta. This is a bounded repository-diff review, not a fresh full-source audit or release acceptance. NAEOS Intelligence remains pinned to `42693b89599595a4e4ba5818b2e1ff9c84c60a1c`; no newer Intelligence head was inspected in this pass.

## 1. Audit method

This pass inspected repository trees, selected implementation files, related test files, architecture/specification documents and the draft registry PR. It did not execute local tests, integration suites, fuzzing, deployments or production operations. CI status is reported separately and must be refreshed before acceptance.

Evidence classes:
- **S** — implementation source exists.
- **T** — relevant test source exists; presence does not mean the test was run or passed.
- **D** — design/architecture/specification evidence.
- **C** — current-head CI or runtime evidence. No C-class release conclusion is made in this static pass.

## 2. Feature-by-feature evidence

| ID | Feature | Source evidence | Test evidence | Audit conclusion / gap |
|---|---|---|---|---|
| NCF-001 | Specification and NEIR | internal/specification/parser/, internal/specification/normalizer/, internal/neir/builder/, internal/neir/model/ | parser, normalizer, builder and model tests; fuzz tests | Partial. Parsing/model/validation exists, but deterministic canonical digest and complete requirement provenance are not established by sampled evidence. |
| NCF-002 | Validation | internal/neir/validator/, internal/schemaregistry/, internal/configschema/, CLI validation command | validator tests/fuzz tests and schema tests | Implemented bounded validation. Confirm all critical unknown/indeterminate outcomes fail the release gate and trace to versioned rule IDs. |
| NCF-003 | Policy and authorization | internal/governance/control/control.go, internal/governance/policy/evaluator.go, internal/controlplane/authorization_decision_service.go | control, evaluator, decision-service and indeterminate-boundary tests | Implemented bounded deterministic policy paths. Distinguish standalone governance/control, repository-backed Control Plane and demo compositions; they are not one interchangeable implementation. |
| NCF-004 | Identity and canonical principal | internal/identity/token_profile.go, internal/api/identity_adapter.go, internal/controlplane/production_auth.go | token-profile and profiled-adapter tests | Partial. Profile registry and ProfiledJWKSValidator exist, but production Control Plane ConfigureIdentity still constructs the legacy single-issuer api.NewJWKSValidator; it does not use the profiled adapter or profile-derived canonical principal. |
| NCF-005 | Agent-neutral compiler | internal/compiler/compiler.go, internal/compiler/adapters/ | compiler, adapter, fuzz and benchmark tests | Implemented bounded adapter/compiler surface. Verify generated output determinism and preservation of all constraints per target before broader acceptance. |
| NCF-006 | Runtime gateway | internal/runtime/gateway/gateway.go, cmd/naeos/runtime_cmd.go, cmd/naeos/agent_request_cmd.go, cmd/naeos/runtime_bridge_cmd.go | gateway, adapter, observation, replay and durable replay-store tests | Implemented bounded gateway. Caller map records different revalidation, replay and observation/persistence configuration by entrypoint. Complete bypass inventory and entrypoint-specific tests remain required. |
| NCF-007 | Action lifecycle and execution ledger | internal/actionledger/model/lifecycle.go, internal/actionledger/model/reducer.go | lifecycle, reducer and reliability tests | Prototype / experimental. Package explicitly says side-effect-free; it does not persist state, authorize or dispatch. Not a production durable invocation ledger. |
| NCF-008 | Control-plane evidence and audit | internal/controlplane/ledger.go, internal/controlplane/postgres_ledger.go, internal/controlplane/production_runtime.go, internal/audit/ | ledger, PostgreSQL ledger, repository and integration tests | Implemented bounded durable control-plane event ledger. Do not conflate this with NCF-007's missing durable action-invocation lifecycle store. |
| NCF-009 | Independent evidence verification | internal/controlplane/evidence_verifier_service.go, HTTP source and replay-guard implementations | service, HTTP, source, replay and PostgreSQL integration tests | Implemented bounded verifier path. Production acceptance still depends on authoritative source trust, durable replay guard configuration and route/operator authority controls. |
| NCF-010 | Handoff contracts | docs/PHASE-4.3-AGENT-HANDOFF-CONTRACT.md, experiments/handoff-governance/ | experiment probes and fixtures | Prototype / experimental. Need supported-version contract, provenance validation, receiving-boundary reauthorization and maintained compatibility tests. |
| NCF-011 | Intelligence classification/planning/orchestration | Intelligence internal/intelligence/classifier/, planner/, orchestrator/ | package tests and API tests exist in tree | Implemented bounded read-only MVP. Model output remains a proposal, not execution authority. |
| NCF-012 | Repository/issue/PR context | Intelligence internal/github/, internal/intelligence/context/ | connector/context tests in tree | Implemented bounded read-only connector surface. Refresh against current Intelligence main and verify source provenance, scopes, and error handling. |
| NCF-013 | Plugins, SDK and MCP | Core internal/pluginhost/, internal/pluginsdk/, internal/mcp/ | adapter and workflow tests in tree | Implemented bounded extension surface. Each integration still needs its own side-effect class, capability allowlist and contract evidence. |
| NCF-014 | CI/CD and release automation | Core internal/cicd/, .github/workflows/ | workflow and package tests | Implemented bounded automation surface. This audit did not establish all release gates passing on current head. |
| NCF-015 | Observability and telemetry | Core internal/observability/, internal/telemetry/, internal/events/ | package tests in tree | Implemented bounded telemetry. Telemetry must remain distinct from authoritative audit evidence. |
| NCF-016 | Compliance/security/SBOM | Core internal/compliance/, internal/security/, internal/sbom/ | package/security workflow tests | Implemented bounded security tooling. Not a regulatory certification or assurance attestation. |
| NCF-017 | Cloud/infrastructure adapters | Core internal/cloud/, internal/helm/, internal/airgap/ | adapter and deployment tests in tree | Implemented bounded adapter surface. Provider-specific least privilege, rollback and health acceptance remain deployment-specific. |
| NCF-018 | Tenant and enterprise identity | Core internal/multitenant/, internal/supabase/, identity ADRs | package tests in tree | Partial. Tenant binding and cross-service identity semantics remain separate, explicit acceptance gates. |
| NCF-019 | NEVD | No matching merged Core compiler implementation path found in inspected tree | No NEVD compiler test path found | Not evidenced as an implemented Core compiler. Dataset foundation is not compiler implementation. |
| NCF-020 | Governance dashboard | Core internal/dashboard/, cmd/naeos/dashboard_cmd.go | dashboard tests and demo evidence | Partial. Need prove current source-backed status, freshness, role-scoped access, redaction and no false readiness. |
| NCF-021 | Knowledge/context retrieval | Intelligence internal/intelligence/context/; Core internal/knowledge/ | package tests in tree | Partial. Generalized source-level authorization, freshness and provenance across retrieval backends remain unproven. |
| NCF-022 | Benchmark/evaluation harness | Core internal/benchmark/, internal/testrunner/ | benchmark and test-runner tests | Implemented bounded harness. Dataset/version reproducibility and explicit acceptance thresholds are required per benchmark. |
| NCF-023 | Intelligence API lifecycle | Intelligence internal/httpapi/, api/openapi.yaml | HTTP API, auth, lifecycle and contract tests | Implemented bounded read-only API. Deployment IAM, live issuer/JWKS validation, database role separation and retention remain deployment acceptance gates. |

## 3. High-priority findings

### F-01 — Production identity is not using the profile adapter (P0)

internal/api/identity_adapter.go provides ProfiledJWKSValidator and canonical-principal resolution. However, internal/controlplane/production_auth.go ConfigureIdentity constructs api.NewJWKSValidator(cfg.Issuer, cfg.Audience, cfg.JWKSURL) and stores it as productionTokenValidator. ProductionIdentityConfig contains only issuer, audience and JWKS URL. The architecture document explicitly records this integration gap.

**Impact:** the production Control Plane does not yet enforce the versioned profile registry or profile-derived principal kind. Do not mark NCF-004 complete.

**Required proof:** production composition uses the profile registry adapter; canonical principal is issuer-qualified and server-derived; issuer/audience/algorithm/expiry/client semantics/key rotation and revocation tests pass; route authorization and audit attribution are reviewed.

### F-02 — Action lifecycle prototype is not a durable invocation ledger (P0)

internal/actionledger/model/lifecycle.go explicitly identifies the package as a side-effect-free prototype. It validates a state graph but does not persist state or dispatch actions. The durable Control Plane PostgreSQL ledger stores control-plane events, and must not be represented as automatically satisfying the separate invocation-ledger contract.

**Impact:** NCF-007 remains Prototype / experimental.

**Required proof:** durable invocation aggregate and append-only lifecycle events; transactionally scoped idempotency; concurrency control across replicas; restart recovery; UNKNOWN reconciliation; authoritative observation binding; failure-injection integration tests.

### F-03 — Runtime guarantees differ by entrypoint (P0)

The caller map identifies distinct compositions:
- runtime exec: required revalidation, but no durable replay store configured in the documented command path.
- agent request: replay protection, with process-local default and optional durable --replay-db.
- runtime bridge: replay protection, filesystem observer and durable evidence reconciliation.
- evidence log: required revalidation but no replay protection; evidence append is a follow-on operation.

**Impact:** "all runtime paths are protected identically" is not a supportable claim.

**Required proof:** enumerate every command, API, worker, plugin and provider entrypoint; identify policy evaluator, final-boundary revalidation, replay store, observer, evidence sink and failure behavior for each; add negative bypass tests.

### F-04 — Reconciliation route has an operator-authority gap (P0)

The identity architecture states that the production handler registers an execution reconciliation route guarded by an evidence verifier and token scope, but does not establish a separate persisted operator-authority decision or profiled canonical-principal attribution.

**Impact:** do not rely on or enable operational reconciliation until separately reviewed operator authorization and attribution requirements are met.

**Required proof:** independent persisted operator authority, canonical principal attribution, action-bound approval, durable audit and explicit route enablement policy.

### F-05 — Intelligence IAM remains deployment-gated (P0 for external early access)

Intelligence README defines a read-only MVP. Its traceability and security documentation distinguish verifier implementation from accepted live issuer/audience, principal semantics, key lifecycle and deployment IAM evidence.

**Impact:** API code presence does not establish production identity readiness.

**Required proof:** real non-secret claim metadata and JWKS compatibility verification, accepted issuer/audience/profile semantics, principal ownership, key rotation/revocation and runtime DB/migrator role separation.

### F-06 — NEVD remains research-to-product work (P1)

No merged Core compiler implementation or compiler test path was found in the inspected Core tree.

**Required proof:** versioned dataset schema, deterministic compiler, provenance graph, missing/stale/conflicting evidence rules, explainable findings, fixtures, benchmarks and integration into evidence reporting.

## 4. Updated status classification

| Status | Count |
|---|---:|
| Implemented — bounded | 15 |
| Partial | 5 |
| Prototype / experimental | 2 |
| Not evidenced | 1 |
| **Total** | **23** |

This is a repository-presence classification, not a release-readiness score.

## 5. Acceptance sequence

1. Close F-01 identity profile adapter production wiring and route authority.
2. Close F-03 runtime caller inventory and bypass tests.
3. Implement the durable action invocation ledger (F-02).
4. Validate durable evidence and independent verifier trust boundaries.
5. Validate Intelligence deployment IAM and database roles.
6. Implement NEVD compiler behind dataset and verification gates.
7. Refresh all statuses against current default-branch SHAs and passing current-head CI.

## 6. Audit limitations

No local tests, integration tests, fuzz campaigns, staging operations, production deployments or live identity-provider checks were run. The source/test references establish code presence only. CI status must be checked on the latest PR head and must not be inferred from earlier commits or unrelated workflows.
