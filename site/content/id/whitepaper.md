---
title: "Whitepaper NAEOS"
description: "Public draft whitepaper NAEOS — engineering control plane open-source untuk AI coding agents, dengan policy, authorization, execution, evidence, dan independent verification yang eksplisit."
---

**Nusantara AI Engineering Operating System**

> *"Architecture Drives Engineering."*

| | |
|---|---|
| **Versi Dokumen** | 1.0.0 |
| **Status** | Public Draft |
| **Lisensi Proyek** | Apache License 2.0 |
| **Repositori** | github.com/NAEOS-foundation/naeos |
| **Versi Platform** | v3.7.1 (versi rilis saat ini) |
| **Milestone Engineering** | P1.11 — Independent Verifier CLI (DONE) |

---

## Ringkasan Eksekutif

NAEOS adalah engineering control plane open-source dan vendor-neutral untuk AI coding agents. NAEOS menetapkan boundary eksplisit antara apa yang diusulkan agent, apa yang diotorisasi policy, apa yang dijalankan runtime, apa yang dikonfirmasi observation, dan evidence durable yang dapat diverifikasi secara independen. Model control canonical adalah Specification → NEIR → Validation + Policy → Agent Intent → Authorized Execution → Observation → Evidence → Independent Verification. NAEOS juga mempertahankan capability specification-first engineering: NEIR menghubungkan intent sistem dengan validation, generated artifacts, dan AI context.

Dengan semboyan **"Architecture Drives Engineering."**, NAEOS menghubungkan specification-first engineering dengan control plane AI engineering: intent yang eksplisit, policy, authorized execution, observation, evidence, dan verification.

Repository memiliki capability platform yang lebih luas. Namun, public proof scope saat ini berfokus pada control-plane authorization, execution, evidence, dan independent verification melalui milestone P1.6–P1.11. Capability lain perlu dievaluasi berdasarkan dokumentasi, implementation state, dan evidence masing-masing; keberadaannya tidak berarti blanket compliance atau production assurance.

---

## 1. Latar Belakang & Pernyataan Masalah

### 1.1 Fragmentasi Software Engineering

Industri perangkat lunak menghadapi krisis fragmentasi yang sistemik:

- **Multi-bahasa, multi-framework** — Sebuah sistem tunggal kini melibatkan Go, TypeScript, Python, Java, dan Rust secara bersamaan, masing-masing dengan framework, konvensi, dan toolchain-nya sendiri.
- **Drift antara spesifikasi dan implementasi** — Dokumentasi dan kode berjalan menyimpang; tidak ada mekanisme otomatis yang menjamin keselarasan.
- **Kehilangan konteks engineering** — Keputusan arsitektur, ADR, dan pengetahuan organisasi hanya tersimpan di kepala individu, tidak terdokumentasi, dan tidak dapat ditelusuri.
- **Ledakan tooling AI** — Setiap AI coding agent (GitHub Copilot, Claude Code, Cursor, Gemini CLI, Codex, OpenCode) memiliki format konteks dan instruksi yang berbeda, memaksa organisasi memelihara banyak file konfigurasi yang identik isinya namun berbeda formatnya.
- **Ketidakkonsistenan tata kelola** — Tanpa mekanisme penegakan, kebijakan, standar, dan aturan organisasi tidak dieksekusi — hanya menjadi dokumen.

### 1.2 Biaya Ketidakkonsistenan

Dampak dari masalah di atas terukur secara langsung: pengerjaan ulang (*rework*), audit yang mahal, migrasi yang menyakitkan, *knowledge loss* saat anggota tim keluar, dan kesulitan memenuhi kepatuhan regulasi (SOC 2, HIPAA, GDPR) karena kurangnya bukti audit yang dapat diverifikasi.

### 1.3 Tesis

> **Spesifikasi adalah sumber kebenaran tunggal (*single source of truth*). Segala sesuatu — kode, dokumentasi, konfigurasi, konteks AI, artefak deployment — harus diturunkan dari spesifikasi melalui pipeline yang deterministik, tervalidasi, dan dapat diaudit.**

NAEOS dibangun untuk membuktikan tesis ini.

---

## 2. Visi & Misi

### Visi

