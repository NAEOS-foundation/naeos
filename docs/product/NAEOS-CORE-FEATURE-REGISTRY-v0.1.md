# NAEOS Core Feature Registry v0.1

**Document ID:** NAEOS-PROD-REG-001  
**Status:** Proposed — baseline for review; not a release acceptance record  
**Audit date:** 2026-12-20  
**Audit method:** Static repository-tree, source-file, specification, and test-path inspection. Tests and CI were not executed in this audit.  
**Scope:** NAEOS Core and NAEOS Intelligence repositories.

## 1. Purpose

This registry establishes one feature inventory for the NAEOS product family. It separates product capability, implementation evidence, and release acceptance. A source file or test file proves repository presence, not production readiness or complete behavior.

## 2. Repository baseline

| Repository | Responsibility | Audited main commit |
|---|---|---|
| [NAEOS Core](https://github.com/NAEOS-foundation/naeos) | Engineering control plane, specification/NEIR pipeline, policy, runtime, evidence, verification, integrations | `c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d` (2026-12-23; delta-reviewed from 2026-12-11 snapshot) |
| [NAEOS Intelligence](https://github.com/NAEOS-foundation/naeos-intelligence) | Read-only engineering intelligence service, API, context, planning, model-provider abstraction, evidence | `42693b89599595a4e4ba5818b2e1ff9c84c60a1c` (2026-11-28) |

The Core baseline is current as of 2026-12-23 after a bounded delta review; Intelligence remains at the 2026-11-28 snapshot and must be refreshed before release decisions. NAEOS Intelligence explicitly describes controlled tool execution as a future capability and states that it does not replace Core, Runtime, or governance.

## 3. Product boundary

NAEOS Core is the engineering control plane around AI coding agents. NAEOS Intelligence is a separate read-only analysis and planning service integrated through versioned contracts.

Canonical control lifecycle:

`Specification → NEIR → Validation → Policy → Agent Intent → Authorization → Runtime → Observation → Evidence → Independent Verification`

Non-negotiable invariants:

1. Agent intent and model reasoning are not authorization.
2. Policy evaluation is independent of model-generated claims.
3. Runtime executes only within the authorization boundary.
4. Authorization is revalidated at the final controllable boundary before consequential actions.
5. Proposal, decision, execution, observation, and verification are distinct records.
6. Unknown, indeterminate, malformed, stale, or unsupported trust/policy states fail closed.
7. Evidence must be bound to request, decision, policy/version, execution, artifact, and observation where applicable.
8. A tool response or agent claim alone is not independent proof of an external side effect.

## 4. Status vocabulary

| Status | Meaning |
|---|---|
| Implemented — bounded | Source and relevant test paths exist for a defined scope; no claim of universal deployment behavior |
| Partial | Some components exist, but integration, coverage, or acceptance remains incomplete |
| Prototype / experimental | Prototype, demo, or experiment exists; not a generally supported production capability |
| Specified | A specification or design exists, but implementation is not evidenced |
| Not evidenced | No implementation was found in the inspected default-branch tree |
| Unknown / stale | Repository snapshot is old, incomplete, or evidence needs refresh |

“Implemented — bounded” is not synonymous with production-ready, secure in every configuration, or release accepted.

## 5. Feature inventory

| Feature ID | Feature | Domain | Priority | Current evidence-based status | Primary evidence |
|---|---|---|---|---|---|
| NCF-001 | Specification authoring and canonical NEIR | Core | P0 | Partial; parser/model/validator exist, but deterministic canonical digest and full requirement provenance are not established | `internal/specification/`, `internal/neir/`, `docs/NES-005-Blueprint.md` |
| NCF-002 | Schema, specification and pipeline validation | Core | P0 | Implemented — bounded; test refresh required | `internal/schemaregistry/`, `internal/configschema/`, `cmd/naeos/validate_cmd.go`, CI workflows |
| NCF-003 | Deterministic policy evaluation and governance decisions | Core | P0 | Implemented — bounded | `internal/governance/control/`, `internal/governance/policy/`, `internal/controlplane/evaluator.go` and tests |
| NCF-004 | Identity, token profiles and canonical principal resolution | Core | P0 | Partial; production composition gap documented | `internal/identity/`, `internal/api/identity_adapter.go`, `docs/architecture/NAEOS-IDENTITY-AND-AUTHORIZATION-ARCHITECTURE-V1.md` |
| NCF-005 | Agent-neutral compiler and agent adapters | Core | P0 | Implemented — bounded | `internal/compiler/`, `internal/compiler/adapters/`, adapter tests |
| NCF-006 | Runtime execution gateway and final decision revalidation | Core | P0 | Implemented — bounded; entrypoint guarantees differ | `internal/runtime/gateway/`, `cmd/naeos/runtime_cmd.go`, `cmd/naeos/runtime_bridge_cmd.go`, caller-map docs |
| NCF-007 | Action lifecycle and execution ledger | Core | P0 | Prototype / experimental; lifecycle model is side-effect-free and is not a durable invocation ledger | `internal/actionledger/model/lifecycle.go`, `internal/actionledger/model/lifecycle_test.go`, `internal/actionledger/model/reducer_reliability_test.go` |
| NCF-008 | Durable control-plane evidence capture and audit trail | Core | P0 | Implemented — bounded; do not equate authorization evidence ledger with a complete action-invocation lifecycle ledger | `internal/controlplane/ledger.go`, `internal/controlplane/postgres_ledger.go`, `internal/controlplane/production_runtime.go`, `internal/audit/`, `docs/RUNTIME-DURABLE-EVIDENCE.md` |
| NCF-009 | Evidence bundle and independent verification | Core | P0 | Implemented — bounded | `internal/controlplane/evidence_verifier_service.go`, `internal/controlplane/evidence_verifier_http.go`, `docs/control-plane/p1-9-evidence-verification.md` |
| NCF-010 | Agent/tool handoff contracts and probes | Core | P1 | Partial / experimental | `docs/PHASE-4.3-AGENT-HANDOFF-CONTRACT.md`, `experiments/handoff-governance/`, `experiments/NAEOS-Handoff-Interop-Test-001.md` |
| NCF-011 | Engineering intelligence: classification, planning and orchestration | Intelligence | P0 | Implemented — read-only MVP | `internal/intelligence/classifier/`, `internal/intelligence/planner/`, `internal/intelligence/orchestrator/` |
| NCF-012 | Repository, issue and PR context intelligence | Intelligence | P0 | Implemented — bounded; connector behavior needs current verification | `internal/github/`, Intelligence API and context packages, README |
| NCF-013 | Tool registry, plugin SDK/host and MCP integration | Core | P1 | Implemented — extension surface; execution remains policy-gated | `internal/pluginhost/`, `internal/pluginsdk/`, `internal/mcp/`, plugin workflows |
| NCF-014 | CI/CD integration and release automation | Core | P1 | Implemented — bounded | `internal/cicd/`, `.github/workflows/`, release workflows |
| NCF-015 | Observability, events and operational telemetry | Platform | P1 | Implemented — bounded | `internal/observability/`, `internal/telemetry/`, `internal/events/`, monitoring packages |
| NCF-016 | Compliance, security analysis, SBOM and supply-chain controls | Platform | P1 | Implemented — bounded; not a compliance certification | `internal/compliance/`, `internal/security/`, `internal/sbom/`, security workflows |
| NCF-017 | Cloud, infrastructure and deployment adapters | Platform | P2 | Implemented — adapter surface; provider-specific acceptance required | `internal/cloud/`, `internal/helm/`, `internal/airgap/` |
| NCF-018 | Tenant isolation, CRM and enterprise identity integration | Platform | P1 | Partial / separately gated | `internal/multitenant/`, `internal/supabase/`, identity architecture and ADRs |
| NCF-019 | NAEOS Evidence Debt Compiler (NEVD) | Research / Evidence | P1 | Not evidenced as a merged Core implementation in inspected tree; dataset foundation is a separate input | No matching NEVD implementation path found in audited Core tree |
| NCF-020 | Governance dashboard and operator views | Product UI | P1 | Partial / demo and CLI surfaces exist | `internal/dashboard/`, `cmd/naeos/dashboard_cmd.go`, Control Plane demo evidence |
| NCF-021 | Knowledge/context retrieval and provenance | Intelligence | P1 | Partial / MVP context path exists; generalized retrieval is not established | Intelligence `internal/intelligence/context/`, `internal/knowledge/`, source resolvers |
| NCF-022 | Benchmarking, evaluation and regression harness | Platform | P1 | Implemented — bounded | `internal/benchmark/`, `internal/testrunner/`, evaluation and CI workflows |
| NCF-023 | API service and lifecycle contracts for Intelligence | Intelligence | P0 | Implemented — bounded read-only API | Intelligence `internal/httpapi/`, `api/openapi.yaml`, lifecycle and contract tests |

### Priority interpretation

- **P0:** required for a credible governed engineering workflow and read-only intelligence MVP.
- **P1:** required for operational productization, evidence depth, integrations, and customer-facing usability.
- **P2:** expansion capability; not a prerequisite for the first bounded release.

## 6. Critical audit findings

### 6.1 Core authorization is not one interchangeable path

The repository contains multiple policy and runtime compositions. The authorization/runtime caller map explicitly documents different replay, revalidation, observation, and persistence guarantees per CLI entrypoint. Do not infer that the strongest runtime bridge guarantees apply to every command or service.

### 6.2 Identity primitives exist, but production wiring is incomplete

The identity architecture records that profiled JWKS validation and token-profile registry primitives exist, while the production Control Plane runtime composition still uses a narrower single issuer/audience/JWKS configuration. The same architecture calls out a reconciliation route that requires separate operator-authority and audit treatment. Keep NCF-004 Partial until the documented wiring and release gates are closed with evidence.

### 6.3 Evidence and verification are implemented in bounded scopes

The repository has control-plane ledger, PostgreSQL ledger, evidence bundle, verifier, replay guard and runtime bridge test paths. `ProductionRuntime` opens and validates the PostgreSQL control-plane ledger. This is evidence for durable control-plane events, not proof that the separate action-invocation lifecycle prototype is a complete durable execution ledger. This does not prove distributed consensus, universal durable replay protection, external-system transaction semantics, or independent verification for every connector.

### 6.4 Action lifecycle is not yet a production-grade invocation ledger

`internal/actionledger/model` explicitly describes itself as a side-effect-free prototype that does not persist state, authorize actions, or dispatch tools. Its lifecycle transition tests are useful model evidence but do not prove durable invocation identity, concurrent state transitions, crash recovery, or cross-replica reconciliation. Keep NCF-007 at Prototype / experimental until a durable invocation repository and requirement-mapped integration tests are present.

### 6.5 Intelligence remains read-only in its stated MVP

NAEOS Intelligence README states that its MVP is read-only and that controlled tool execution is a future capability requiring separate authorization, approval and security acceptance. Do not market it as an autonomous execution service.

### 6.6 NEVD must remain a separate research-to-product gate

The NEVD dataset/foundation work must not be counted as a shipped compiler or runtime feature until the dataset schema, deterministic compiler behavior, provenance, validation tests, and product integration are present in a reviewed repository change.

### 6.7 Snapshot freshness

Core main was last committed on 2026-12-11 and Intelligence main on 2026-11-28 in the inspected GitHub responses. The registry is therefore a static baseline snapshot, not a live CI or release-status report.

## 7. Release-critical acceptance gates

| Gate | Required proof |
|---|---|
| G-01 Policy correctness | Deterministic allow/deny/indeterminate tests; policy ID/version and rule trace |
| G-02 Identity correctness | Verified token profile, canonical principal, issuer/audience/algorithm/expiry tests, revocation and key-rotation behavior |
| G-03 Authorization-to-runtime binding | Request/action/target/capability binding; final-boundary revalidation; no bypass path |
| G-04 Execution lifecycle | Explicit state transitions; replay/duplicate behavior; unknown-outcome reconciliation |
| G-05 Evidence durability | Durable write acknowledgement; integrity/hash-chain checks; failure injection; per-entrypoint persistence map |
| G-06 Independent verification | Verifier consumes authoritative observations; verified/failed/inconclusive outcomes; tamper and replay tests |
| G-07 Handoff integrity | Versioned contract, provenance, schema/policy compatibility, rejection of unsupported versions |
| G-08 Intelligence read-only boundary | No unapproved side effects; authenticated bounded connectors; context provenance and redaction |
| G-09 Release evidence | Current-head CI, DCO/sign-off, security scans, integration tests and documented rollback/health evidence |
| G-10 NEVD readiness | Dataset schema and version, deterministic compiler, traceable output, fixtures, negative tests, benchmark and integration acceptance |

## 8. Governance for registry changes

Each feature change must update:
1. Feature specification and stable requirement IDs.
2. Owning repository and implementation paths.
3. Dependency links.
4. Security and trust-boundary requirements.
5. Acceptance criteria and tests.
6. Current-head evidence and review record.
7. Release state only after required gates pass.

Do not mark a feature Shipped from source presence, a green unrelated workflow, a demo screenshot, or an agent-generated summary.

## 9. Related source documents

- [NAEOS Core README](https://github.com/NAEOS-foundation/naeos/blob/main/README.md)
- [NAEOS Identity and Authorization Architecture](https://github.com/NAEOS-foundation/naeos/blob/main/docs/architecture/NAEOS-IDENTITY-AND-AUTHORIZATION-ARCHITECTURE-V1.md)
- [Authorization and Runtime Caller Map](https://github.com/NAEOS-foundation/naeos/blob/main/docs/architecture/NAEOS-AUTHORIZATION-RUNTIME-CALLER-MAP.md)
- [P1.9 Evidence and Verification Plane](https://github.com/NAEOS-foundation/naeos/blob/main/docs/control-plane/p1-9-evidence-verification.md)
- [NAEOS Intelligence README](https://github.com/NAEOS-foundation/naeos-intelligence/blob/main/README.md)
- [NAEOS Intelligence System Architecture](https://github.com/NAEOS-foundation/naeos-intelligence/blob/main/docs/architecture/SYSTEM-ARCHITECTURE.md)

## 10. Audit limitation

This document is based on static inspection of the listed GitHub default-branch snapshots and repository paths. It does not assert that tests were run, CI passed, a deployment was inspected, or a security review was completed. Re-run source, test, and current-head CI validation before any release or merge decision.


## Current-head delta review (2026-12-23)

Core was rechecked against `c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d` after the Kenari Model Lab and inventory merges. The bounded comparison from the prior Core snapshot `e6b3a28a31c1028de44c8cfa6b2134246c08bf71` contains only isolated Kenari experiment/client files and Kenari-specific workflows/tests; it contains no changes to the Core product implementation paths assessed in this registry. The additional delta from `ff1a37325dcf178ffc5822fb8ce32855fea9b0af` to `c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d` is limited to the manual-only model-inventory workflow and its isolated Model Lab test update merged in PR #984. Therefore the feature classifications below remain unchanged by this delta. This is a bounded repository-diff review, not a fresh full-source audit or release acceptance. NAEOS Intelligence remains pinned to `42693b89599595a4e4ba5818b2e1ff9c84c60a1c`; no newer Intelligence head was inspected in this pass.
