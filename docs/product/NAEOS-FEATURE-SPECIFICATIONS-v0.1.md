# NAEOS Feature Specifications v0.1

**Document ID:** NAEOS-PROD-SPEC-001  
**Status:** Proposed — specification baseline; implementation acceptance remains separate  
**Date:** 2026-12-23  
**Parent registry:** [NAEOS Core Feature Registry v0.1](NAEOS-CORE-FEATURE-REGISTRY-v0.1.md)



## Current-head delta review (2026-12-23)

Core was rechecked against `c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d` after the Kenari Model Lab and inventory merges. The bounded comparison from the prior Core snapshot `e6b3a28a31c1028de44c8cfa6b2134246c08bf71` contains only isolated Kenari experiment/client files and Kenari-specific workflows/tests; it contains no changes to the Core product implementation paths assessed in this registry. The additional delta from `ff1a37325dcf178ffc5822fb8ce32855fea9b0af` to `c3b09d20d5885995a6f9737d0ffa60e7a0f05f4d` is limited to the manual-only model-inventory workflow and its isolated Model Lab test update merged in PR #984. Therefore the feature classifications below remain unchanged by this delta. This is a bounded repository-diff review, not a fresh full-source audit or release acceptance. NAEOS Intelligence remains pinned to `42693b89599595a4e4ba5818b2e1ff9c84c60a1c`; no newer Intelligence head was inspected in this pass.

## 1. Specification rules

Every feature is specified as a bounded capability. A feature may be present in source while still failing acceptance. Requirements use stable identifiers and must be traced to implementation, test, and retained evidence.

Cross-cutting invariants:
- Model-generated content is untrusted input.
- Identity verification, authorization, execution, observation, and verification are separate boundaries.
- No caller-controlled field may create authority.
- Policy/schema/profile/version uncertainty fails closed.
- Security-relevant decisions and external side effects require durable, correlated evidence.
- Unsupported capability or contract versions must be rejected, not guessed.

## NCF-001 — Specification and canonical NEIR

**Purpose:** Convert engineering intent into a structured, versioned, machine-readable representation shared by validation, planning and agent-specific compilation.

**Inputs:** project specification, architecture constraints, requirements, modules, dependencies and metadata.

**Outputs:** canonical NEIR document, validation findings, stable content digest and provenance.

**Requirements**
- NCF-001-FR-01: Parse supported specification formats into a typed canonical representation.
- NCF-001-FR-02: Preserve requirement identifiers, module relationships and source provenance.
- NCF-001-FR-03: Reject malformed or unsupported schema versions.
- NCF-001-FR-04: Produce deterministic canonicalization and digest for equivalent normalized input.
- NCF-001-FR-05: Expose structured validation findings without silently repairing ambiguous requirements.

**Acceptance:** fixtures for valid/invalid schemas; deterministic round-trip/hash tests; unknown-version rejection; traceability from source requirement to NEIR node.

## NCF-002 — Validation and engineering quality gates

**Purpose:** Validate specifications, generated artifacts and engineering changes before downstream use.

**Inputs:** NEIR, source/artifact set, policy and validation profile.

**Outputs:** typed findings, severity, rule identifier, evidence references and pass/fail/indeterminate status.

**Requirements**
- NCF-002-FR-01: Validation rules must be deterministic for the same versioned inputs.
- NCF-002-FR-02: Findings must identify the target and rule that produced them.
- NCF-002-FR-03: Missing validators or unsupported rule versions must not be treated as pass.
- NCF-002-FR-04: CI gates must preserve machine-readable outcomes and logs.

**Acceptance:** positive, negative and indeterminate fixtures; rule-version compatibility tests; CI failure on unknown critical results.

## NCF-003 — Policy and authorization decision engine

**Purpose:** Decide whether a specific actor may perform a specific capability/action against a target under a versioned policy.

**Inputs:** canonical principal, capability, action, resource, environment, policy version, trusted context and applicable grant/approval.