Membangun platform engineering open-source yang memungkinkan developer dan organisasi **mendeskripsikan sistem mereka sekali**, kemudian membangun, memvalidasi, dan mengevolusi perangkat lunak di berbagai bahasa, framework, dan platform — dengan konstitusi engineering yang ditegakkan secara otomatis.

### Misi

1. Menjadikan spesifikasi deklaratif sebagai sumber kebenaran tunggal seluruh artefak engineering.
2. Menyediakan pipeline kompilasi yang deterministik, tervalidasi, dan dapat diaudit.
3. Menjembatani kesenjangan antara governance, spesifikasi, dan eksekusi melalui policy yang dapat dieksekusi.
4. Membangun jembatan universal menuju seluruh AI coding agent tanpa vendor lock-in.
5. Mewujudkan **kedaulatan teknologi**: platform yang netral vendor, netral bahasa, dan netral cloud.

---

## 3. Prinsip Dasar: Engineering Constitution

NAEOS memformalkan prinsip-prinsipnya dalam **Engineering Constitution** (NAEOS-CON-001) — dokumen normatif tertinggi yang menjadi sumber aturan eksekusi. Hirarki normatifnya:

```mermaid
graph LR
    CONST[Constitution] --> STD[Standards]
    STD --> PROJ[Project Rules]
    PROJ --> LOCAL[Local Rules]
    style CONST fill:#7c4dff,color:#fff,font-weight:bold
```

Dua belas pasal konstitusi:

| # | Pasal | Inti |
|---|-------|------|
| I | **Specification First** | Tanpa spesifikasi = tanpa implementasi |
| II | **Knowledge Preservation** | Seluruh keputusan engineering wajib terdokumentasi (ADR, RFC, API contract) |
| III | **Traceability** | Requirement → Spec → Architecture → Code → Test → Deployment |
| IV | **Single Source of Truth** | Dua artefak resmi tidak boleh menyatakan informasi normatif berbeda |
| V | **Human Accountability** | AI membantu, manusia memutuskan dan bertanggung jawab atas rilis |
| VI | **Security by Design** | Keamanan adalah bagian dari desain sejak awal, bukan tahap akhir |
| VII | **Documentation as Code** | Dokumentasi berversi, direview, divalidasi, dan dikompilasi |
| VIII | **Reproducibility** | Input yang sama menghasilkan output yang identik |
| IX | **Vendor Neutrality** | Tanpa ketergantungan pada satu vendor AI |
| X | **Extensibility** | Perluasan tanpa memodifikasi spesifikasi inti |
| XI | **Quality Before Velocity** | Kecepatan tidak mengorbankan keamanan, maintainability, dan correctness |
| XII | **Continuous Improvement** | Konstitusi berkembang melalui proses RFC dan ADR |

Ciri khas NAEOS: **konstitusi bukan sekadar dokumen** — pasal-pasalnya dikompilasi menjadi aturan yang dapat dieksekusi oleh Rule Engine, dieksekusi oleh Validator dan Compiler, dan diperiksa oleh AI Review:

```mermaid
graph LR
    A[Article] --> B[Rule Generator] --> C[Executable Rule]
    C --> D[Validator] --> E[Compiler] --> F[AI Review]
    style E fill:#08d6ff,color:#05050a,font-weight:bold
```

---

## 4. Arsitektur Platform

### 4.1 Model Berlapis

NAEOS menghubungkan lima lapisan utama:

```mermaid
graph TB
    subgraph L1["Lapisan 5 — Output Layer"]
        NEIR[NEIR Model]
        ART[Artifacts]
        DOCS[Docs]
        AICX[AI Context]
    end

    subgraph L2["Lapisan 4 — Generation Layer"]
        GEN[Generator]
        ADP[Adapters]
        TPL[Template Engine]
    end

    subgraph L3["Lapisan 3 — Reasoning Layer"]
        RG[Reasoning Graph]
        KG[Knowledge Graph]
        TR[Traceability]
    end

    subgraph L4["Lapisan 2 — Validation Layer"]
        PV[Policy Validator]
        RE[Rule Engine]
        DG[Dependency Graph]
    end

    subgraph L5["Lapisan 1 — Specification Layer"]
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

### 4.2 Pipeline Kompilasi

Pipeline inti mengikuti alur deterministik sembilan tahap:

```mermaid
flowchart TB
    IN["Spesifikasi (YAML / JSON / HCL)"] --> P["1. Parse — AST dengan interpolasi variabel"]
    P --> N["2. Normalize"]
    N --> R["3. Resolve — cross-reference ($ref, $include)"]
    R --> B["4. Build NEIR — model engineering terpusat"]
    B --> V["5. Validate — circular deps, port conflict, boundaries"]
    V --> G["6. Build Graph — dependency graph + policy evaluation"]
    G --> S["7. Schedule — penjadwalan DAG berbasis prioritas"]
    S --> GE["8. Generate — multi-bahasa (Go, TS, Python, Java, Rust)"]
    GE --> W["9. Review & Write — governance review + penulisan artefak"]
    W --> OUT["Output: Code, Configs, Docs, AI Context, Artifacts"]
