---
title: "NAEOS Whitepaper"
description: "The public-draft NAEOS whitepaper — the open-source engineering control plane for AI coding agents, with explicit policy, authorization, execution, evidence, and independent verification."
aliases: ["/whitepaper/"]
---

**Nusantara AI Engineering Operating System**

> *"Architecture Drives Engineering."*

| | |
|---|---|
| **Document Version** | 1.0.0 |
| **Status** | Public Draft |
| **Project License** | Apache License 2.0 |
| **Repository** | github.com/NAEOS-foundation/naeos |
| **Software Release Baseline** | v3.7.1 |
| **Engineering Milestone Baseline** | P1.11 — Independent Verifier CLI (DONE) |

---

## Executive Summary

NAEOS is an open-source, vendor-neutral engineering control plane for AI coding agents. It establishes an explicit boundary between what an agent proposes, what policy authorizes, what runtime executes, what observation confirms, and what durable evidence can independently verify. Its canonical control model is Specification → NEIR → Validation + Policy → Agent Intent → Authorized Execution → Observation → Evidence → Independent Verification. NAEOS also retains specification-first engineering capabilities: NEIR connects system intent to validation, generated artifacts, and AI context.

Under the motto **"Architecture Drives Engineering."**, NAEOS enables organizations to describe their system **once**, then derive code, documentation, configuration, and AI context from a shared engineering model across multiple languages and frameworks.

The current repository includes the control-plane authorization, execution, evidence, and independent-verification path documented by the P1.6–P1.11 milestones. Other platform capabilities remain part of the broader repository surface; this whitepaper distinguishes software release versions from engineering milestones and does not treat milestone labels as release versions.

---

## 1. Background & Problem Statement

### 1.1 The Fragmentation of Software Engineering

The software industry faces a systemic fragmentation crisis:

- **Multi-language, multi-framework** — A single system now spans Go, TypeScript, Python, Java, and Rust simultaneously, each with its own frameworks, conventions, and toolchains.
- **Specification–implementation drift** — Documentation and code diverge over time; no automated mechanism guarantees alignment.
- **Loss of engineering context** — Architectural decisions, ADRs, and organizational knowledge live only in individuals' heads — undocumented and untraceable.
- **AI tooling explosion** — Each AI coding agent (GitHub Copilot, Claude Code, Cursor, Gemini CLI, Codex, OpenCode) uses a different context and instruction format, forcing organizations to maintain many configuration files with identical content but different formats.
- **Inconsistent governance** — Without enforcement mechanisms, policies, standards, and organizational rules remain static documents that are never executed.

### 1.2 The Cost of Inconsistency

The impact is directly measurable: rework, expensive audits, painful migrations, knowledge loss when team members leave, and failure to meet regulatory compliance (SOC 2, HIPAA, GDPR) due to a lack of verifiable audit evidence.

### 1.3 Thesis

> **The specification is the single source of truth. Everything — code, documentation, configuration, AI context, deployment artifacts — must be derived from the specification through a deterministic, validated, auditable pipeline.**

NAEOS was built to prove this thesis.

---

## 2. Vision & Mission

### Vision

Build an open-source engineering platform that enables developers and organizations to **describe their system once**, then build, validate, and evolve software across multiple languages, frameworks, and platforms — with an engineering constitution enforced automatically.

### Mission

1. Make the declarative specification the single source of truth for every engineering artifact.
2. Provide a deterministic, validated, auditable compilation pipeline.
3. Bridge the gap between governance, specification, and execution through executable policies.
4. Build a universal bridge to all AI coding agents without vendor lock-in.
5. Deliver **technological sovereignty**: a vendor-neutral, language-neutral, cloud-neutral platform.

---

## 3. Foundational Principles: The Engineering Constitution

NAEOS formalizes its principles in the **Engineering Constitution** (NAEOS-CON-001) — the highest normative document, acting as the source of executable rules. Its normative hierarchy:

```mermaid
graph LR
    CONST[Constitution] --> STD[Standards]
    STD --> PROJ[Project Rules]
    PROJ --> LOCAL[Local Rules]
    style CONST fill:#7c4dff,color:#fff,font-weight:bold
```

The twelve constitutional articles:

| # | Article | Essence |
|---|---------|---------|
| I | **Specification First** | No specification = no implementation |
| II | **Knowledge Preservation** | Every engineering decision must be documented (ADR, RFC, API contract) |
| III | **Traceability** | Requirement → Spec → Architecture → Code → Test → Deployment |
| IV | **Single Source of Truth** | No two official artifacts may state conflicting normative information |
| V | **Human Accountability** | AI assists; humans decide and are accountable for releases |
| VI | **Security by Design** | Security is part of design from the start, not a final stage |
| VII | **Documentation as Code** | Documentation is versioned, reviewed, validated, and compiled |
| VIII | **Reproducibility** | Identical input produces identical output |
| IX | **Vendor Neutrality** | No dependency on a single AI vendor |
| X | **Extensibility** | Extension without modifying core specifications |
| XI | **Quality Before Velocity** | Speed must not sacrifice security, maintainability, correctness |
| XII | **Continuous Improvement** | The constitution evolves through RFC and ADR processes |

What makes NAEOS distinctive: **the constitution is not merely a document** — its articles are compiled into executable rules enforced by the Rule Engine, executed by the Validator and Compiler, and checked by AI Review:

```mermaid
graph LR
    A[Article] --> B[Rule Generator] --> C[Executable Rule]
    C --> D[Validator] --> E[Compiler] --> F[AI Review]
    style E fill:#08d6ff,color:#05050a,font-weight:bold
```

---

## 4. Platform Architecture

### 4.1 Layered Model

NAEOS connects five principal layers:

```mermaid
graph TB
    subgraph L1["Layer 5 — Output Layer"]
        NEIR[NEIR Model]
        ART[Artifacts]
        DOCS[Docs]
        AICX[AI Context]
    end

    subgraph L2["Layer 4 — Generation Layer"]
        GEN[Generator]
        ADP[Adapters]
        TPL[Template Engine]
    end

    subgraph L3["Layer 3 — Reasoning Layer"]
        RG[Reasoning Graph]
        KG[Knowledge Graph]
        TR[Traceability]
    end

    subgraph L4["Layer 2 — Validation Layer"]
        PV[Policy Validator]
        RE[Rule Engine]
        DG[Dependency Graph]
    end

    subgraph L5["Layer 1 — Specification Layer"]
        NES[NES Documents]
        SPEC[SPEC Documents]
        GOV[Governance Docs]
    end

    NES --> PV
    SPEC --> PV
    GOV --> PV
    PV --> RE
    RE --> DG
    DG --> RG
    RG --> KG
    KG --> TR
    TR --> GEN
    GEN --> ADP
    ADP --> TPL
    TPL --> NEIR
    NEIR --> ART
    NEIR --> DOCS
    NEIR --> AICX
```

### 4.2 Compilation Pipeline

The core pipeline follows a deterministic flow:

```mermaid
flowchart TB
    IN["Specification (YAML / JSON / HCL)"] --> P["1. Parse — AST with variable interpolation"]
    P --> N["2. Normalize"]
    N --> R["3. Resolve — cross-references ($ref, $include)"]
    R --> B["4. Build NEIR — unified engineering model"]
    B --> V["5. Validate — circular deps, port conflicts, boundaries"]
    V --> G["6. Build Graph — dependency graph + policy evaluation"]
    G --> S["7. Schedule — priority-based DAG scheduling"]
    S --> GE["8. Generate — multi-language (Go, TS, Python, Java, Rust)"]
    GE --> W["9. Review & Write — governance review + artifact writing"]
    W --> OUT["Output: Code, Configs, Docs, AI Context, Artifacts"]
```

The repository also contains supporting engineering capabilities. Their availability and operational guarantees depend on the selected component and deployment configuration:

- **Stage caching v2** — per-stage cache keyed by NEIR SHA-256 hash; hit rate inspectable via `--profile`.
- **Parallel generation** — concurrent adapter execution is supported; observed performance depends on workload and environment.
- **Profiling & memory profiler** — per-stage timing/memory, heap diffing, leak detection.
- **Pipeline middleware** — composable chain (log, metrics, auth, cache).
- **Event sourcing & observability** — execution snapshots, telemetry tracing, WebSocket live updates.

### 4.3 End-to-End Data Flow

```mermaid
sequenceDiagram
    participant User
    participant CLI
    participant Pipeline
    participant Engine
    participant Validator
    participant Compiler
    participant Generator
    participant Adapter

    User->>CLI: naeos run --config config.yaml --input spec.yaml
    CLI->>Pipeline: New(cfg) + Run(input)
    Pipeline->>Engine: Parse(spec)
    Engine-->>Pipeline: Source AST
    Pipeline->>Validator: Validate(ast)
    Validator-->>Pipeline: ValidationReport
    Pipeline->>Compiler: Compile(ast)
    Compiler-->>Pipeline: NEIR
    Pipeline->>Generator: Generate(NEIR, languages)
    Generator->>Adapter: GenerateForNEIR(NEIR)
    Adapter-->>Generator: []Artifact
    Generator-->>Pipeline: NEIRResult{NEIR, Artifacts}
    Pipeline-->>CLI: result
    CLI-->>User: stdout or exported files
```

---

## 5. Core Components

### 5.1 Specification Language v2

The NAEOS specification language is the single source of truth — human-readable and machine-validatable:

| Feature | Syntax | Purpose |
|---------|--------|---------|
| Variable interpolation | `${var}` | Reference values within a spec |
| Environment variables | `$env{VAR}` | Resolve from environment |
| Cross-references | `$ref{path}` | Reference between spec sections |
| File composition | `$include{file}` | Multi-file specs |
| Built-in functions | `$fn{upper/slug/default/...}` | Value transformations |
| Conditional sections | `$if{cond}...$endif` | Conditional content |

Version 2.0 adds **conditional modules** (`Condition` field), **environment profiles** (`ActiveProfile`/`Inherits`), and schema-based validation with automatic minimum-version checking.

### 5.2 NEIR — NAEOS Engineering Intermediate Representation

NEIR is the **unified engineering model** representing the system. NEIR is not merely an AST — the documented model spans 15 domains:

`project, architecture, domain, module, component, service, API, storage, infrastructure, security, AI, documentation, deployment, testing, metadata`

```mermaid
classDiagram
    class NEIR {
        +Metadata metadata
        +Project project
        +Module[] modules
        +Service[] services
        +Architecture architecture
        +Security security
        +Deployment deployment
        +Testing testing
        +GenerationConfig generation
    }

    class Metadata {
        +string neir_version
        +string schema_version
        +string project_version
        +Time created_at
    }

    class Project {
        +string name
        +string description
        +string version
    }

    class Module {
        +string name
        +string path
        +string description
        +string condition
    }

    class Service {
        +string name
        +string kind
        +int port
    }

    class Architecture {
        +string pattern
        +EnvironmentProfile active_profile
    }

    class GenerationConfig {
        +string[] languages
        +string output_dir
        +bool enabled
    }

    NEIR --> Metadata
    NEIR --> Project
    NEIR --> Module
    NEIR --> Service
    NEIR --> Architecture
    NEIR --> GenerationConfig
```

Technical characteristics:

- **Lazy loading** — per-section accessors; only required data is loaded.
- **Schema versioning** — semver schema registry with remote validation (`naeos schema validate`).
- **Deterministic** — identical input produces identical NEIR (Article VIII).
- **Diff-able** — structural NEIR comparison to track system evolution.

### 5.3 Multi-Language Generator

| Language | Supported Stack | Status |
|----------|-----------------|--------|
| Go | — | Active |
| TypeScript | — | Active |
| Python | — | Active |
| Java | JUnit 5 | Active |
| Rust | Axum 0.7 | Active |