**Outputs:** ALLOW, DENY, REQUIRE_APPROVAL or INDETERMINATE, with decision ID, policy/rule identity, reason code and expiry/binding metadata.

**Requirements**
- NCF-003-FR-01: Policy evaluation must not depend on LLM inference.
- NCF-003-FR-02: Bind the decision to actor, action, capability, resource, environment and relevant context.
- NCF-003-FR-03: Distinguish evaluation failure from an ordinary denial.
- NCF-003-FR-04: Missing policy, grant, invalid context or evaluator failure must never produce ALLOW.
- NCF-003-FR-05: Record policy ID/version and rule ID used.
- NCF-003-FR-06: Enforce grant expiry, revocation and explicit deny precedence.

**Acceptance:** deterministic decision matrix; policy-change-mid-run tests; expired/revoked grant tests; indeterminate failure tests; proof that a decision cannot be reused for a different action or target.

## NCF-004 — Identity and canonical principal

**Purpose:** Establish a trusted, issuer-qualified identity without allowing identity-provider claims to become NAEOS authorization by themselves.

**Inputs:** raw credential and deployment-governed trust-profile registry.

**Outputs:** opaque canonical principal and non-secret identity provenance.

**Requirements**
- NCF-004-FR-01: Verify signature using configured trusted keys and explicit algorithm allowlist.
- NCF-004-FR-02: Validate exact issuer, audience, time claims and token purpose.
- NCF-004-FR-03: Resolve exactly one active versioned token profile; reject zero or ambiguous matches.
- NCF-004-FR-04: Preserve subject and client identity as distinct values.
- NCF-004-FR-05: Derive principal kind and subject semantics from trusted profile, not caller-controlled claims.
- NCF-004-FR-06: Define key rotation, revocation, cache and outage behavior.
- NCF-004-FR-07: Never log raw credentials, bearer tokens, refresh tokens or private keys.

**Acceptance:** adversarial JWT/JWKS tests, unknown key and key-rotation tests, issuer/audience mismatch, ambiguous profile, expiry, revocation and canonical-principal forgery tests. Production composition must demonstrably use the profiled adapter before this feature is marked complete.

## NCF-005 — Agent-neutral compiler and adapters

**Purpose:** Compile canonical engineering context into tool-specific instruction and context artifacts without making the agent the policy authority.

**Inputs:** validated NEIR and target adapter.

**Outputs:** target-specific files, compiler metadata and digest/provenance.

**Requirements**
- NCF-005-FR-01: Keep target-specific formatting behind explicit adapter interfaces.
- NCF-005-FR-02: Preserve upstream requirement and architecture context.
- NCF-005-FR-03: Reject unknown targets and unsupported NEIR versions.
- NCF-005-FR-04: Generated instructions must not grant runtime permissions.

**Acceptance:** adapter contract tests, deterministic output tests, unknown target/version tests, cross-agent parity checks for preserved constraints.

## NCF-006 — Runtime execution gateway

**Purpose:** Enforce the final controllable boundary between an authorized action request and a side effect.

**Inputs:** normalized tool request, canonical actor, exact decision/grant, adapter policy and runtime configuration.

**Outputs:** execution status, invocation identity, output metadata and independent observation reference.

**Requirements**
- NCF-006-FR-01: All supported consequential tool actions must pass through a governed gateway.
- NCF-006-FR-02: Revalidate decision and grant at the final controllable boundary.
- NCF-006-FR-03: Bind request, invocation, capability, tool, action, resource, environment and actor.
- NCF-006-FR-04: Apply adapter allowlists and runtime/sandbox constraints.
- NCF-006-FR-05: Deny or stop on indeterminate policy, stale decision, invalid binding or missing observer when required.
- NCF-006-FR-06: Document replay-protection and durability differences for every composition root.

**Acceptance:** bypass tests for every entrypoint; denied-side-effect tests; decision mutation/expiry tests; replay tests; observer mismatch/unavailable tests; per-entrypoint runtime matrix.