```

Repository juga memiliki capability engineering pendukung. Ketersediaan dan jaminan operasionalnya bergantung pada komponen serta konfigurasi deployment yang dipilih:

- **Stage caching v2** — cache per-tahap berbasis hash SHA-256 NEIR; hit rate dapat diinspeksi via `--profile`.
- **Generasi paralel** — eksekusi adapter secara konkuren didukung; performa aktual bergantung pada workload dan environment.
- **Profiling & memprofiler** — timing/memori per tahap, heap diffing, dan deteksi kebocoran memori.
- **Middleware pipeline** — rantai yang dapat disusun (log, metrics, auth, cache).
- **Event sourcing & observability** — snapshot eksekusi, telemetry tracing, dan WebSocket live updates.

### 4.3 Alur Data End-to-End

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
    CLI-->>User: stdout atau file yang diekspor
```

---

## 5. Komponen Inti

### 5.1 Specification Language v2

Bahasa spesifikasi NAEOS adalah sumber kebenaran tunggal, human-readable, dan machine-validatable:

| Fitur | Sintaks | Kegunaan |
|-------|---------|----------|
| Interpolasi variabel | `${var}` | Referensi nilai dalam spec |
| Variabel lingkungan | `$env{VAR}` | Resolusi dari environment |
| Cross-reference | `$ref{path}` | Referensi antar bagian spec |
| Komposisi file | `$include{file}` | Spec multi-file |
| Fungsi bawaan | `$fn{upper/slug/default/...}` | Transformasi nilai |
| Sektion kondisional | `$if{cond}...$endif` | Konten bersyarat |

Versi 2.0 mendukung **modul kondisional** (field `Condition`), **profil lingkungan** (`ActiveProfile`/`Inherits`), dan validasi berbasis skema dengan auto-check versi minimal.

### 5.2 NEIR — NAEOS Engineering Intermediate Representation

NEIR adalah **model engineering terpusat** yang mewakili sistem. NEIR bukan sekadar AST — model yang terdokumentasi mencakup 15 domain:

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

Ciri teknis NEIR:

- **Lazy loading** — accessor per-seksi; hanya data yang dibutuhkan yang dimuat.
- **Versi skema** — schema registry semver dengan validasi jarak jauh (`naeos schema validate`).
- **Deterministik** — input identik menghasilkan NEIR identik (Pasal VIII).
- **Diff-able** — perbandingan struktural NEIR untuk memantau evolusi sistem.

### 5.3 Generator Multi-Bahasa

| Bahasa | Stack yang didukung | Status |
|--------|---------------------|--------|
| Go | — | Aktif |
| TypeScript | — | Aktif |
| Python | — | Aktif |
| Java | JUnit 5 | Aktif |
| Rust | Axum 0.7 | Aktif |

Setiap adapter menghasilkan artefak yang konsisten: kode, konfigurasi, Dockerfile (5 bahasa), docker-compose, dan manifest Kubernetes.

### 5.4 Kernel & Runtime

- **Service Registry** — registrasi layanan terpusat
- **Event Bus** — pub/sub internal dengan PipelineObserver
- **Telemetry** — spans, batched export, HTTP exporter, Prometheus metrics
- **Lifecycle Management** — health checks, graceful shutdown, WebSocket draining

### 5.5 AI Integration & Compiler

NAEOS compiler mengubah NEIR menjadi **set instruksi AI** untuk 7 target tools:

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

Ditambah:

- **MCP Server** — Model Context Protocol untuk integrasi agent (validate_spec, compile_spec, list_artifacts, get_pipeline_status, export_terraform, list_plugins).
- **Context Bundles** — ringkasan proyek yang dioptimalkan untuk LLM, diperkaya dependency graph, security context, dan cloud resource mapping.
- **AI Compiler Adapter** — streaming kompilasi spesifikasi ke LLM (OpenAI, Anthropic, Ollama) dengan true SSE streaming.
- **Prompt Library** — template prompt YAML terpusat (LLM + compiler adapters) dengan fungsi template kustom.
- **LSP NEIR-aware** — Language Server Protocol untuk spesifikasi YAML: autocomplete, diagnostics, hover, go-to-definition, code actions — integrasi parser nyata.
- **VS Code extension** — generator ekstensi (`naeos dx vscode-gen`) dengan TextMate grammar dan LSP client.
- **AI Constitution** (NAEOS-CON-002) — pasal khusus yang mengatur peran AI dalam engineering, sejalan dengan Pasal V dan IX.

### 5.6 Tata Kelola & Kepatuhan

**Policy & Governance:**
- Policy Evaluator — 8 named operator ditambah sintaks equality legacy key:value; 5 aturan bawaan
- Artifact Review — pemeriksaan artefak terhadap aturan governance
- Audit Trail — jejak keputusan yang dapat ditelusuri
- RBAC hierarkis — role admin/developer/viewer dengan parent chain dan deny rules; 4 template kepatuhan (auditor, SOC2, GDPR, HIPAA)

**Keamanan enterprise:**
- **SSO** — OIDC (discovery, JWKS RSA verification, auth code flow), SAML 2.0, LDAP (TCP/TLS, ASN.1 BER)
- **Audit berantai** — HashedAuditor (SHA-256 chain dengan verifikasi tamper), EncryptedAuditor (AES-256-GCM), export cloud (AWS SigV4, GCS HMAC, Azure SharedKey)
- **Compliance frameworks** — SOC 2 (8 kontrol CC1.1–CC8.1), HIPAA (11 kontrol 164.308–164.312), GDPR (8 artikel), dengan `GenerateReport()` dan CLI `naeos compliance`. Template dan report ini adalah alat bantu engineering; bukan sertifikasi atau penetapan kepatuhan regulasi.

**Keamanan teknis:**
- Rate limiting API key, body size limits, CORS whitelist, X-Request-ID propagation
- Plugin WASM sandbox dengan verifikasi tanda tangan SHA-256
- OAuth2 nyata (Google, GitHub), OIDC discovery + JWKS
- Typed error system dengan 15 kode error + sentinel errors

Capability ini berada pada level repository. Keberadaannya tidak berarti setiap fitur aktif, terhubung ke public control plane, di-deploy ke produksi, atau telah diaudit secara independen.

### 5.7 Ekosistem Marketplace

| Marketplace | Fungsi | Konten |
|-------------|--------|--------|
| **Profile** | Publish, search, download | 5 profil industri bawaan: SaaS, AI Agent, FinTech, Healthcare, Government |
| **Plugin** | Install/uninstall/search | Runtime WASM (wazero), hot-reload, event bus, registry publik |
| **Template** | Publish starter project | Scaffolding dengan CI/CD, SDK, dan WASM entry point |

Plugin dapat dieksekusi dengan aman melalui **sandbox JSON-over-stdin/stdout** dan **WASI**, dengan verifikasi signature dan lazy loading.

---

## 6. Diferensiasi: NAEOS vs Pendekatan Konvensional

| Dimensi | Approach Konvensional | NAEOS |
|---------|----------------------|-------|
| Sumber kebenaran | Banyak (kode, docs, wiki, chat) | Specification dan NEIR menyediakan model bersama untuk workflow yang didukung |
| Kode & spec | Drift seiring waktu | Validation dan generated artifacts dapat mengurangi bentuk drift tertentu; review tetap diperlukan |
| Konteks AI | File manual per tool, mudah usang | Artefak konteks dapat dihasilkan untuk format agent yang didukung |
| Governance | Dokumen statis, tidak dieksekusi | Komponen policy dan validation menegakkan aturan terpilih yang dikonfigurasi |
| Traceability | Manual, tidak lengkap | Run/evidence record dari repository menghubungkan input dan output tertentu |
| Kepatuhan | Audit manual, mahal | Helper pelaporan dan audit record; bukan sertifikasi atau attestasi kepatuhan |
| Perluasan | Fork atau tooling terpisah | Capability plugin, profile, dan template tersedia; tingkat kematangan dan cakupan deployment bervariasi |