Each adapter produces consistent artifacts: code, configuration, Dockerfiles (5 languages), docker-compose, and Kubernetes manifests.

### 5.4 Kernel & Runtime

- **Service Registry** — centralized service registration
- **Event Bus** — internal pub/sub with PipelineObserver
- **Telemetry** — spans, batched export, HTTP exporter, Prometheus metrics
- **Lifecycle Management** — health checks, graceful shutdown, WebSocket draining

### 5.5 AI Integration & Compiler

The NAEOS compiler transforms NEIR into **AI instruction sets** for 7 target tools:

```mermaid
graph LR
    NEIR[NEIR Model] --> C[Compiler]
    C --> COP[GitHub Copilot<br/>.github/copilot-instructions.md]
    C --> CLAUDE[Claude Code<br/>CLAUDE.md]
    C --> CURSOR[Cursor<br/>.cursorrules]
    C --> GEM[Gemini CLI<br/>.gemini/CONFIG.md]
    C --> CODEX[Codex<br/>AGENTS.md]
    C --> OPEN[OpenCode<br/>AGENTS.md]
    C --> WIND[Windsurf<br/>.windsurfrules]
    C --> WIND[Windsurf<br/>.windsurfrules]
    style C fill:#08d6ff,color:#05050a,font-weight:bold
```

Additionally:

- **MCP Server** — Model Context Protocol for agent integration (validate_spec, compile_spec, list_artifacts, get_pipeline_status, export_terraform, list_plugins).
- **Context Bundles** — LLM-optimized project summaries enriched with dependency graphs, security context, and cloud resource mapping.
- **AI Compiler Adapter** — streaming spec compilation to LLMs (OpenAI, Anthropic, Ollama) with true SSE streaming.
- **Prompt Library** — centralized YAML-based prompt templates (LLM + compiler adapters) with custom template functions.
- **NEIR-aware LSP** — Language Server Protocol for spec YAML: autocomplete, diagnostics, hover, go-to-definition, code actions — with real parser integration.
- **VS Code extension** — extension generator (`naeos dx vscode-gen`) with TextMate grammar and LSP client.
- **AI Constitution** (NAEOS-CON-002) — articles specifically governing AI's role in engineering, aligned with Articles V and IX.

### 5.6 Governance & Compliance

**Policy & Governance:**
- Policy Evaluator — 8 named operators plus legacy key:value equality syntax; 5 built-in rules
- Artifact Review — artifact inspection against governance rules
- Audit Trail — traceable decision trail
- Hierarchical RBAC — admin/developer/viewer roles with parent chains and deny rules; 4 compliance templates (auditor, SOC2, GDPR, HIPAA)

**Enterprise security:**
- **SSO** — OIDC (discovery, JWKS RSA verification, auth code flow), SAML 2.0, LDAP (TCP/TLS, ASN.1 BER)
- **Chained audit** — HashedAuditor (SHA-256 chain with tamper verification), EncryptedAuditor (AES-256-GCM), cloud export (AWS SigV4, GCS HMAC, Azure SharedKey)
- **Compliance frameworks** — SOC 2 (8 controls CC1.1–CC8.1), HIPAA (11 controls 164.308–164.312), GDPR (8 articles), with `GenerateReport()` and `naeos compliance` CLI. These templates and reports are engineering aids; they do not certify an organization or establish regulatory compliance.

**Technical security:**
- API key rate limiting, body size limits, CORS whitelist, X-Request-ID propagation
- WASM plugin sandbox with SHA-256 signature verification
- Real OAuth2 (Google, GitHub), OIDC discovery + JWKS
- Typed error system with 15 error codes + sentinel errors

These are repository-level capabilities. Their presence does not imply that every feature is enabled, wired into the public control plane, deployed in production, or independently audited.

### 5.7 Ecosystem Marketplace

| Marketplace | Function | Content |
|-------------|----------|---------|
| **Profile** | Publish, search, download | 5 built-in industry profiles: SaaS, AI Agent, FinTech, Healthcare, Government |
| **Plugin** | Install/uninstall/search | WASM runtime (wazero), hot-reload, event bus, public registry |
| **Template** | Publish starter projects | Scaffolding with CI/CD, SDK, and WASM entry point |