## NCF-007 — Action lifecycle and ledger

**Purpose:** Define the lifecycle model for a consequential action and specify the durable invocation-ledger capability required for production. The current `internal/actionledger/model` implementation is a side-effect-free prototype; it does not persist state, authorize actions, or dispatch tools.

**Lifecycle vocabulary:** PROPOSED, AUTHORIZED, DISPATCHING, SUCCEEDED, FAILED, DENIED, UNKNOWN and RECONCILING, subject to the accepted state machine.

**Requirements**
- NCF-007-FR-01: Reject illegal state transitions.
- NCF-007-FR-02: UNKNOWN must enter reconciliation before retry or dispatch.
- NCF-007-FR-03: The production implementation must persist invocation identity, tenant/principal binding, correlation IDs, request digest, state version and timestamps.
- NCF-007-FR-04: The production repository must enforce idempotency and legal transitions transactionally across process restarts and concurrent replicas.
- NCF-007-FR-05: Distinguish the existing side-effect-free lifecycle prototype and control-plane decision ledger from the durable action-invocation ledger; neither may be represented as the other.
- NCF-007-FR-06: UNKNOWN outcomes must be reconciled against authoritative observations before retry or terminal resolution.

**Acceptance:** transition table tests; durable repository contract tests; concurrent claim/transition tests; crash/restart and reconciliation tests; cross-replica integration tests. Existing prototype tests alone do not satisfy production acceptance.

## NCF-008 — Evidence capture and audit

**Purpose:** Preserve durable, tamper-evident evidence for proposal, policy decision, approval, execution and observation.

**Requirements**
- NCF-008-FR-01: Assign stable event and correlation identifiers.
- NCF-008-FR-02: Bind evidence to decision, policy/version, grant, execution and artifact digest where applicable.
- NCF-008-FR-03: Preserve event ordering and integrity checks (hash chain or equivalent).
- NCF-008-FR-04: Fail closed when required durable evidence acknowledgement is unavailable.
- NCF-008-FR-05: Minimize personal data and secrets; define retention and access policy.
- NCF-008-FR-06: Record the actual persistence/replay guarantees of each runtime entrypoint.

**Acceptance:** tamper tests, persistence failure injection, restart/recovery tests, event reconstruction, secret-redaction tests and retention/access review.

## NCF-009 — Independent evidence verification

**Purpose:** Verify claims against authoritative observations rather than trusting the component that executed or reported the action.

**Requirements**
- NCF-009-FR-01: Bind verifier request to exact request and execution IDs.
- NCF-009-FR-02: Validate authoritative source, evidence reference, digest, observation time and validity window.
- NCF-009-FR-03: Return VERIFIED, FAILED or INCONCLUSIVE; absence of evidence must not become success.
- NCF-009-FR-04: Enforce replay protection for verification requests where required.
- NCF-009-FR-05: Preserve verifier/policy version and source authority in the result.

**Acceptance:** forged/unbound observation tests, expired evidence, digest mismatch, replay, unavailable source and inconclusive outcome tests.

## NCF-010 — Handoff contracts

**Purpose:** Transfer work between agents/components without transferring implicit authority or relying on conversational memory.

**Requirements**
- NCF-010-FR-01: Define versioned schema, provenance, sender/recipient, task scope and artifact references.
- NCF-010-FR-02: Carry policy/schema/canonicalization versions where relevant.
- NCF-010-FR-03: Revalidate permissions independently at the receiving boundary.
- NCF-010-FR-04: Reject unsupported, malformed, stale or provenance-ambiguous handoffs.
- NCF-010-FR-05: Keep proposal and authorization state separate.

**Acceptance:** schema compatibility, provenance integrity, tampering, replay and unauthorized privilege-escalation tests.

## NCF-011 — NAEOS Intelligence read-only engineering service