---

## 7. Posisi Rilis & Roadmap

### Rilis yang telah dicapai

- **v0.x** — Fondasi: parser, NEIR, pipeline, CLI, compiler multi-adapter, integrasi AI, dan komponen cloud.
- **v1.x** — Stabilitas: database layer, hardening, prompt library, dan observability dashboard.
- **v2.x** — Platform: Supabase integration, NEIR v2.0, RBAC hierarkis, OAuth2/OIDC, SSO (SAML 2.0, LDAP), compliance frameworks, audit chain, LSP, VS Code extension, distributed builds, dan pipeline profiling.
- **v3.0.0** — Rilis ekosistem: fitur baru, changelog, migration guide, dan deprecation notices.
- **v3.1.0** — Rilis performa: pipeline caching, run-level profiling, pola arsitektur, dan penguatan plugin WASM.
- **v3.2.0** — Rilis operasional: daemon `naeos serve`, policy registry, control plane, runtime execution gateway, evidence store, independent verification, dan MCP capabilities.
- **v3.3.0** — Rilis supply-chain: SBOM CycloneDX, penandatanganan artefak Ed25519, dan SBOM verifier.
- **v3.4.0** — Rilis deployment: scaffolding Helm chart, bundle air-gapped, dan config providers.
- **v3.5.0** — Rilis observability & control plane: tracing OTLP, alerting SLO, ekspor SIEM, dan investor-demo control plane.
- **v3.6.0** — Rilis unified control plane: authorization, approval, evidence tamper-evident pada investor demo, serta penguatan supply-chain.
- **v3.7.1** — External-adoption hardening: execution-gateway conformance, durable replay protection, request-bound evidence, WASM containment conformance, dan REST API v2 hardening.

### Cakupan proof publik saat ini

Proof publik harus dibaca dalam batas eksplisit berikut:

- **Public Control Plane:** website memanggil API investor-demo yang ada untuk mengevaluasi authorization request dan mencatat decision. Endpoint yang didemonstrasikan tidak menjalankan side effect dan tidak mengeksekusi aksi produksi. Composition root yang dideploy tetap service demo/investor-demo, bukan production Control Plane runtime.
- **Golden Path:** workflow CLI lokal yang reproducible dari specification, NEIR, validation, policy rejection, AI context, authorized generation, artifacts, hingga traceable run evidence.
- **Independent verification:** P1.11 memverifikasi serialized canonical `EvidenceBundle` dalam mode read-only. Proses ini tidak menjalankan ulang policy atau mengeksekusi action.
- Proof tersebut tidak membuktikan production readiness, customer adoption, certification, blanket compliance SOC 2/HIPAA/GDPR, atau keamanan setiap integrasi AI-agent/provider.

### Strategi eksekusi saat ini

Proyek memprioritaskan proof dan adoption sebelum feature expansion berikutnya:

1. **P0 — Public consistency:** sinkronkan website, SEO, whitepaper, FAQ, About, dan dokumentasi publik.
2. **P1 — Golden Path:** jadikan P1.6–P1.10 sebagai proof developer yang reproducible, dengan P1.11 sebagai independent verification.
3. **P2 — External adoption:** bekerja dengan 5–10 developer atau repository pertama dan mengumpulkan evidence, friction, dan failure modes.
4. **P3 — Ecosystem:** prioritaskan SDK, integrations, dan marketplace berdasarkan kebutuhan adoption yang berulang.
5. **P4 — Commercialization:** evaluasi Cloud/Enterprise setelah tersedia evidence technical adoption.

Tahapan ini adalah execution stages, bukan software release versions. Lihat [ROADMAP.md](ROADMAP.md) untuk roadmap eksekusi publik saat ini.

## 8. Model Lisensi & Tata Kelola Proyek