Plugin execution uses **JSON-over-stdin/stdout** and **WASI** sandbox mechanisms, with signature verification and lazy loading. The security properties depend on the configured isolation boundary and deployment.

---

## 6. Differentiation: NAEOS vs Conventional Approaches

| Dimension | Conventional Approach | NAEOS |
|-----------|----------------------|-------|
| Source of truth | Many (code, docs, wiki, chat) | Specification and NEIR provide a shared model for supported workflows |
| Code & spec | Drift over time | Validation and generated artifacts can reduce selected forms of drift; review remains necessary |
| AI context | Manual per-tool files, easily stale | Context artifacts can be generated for supported agent formats |
| Governance | Static documents, never executed | Policy and validation components enforce selected configured rules |
| Traceability | Manual, incomplete | Repository-backed run/evidence records connect selected inputs and outputs |
| Compliance | Manual, expensive audits | Reporting helpers and audit records; no certification or compliance attestation |
| Extensibility | Fork or separate tooling | Plugin, profile, and template capabilities exist; maturity and deployment scope vary |

---

## 7. Release History & Roadmap

### Releases achieved

- **v0.x** — Foundation: parser, NEIR, pipeline, CLI, 6-adapter compiler, cloud (AWS/GCP/Azure), AI integration, distributed task execution, event sourcing
- **v1.x** — Stability: database layer (PostgreSQL/MySQL/SQLite), 999 lint issues resolved, production hardening, prompt library, observability dashboard
- **v2.x** — Platform: Supabase integration, NEIR v2.0 (conditional modules, env profiles), hierarchical RBAC, OAuth2/OIDC, SSO (SAML 2.0, LDAP), compliance frameworks, hashed + encrypted audit chains, stage caching, LSP, VS Code extension, real distributed builds, pipeline/memory profiling
- **v3.0.0** — Ecosystem release: 20+ new features, changelog, migration guide, deprecation notices
- **v3.1.0** — Performance release: pipeline caching on `naeos run`, run-level profiling (`--profile`/`--pprof`), architecture patterns (monolithic/microservices/serverless), WASM plugin hardening
- **v3.2.0** — Operations release: production server daemon (`naeos serve`) with TLS, graceful shutdown, and systemd integration; policy registry + control plane, runtime execution gateway, immutable evidence store, independent verification, MCP resources/prompts/completions/ping
- **v3.3.0** — Supply-chain release: SBOM generation (CycloneDX), Ed25519 artifact signing, SBOM verifier
- **v3.4.0** — Deployment release: Helm chart scaffolding, air-gapped bundles, config providers (env/file/K8s secret/Vault)
- **v3.5.0** — Observability & control-plane release: OTLP tracing, SLO alerting, SIEM export (CEF/NDJSON), and the investor demo control plane
- **v3.6.0** — Unified control plane release: reusable authorization, approvals, and tamper-evident evidence across the investor demo, coupled with supply-chain hardening (gitleaks, NOTICE/SBOM in releases, DCO enforcement)
- **v3.7.1** — External-adoption hardening: execution-gateway conformance, durable replay protection, request-bound evidence, WASM containment conformance, and REST API v2 hardening.

### Current public proof scope

The public proof should be interpreted within these explicit boundaries:

- **Public Control Plane:** the website calls the existing investor-demo API to evaluate an authorization request and record a decision. The demonstrated endpoint is side-effect-free; it does not execute a production action. The deployed composition root remains the demo/investor-demo service, not a production Control Plane runtime.
- **Golden Path:** a local, reproducible CLI workflow from specification through NEIR, validation, policy rejection, AI context, authorized generation, artifacts, and traceable run evidence.
- **Independent verification:** P1.11 verifies a serialized canonical `EvidenceBundle` in read-only mode. It does not re-run policy or execute an action.
- These proofs do not establish production readiness, customer adoption, certification, blanket SOC 2/HIPAA/GDPR compliance, or the safety of every external AI-agent/provider integration.