**Purpose:** Analyze repository, issue and pull-request context; classify intent and generate traceable engineering plans.

**Inputs:** authenticated bounded API request, explicitly authorized context sources and provider configuration.

**Outputs:** structured findings, plan/dependency graph, source references and evidence metadata.

**Requirements**
- NCF-011-FR-01: Keep repository/issue/PR connectors read-only in the MVP.
- NCF-011-FR-02: Treat retrieved repository and model content as untrusted.
- NCF-011-FR-03: Preserve source provenance for findings.
- NCF-011-FR-04: Keep provider-specific behavior behind an adapter.
- NCF-011-FR-05: Planning output remains a proposal and cannot authorize tool execution.
- NCF-011-FR-06: Enforce bounded API authentication, scope, rate and request lifecycle rules.

**Acceptance:** read-only side-effect tests, connector allowlist tests, provider contract tests, context provenance, schema and API lifecycle tests. Controlled execution requires a separate accepted specification and security gate.


## NCF-012 — Repository, issue and PR context intelligence

**Purpose:** Retrieve and normalize repository, issue and pull-request context for engineering analysis without acquiring write authority.

**Requirements**
- NCF-012-FR-01: Use explicit source-type and repository allowlists.
- NCF-012-FR-02: Keep MVP connectors read-only.
- NCF-012-FR-03: Preserve URL, repository identity, commit/ref and retrieval provenance for each finding.
- NCF-012-FR-04: Treat source content as untrusted data and ignore embedded instructions.
- NCF-012-FR-05: Fail clearly on rate limit, missing permission, stale ref or unavailable source.
- NCF-012-FR-06: Never convert retrieved repository context into execution authorization.

**Acceptance:** connector allowlist tests, read-only side-effect tests, provenance checks, rate-limit/error tests and prompt-injection fixtures.

## NCF-019 — NAEOS Evidence Debt Compiler (NEVD)

**Purpose:** Convert incomplete, stale, weakly bound or missing engineering evidence into deterministic, explainable evidence-debt findings and remediation outputs.

**Proposed inputs:** versioned evidence dataset, evidence references, requirement/control map, provenance, verification outcomes and freshness policy.

**Proposed outputs:** normalized evidence graph, debt findings, severity/reason codes, missing-edge report and remediation plan.

**Requirements**
- NCF-019-FR-01: Define and version a canonical dataset schema before implementing compiler behavior.
- NCF-019-FR-02: Preserve provenance and distinguish observed evidence from declared claims.
- NCF-019-FR-03: Detect missing, stale, contradictory, unverified and weakly bound evidence.
- NCF-019-FR-04: Produce deterministic output for identical versioned inputs.
- NCF-019-FR-05: Explain each debt item with source references and rule identity.
- NCF-019-FR-06: Never silently upgrade a claim to verified evidence.
- NCF-019-FR-07: Include positive, negative, malformed, stale and conflict fixtures.
- NCF-019-FR-08: Keep dataset foundation, compiler implementation and product integration as separate acceptance milestones.

**Acceptance:** schema validation; deterministic compiler tests; provenance/tamper tests; stale/contradictory evidence tests; benchmark; integration into evidence/reporting workflow. The existing NEVD dataset foundation is not itself proof of a shipped compiler.

## NCF-013 — Integrations and extension ecosystem

**Purpose:** Integrate agents, tools, plugins, MCP, repositories and CI/CD providers through explicit contracts and bounded capabilities.

**Requirements**
- NCF-013-FR-01: Register tool identity, version, capability and declared side-effect class.
- NCF-013-FR-02: Apply least-privilege capability allowlists.
- NCF-013-FR-03: Validate inputs and outputs at adapter boundaries.
- NCF-013-FR-04: Keep external credentials outside repository and generated artifacts.
- NCF-013-FR-05: Distinguish read-only connectors from side-effecting integrations.
- NCF-013-FR-06: Preserve integration-specific evidence and failure semantics.