- **Lisensi**: Apache License 2.0 — bebas digunakan, dimodifikasi, dan didistribusikan; komersial dan internal diizinkan dengan atribusi.
- **Governance dokumen**: seluruh standar mengikuti alur NES (NAEOS Engineering Specification), ADR (Architecture Decision Record), dan RFC dengan review wajib.
- **CI/CD**: GitHub Actions menyediakan pemeriksaan repository untuk test, dokumentasi, keamanan, dan sign-off kontribusi. Pemeriksaan yang diwajibkan untuk merge bergantung pada konfigurasi branch protection/ruleset.
- **Rilis**: GoReleaser multi-platform (linux/darwin/windows × amd64/arm64) + Docker image multi-arch + blog post otomatis (EN/ID) per rilis.

---

## 9. Kasus Penggunaan yang Ditujukan (Ilustratif)

| Skenario | Potensi Nilai |
|----------|---------------|
| **Tim multi-bahasa** | Menggunakan model spesifikasi bersama untuk menghasilkan kode, konfigurasi, dan AI context pada adapter yang tersedia; cakupan aktual bergantung pada konfigurasi adapter. |
| **Tim yang mengadopsi AI coding agents** | Menghasilkan konteks untuk agent dan mengevaluasi batas policy/authorization; integrasi memerlukan validasi per adapter. |
| **Organisasi dengan kebutuhan governance** | Mengevaluasi policy evaluation, audit records, dan helper pelaporan compliance; tidak menyatakan sertifikasi atau attestasi kepatuhan. |
| **Proyek multi-cloud** | Mengevaluasi artefak infrastruktur jika adapter dan template provider terkait tersedia. |
| **Platform yang terus berkembang** | Melacak perubahan specification/NEIR tertentu melalui tooling repository; tingkat kematangan berbeda antar-subsystem. |
| **Tim yang menegakkan kualitas** | Menggunakan validation dan test workflow yang terdokumentasi; tidak ada jaminan correctness menyeluruh. |

## 10. Risiko & Pertimbangan Adopsi

- **Cakupan integrasi** — Cakupan adapter dan provider harus divalidasi untuk setiap target runtime dan deployment.
- **Kematangan operasional** — Public demo dan Golden Path lokal adalah proof dengan batas tertentu. Penggunaan produksi memerlukan gate terpisah untuk persistence, security, observability, recovery, dan deployment.
- **Interpretasi compliance** — Template dan helper pelaporan bukan sertifikasi, opini audit, atau bukti kepatuhan hukum/regulasi.
- **Kematangan ekosistem** — Marketplace dan plugin perlu dievaluasi berdasarkan artefak yang benar-benar tersedia dan status pemeliharaannya; whitepaper ini tidak mengklaim angka adopsi komunitas.
- **Kurva belajar spesifikasi** — Tim perlu memahami model spesifikasi dan batas artefak yang dihasilkan.
- **Nondeterminisme AI** — AI tetap merupakan komponen pendukung; policy, authorization, verification, dan akuntabilitas manusia atas rilis harus tetap eksplisit.

## 11. Kesimpulan

NAEOS menghubungkan specification-first engineering dengan batas governance dan execution yang eksplisit untuk AI coding agents. Policy dan authorization menentukan tindakan yang boleh dilanjutkan; runtime dan observation menjelaskan apa yang terjadi; durable evidence dan independent verification membuat hasilnya dapat diperiksa.

Proyek masih dalam pengembangan aktif. Klaim publik dibatasi pada proof path yang terdokumentasi dan dapat direproduksi serta capability yang terkait dengan versi rilis tertentu. Production readiness, kepatuhan regulasi, adopsi pelanggan, dan cakupan universal seluruh provider memerlukan evidence terpisah.

Dengan lisensi Apache License 2.0, NAEOS mengundang developer, evaluator, dan integration partner untuk memeriksa repository, mereproduksi proof yang terdokumentasi, dan memvalidasi batasnya terhadap kebutuhan engineering masing-masing.

---

*NAEOS OSS — "Engineering With Discipline"*

*Public draft ini menjelaskan capability yang didukung repository dan proof path dengan batas yang jelas pada software release v3.7.1 dan engineering milestone P1.11. Evaluator perlu memeriksa implementasi dan dokumentasi terkait untuk memahami cakupan serta batas setiap capability.*