### Current execution strategy

The project is sequencing work around proof and adoption rather than opening another feature-expansion cycle:

1. **P0 — Public consistency:** synchronize website, SEO, whitepaper, FAQ, About, and public documentation.
2. **P1 — Golden Path:** make P1.6–P1.10 the primary reproducible developer proof, with P1.11 providing independent verification.
3. **P2 — External adoption:** work with the first 5–10 developers or repositories and capture evidence, friction, and failure modes.
4. **P3 — Ecosystem:** prioritize SDKs, integrations, and marketplace work from recurring adoption needs.
5. **P4 — Commercialization:** evaluate Cloud/Enterprise packaging after technical adoption evidence exists.

These are execution stages, not software release versions. See [ROADMAP.md](ROADMAP.md) for the current public execution roadmap.
---

## 8. Licensing & Project Governance

- **License**: Apache License 2.0 — free to use, modify, and distribute; commercial and internal use permitted with attribution.
- **Document governance**: all standards follow the NES (NAEOS Engineering Specification) flow, ADR (Architecture Decision Record), and RFC with mandatory review.
- **CI/CD**: GitHub Actions provides repository checks for tests, documentation, security, and contribution sign-off. The checks required for merging depend on the repository's branch-protection/ruleset configuration.
- **Releases**: GoReleaser multi-platform builds (linux/darwin/windows × amd64/arm64) + multi-arch Docker image + automated blog post (EN/ID) per release.

---

## 9. Intended Use Cases (Illustrative)

| Scenario | Potential Value |
|----------|-----------------|
| **Multi-language teams** | Use a shared specification model to derive selected code, configuration, and AI context; actual coverage depends on configured adapters. |
| **Teams adopting AI coding agents** | Generate agent-facing context and evaluate policy/authorization boundaries; integrations require adapter-specific validation. |
| **Organizations with governance requirements** | Explore policy evaluation, audit records, and compliance-reporting helpers; no certification or compliance attestation is implied. |
| **Multi-cloud projects** | Explore infrastructure artifacts where the relevant provider adapter and templates are available. |
| **Large evolving platforms** | Track selected specification/NEIR changes with repository tooling; feature maturity varies by subsystem. |
| **Teams enforcing quality** | Use validation and test workflows documented in the repository; no blanket guarantee of correctness. |

## 10. Risks & Adoption Considerations

- **Integration coverage** — Adapter and provider coverage must be validated for each target runtime and deployment.
- **Operational maturity** — The public demo and local Golden Path are bounded proofs. Production use requires separate persistence, security, observability, recovery, and deployment gates.
- **Compliance interpretation** — Templates and reporting helpers do not constitute certification, an audit opinion, or legal/regulatory compliance.
- **Ecosystem maturity** — Marketplace and plugin capabilities should be evaluated against the actual artifacts available and their maintenance status; this whitepaper does not assert community-adoption counts.
- **Specification learning curve** — Teams need to understand the specification model and the boundaries of generated artifacts.
- **AI nondeterminism** — AI remains an assisting component; policy, authorization, verification, and human release accountability must remain explicit.

## 11. Conclusion

NAEOS connects specification-first engineering with an explicit governance and execution boundary for AI coding agents. Policy and authorization determine what may proceed; runtime and observation define what happened; durable evidence and independent verification make outcomes inspectable.

The project remains under active development. Its public claims are intentionally limited to documented, reproducible proof paths and release-specific capabilities. Production readiness, regulatory compliance, customer adoption, and universal provider coverage require separate evidence.

Under Apache License 2.0, NAEOS invites developers, evaluators, and integration partners to inspect the repository, reproduce the documented proof, and validate the boundaries against their own engineering requirements.

---

*NAEOS OSS — "Engineering With Discipline"*

*This public draft describes repository-backed capabilities and bounded proof paths at software release v3.7.1 and engineering milestone P1.11. Evaluators should inspect the linked implementation and documentation for the exact scope and limitations of each capability.*