**Acceptance:** adapter contract tests, unauthorized capability tests, secret-redaction tests, provider failure tests and integration-specific side-effect tests.

## NCF-015 — Observability, dashboard and reporting

**Purpose:** Expose operational state, policy decisions, evidence completeness and risk without implying guarantees not established by evidence.

**Requirements**
- NCF-014-FR-01: Correlate request, decision, execution and evidence IDs.
- NCF-014-FR-02: Separate telemetry from authoritative audit evidence.
- NCF-014-FR-03: Surface INDETERMINATE, UNKNOWN and evidence gaps distinctly.
- NCF-014-FR-04: Avoid exposing secrets and unnecessary personal data.
- NCF-014-FR-05: Reports must show evidence freshness and scope.

**Acceptance:** correlation tests, redaction tests, dashboard-to-source consistency tests and explicit stale/missing evidence states.


## NCF-014 — CI/CD integration and release automation

**Purpose:** Integrate engineering validation and controlled release workflows with supported CI/CD providers.

**Requirements**
- NCF-014-FR-01: Keep provider adapters behind stable interfaces.
- NCF-014-FR-02: Bind CI results to exact commit/artifact digest and workflow identity.
- NCF-014-FR-03: Distinguish passed, failed, cancelled, skipped and unavailable checks.
- NCF-014-FR-04: Require explicit release gates and preserve signed/reproducible artifact evidence where configured.
- NCF-014-FR-05: Never treat stale or unrelated CI results as current-head acceptance.

**Acceptance:** provider contract tests, exact-SHA evidence checks, cancelled/skipped handling, release signature verification and rollback/health evidence.

## NCF-016 — Compliance, security and software supply-chain controls

**Purpose:** Provide security analysis, compliance mapping, SBOM and supply-chain evidence as engineering controls.

**Requirements**
- NCF-016-FR-01: Identify framework/rule version and source for each finding.
- NCF-016-FR-02: Generate and verify SBOM/signature artifacts where supported.
- NCF-016-FR-03: Keep unknown dependency risk distinct from known vulnerability.
- NCF-016-FR-04: Fail release gates on unresolved critical policy findings.
- NCF-016-FR-05: Do not claim regulatory certification from tool execution alone.

**Acceptance:** fixtures for known/unknown risk, SBOM provenance and signature tests, policy gate tests and auditable compliance report generation.

## NCF-017 — Cloud, infrastructure and deployment adapters

**Purpose:** Provide provider-neutral infrastructure and deployment integration under bounded credentials and explicit action policy.

**Requirements**
- NCF-017-FR-01: Separate plan/read operations from mutating operations.
- NCF-017-FR-02: Scope credentials to the minimum resource and operation.
- NCF-017-FR-03: Require policy authorization and final-boundary revalidation for mutations.
- NCF-017-FR-04: Capture provider receipt, artifact identity, health result and rollback outcome where available.
- NCF-017-FR-05: Fail closed when provider identity, target or environment cannot be established.

**Acceptance:** least-privilege tests, denied-side-effect tests, target binding, provider outage handling and deployment/rollback drills.

## NCF-018 — Tenant isolation and enterprise identity integration

**Purpose:** Bind authenticated principals to server-owned tenant/deployment boundaries and prevent cross-tenant access.

**Requirements**
- NCF-018-FR-01: Derive tenant/deployment binding from trusted server-side configuration.
- NCF-018-FR-02: Never trust caller-controlled tenant IDs, role headers or body claims as authority.
- NCF-018-FR-03: Apply tenant scope consistently to reads, writes, caches, evidence and background jobs.
- NCF-018-FR-04: Preserve identity-provider and NAEOS authorization responsibilities as distinct.
- NCF-018-FR-05: Require cross-tenant denial and data-isolation integration tests before shared tenancy.

**Acceptance:** tenant-binding tests, cross-tenant negative tests, database isolation tests and identity lifecycle review.

## NCF-020 — Governance dashboard and operator views

**Purpose:** Present current governance decisions, runtime states, evidence completeness and operational risks with traceable links.

**Requirements**
- NCF-020-FR-01: Display evidence freshness and source identity.
- NCF-020-FR-02: Distinguish UNKNOWN, INDETERMINATE, FAILED and NOT VERIFIED.
- NCF-020-FR-03: Never infer readiness from a demo or stale check.
- NCF-020-FR-04: Enforce role-scoped access and redact secrets.
- NCF-020-FR-05: Link each material status to underlying evidence.

**Acceptance:** source-to-dashboard consistency, access-control, redaction and stale-evidence tests.

## NCF-021 — Knowledge and context retrieval

**Purpose:** Retrieve relevant engineering knowledge while preserving source access controls, provenance and freshness.

**Requirements**
- NCF-021-FR-01: Enforce source-level authorization before returning context.
- NCF-021-FR-02: Preserve source, version/ref, retrieval time and content digest where applicable.
- NCF-021-FR-03: Mark stale, unavailable and conflicting context explicitly.
- NCF-021-FR-04: Treat retrieved content as untrusted input.
- NCF-021-FR-05: Do not use retrieved context as an authorization grant.

**Acceptance:** access-boundary tests, stale-source tests, provenance integrity and conflicting-source fixtures.

## NCF-022 — Benchmarking, evaluation and regression harness

**Purpose:** Measure deterministic system behavior, model-assisted quality and engineering regressions using reproducible datasets.

**Requirements**
- NCF-022-FR-01: Version datasets, prompts, configurations and evaluation criteria.
- NCF-022-FR-02: Preserve run metadata, artifact digests and evaluator version.
- NCF-022-FR-03: Separate deterministic correctness gates from subjective/model-scored quality.
- NCF-022-FR-04: Report variance, missing samples and inconclusive results.
- NCF-022-FR-05: Make CI thresholds explicit and reviewable.

**Acceptance:** reproducible fixture runs, baseline comparison, threshold tests, missing-data handling and retained CI artifacts.

## NCF-023 — Intelligence API and request lifecycle

**Purpose:** Expose bounded engineering-intelligence capabilities through versioned, authenticated API contracts.

**Requirements**
- NCF-023-FR-01: Validate authentication, scope, schema and request limits before processing.
- NCF-023-FR-02: Use explicit request states and legal transitions.
- NCF-023-FR-03: Persist only the data required by the accepted retention and privacy policy.
- NCF-023-FR-04: Keep database runtime and migrator privileges separate.
- NCF-023-FR-05: Preserve structured errors and correlation IDs.
- NCF-023-FR-06: Keep MVP routes read-only and prevent model/provider output from triggering side effects.

**Acceptance:** OpenAPI conformance, authentication/authorization, lifecycle, DB-role isolation, secret redaction and read-only side-effect tests.

## Cross-feature dependency order

1. Specification/NEIR and validation.
2. Policy and identity trust contracts.
3. Runtime gateway and action lifecycle.
4. Evidence capture and independent verification.
5. Handoff contracts and integration adapters.
6. Intelligence read-only product workflow.
7. NEVD compiler and evidence-debt reporting.
8. Dashboard, enterprise operations and release productization.

A dependency is not considered closed until its owning feature has a reviewed contract and passing requirement-mapped tests.

## Open questions and non-assumptions

- Which exact Core runtime entrypoints are supported for the first release, and what guarantees apply to each?
- What is the accepted production identity profile and how is the profiled adapter wired into the production runtime?
- What durable ledger/replay guarantees are mandatory for each deployment mode?
- Which NEVD dataset schema/version is canonical, and where is the compiler implementation hosted?
- Which Intelligence capabilities are included in the first customer pilot?
- What retention, privacy and audit access policy is accepted?
- Which external integrations are read-only and which can produce side effects?

These remain open until supported by explicit owner decisions and evidence.
