# IR-05 — NAEOS Third-Party License Register

Status: Draft / inventory template; completeness not yet verified  
Version: 0.1  
Parent control: IR-01  
Transfer authorization: NONE

## 1. Purpose

This register records third-party materials, software, licenses, contributor rights, and contractual restrictions that may limit what can be included in an inbreng. It prevents third-party or open-source rights from being misrepresented as assets owned by the proposed transferor.

## 2. Known baseline

- NAEOS repository license baseline: Apache-2.0.
- Contribution acceptance: DCO-based.
- DCO does not transfer copyright to the founder or company.
- Existing Apache-2.0 license grants and patent grants must be respected.
- Repository NOTICE and third-party policy must be checked against the exact source snapshot and dependency graph for each asset tranche.
- Existing repository third-party policy identifies at least the MySQL driver under MPL-2.0 and website/build-time dependencies as requiring attribution/license attention. This is not a complete current SBOM or dependency inventory.

## 3. Register schema

| Field | Description |
|---|---|
| TP-ID | Unique third-party record identifier |
| Component/material | Exact package, file, artwork, dataset, text, API, or service |
| Version/revision | Exact version or commit |
| Source | Upstream URL or contract source |
| License/terms | SPDX identifier or exact contractual terms |
| Scope used | Files/modules/products where used |
| Modifications | Whether and how the material was modified |
| Obligations | Attribution, NOTICE, source disclosure, patent, redistribution, restrictions |
| Rights holder | Upstream author/vendor, if known |
| Evidence | Lockfile, SBOM, license text, NOTICE, agreement, source snapshot |
| Transfer impact | Excluded, license-only, conditional, or review required |
| Reviewer/status | Reviewer, date, decision, open issue |

## 4. Initial known records and open inventory

| TP-ID | Material | Known license/terms | Current treatment |
|---|---|---|---|
| TP-001 | NAEOS repository code and contributions | Apache-2.0; DCO contribution process | Do not treat all contributions as founder-owned; preserve existing grants |
| TP-002 | MySQL driver identified in repository NOTICE/policy | MPL-2.0 | Verify exact version, modified files, and applicable notice/source obligations |
| TP-003 | Website/build-time dependencies | Mixed; exact current inventory not included in this register | Generate current SBOM and license inventory |
| TP-004 | Other runtime/development dependencies | Not fully enumerated here | Generate lockfile-based inventory and review all licenses |
| TP-005 | AI-assisted/generated materials | Tool/provider terms and source prompts/materials may apply | Record tool, terms, input sources, human review, and provenance per artifact |
| TP-006 | External datasets, fonts, images, icons, templates, APIs | Not yet fully inventoried | Identify source and terms; hold unclear items |
| TP-007 | Contractor, collaborator, customer, or partner materials | Contract-specific; not yet reconciled | Locate agreements and confirm rights/consents |

## 5. Required verification procedure

For each tranche:
1. Pin the exact repository commit and relevant release/artifact versions.
2. Generate SBOM from the actual lockfiles/build outputs.
3. Run license and attribution scans.
4. Reconcile generated results with LICENSE, NOTICE, THIRD-PARTY policy, and vendored files.
5. Identify modified copyleft components and their file-level obligations.
6. Review AI tool terms and source material for generated artifacts where relevant.
7. Inspect contracts, API terms, datasets, fonts, images, and other non-package materials.
8. Record exceptions, reviewer, evidence digest, and disposition.
9. Exclude third-party-owned material from the inbreng asset value unless a separately transferable right is established and the legal instrument accurately describes that right.

## 6. Decision vocabulary

- OWNED — evidence supports ownership by the proposed transferor (not inferred from use).
- LICENSED — use is governed by a license; do not describe the underlying work as owned.
- RESTRICTED — additional obligations or limits apply.
- UNKNOWN — source/license/terms unresolved; HOLD.
- EXCLUDED — not part of the proposed inbreng.

## 7. Current conclusion

The register is a template and partial baseline, not a completed SBOM or exhaustive license audit. Third-party completeness is NOT VERIFIED. Any unresolved material license, attribution, patent, or contract obligation blocks the affected asset from the Eligible Asset Schedule.

## 8. Privacy and security

Do not place credentials, private keys, personal identity records, confidential contracts, or customer data in this public register. Use access-controlled evidence storage and reference evidence IDs/digests here.


## 9. Maintainer audit addendum — 7 December 2026

A targeted review of the repository's `go.mod` baseline identified `github.com/go-sql-driver/mysql` at version **v1.10.1**. The repository `NOTICE` identifies the MySQL driver as **MPL-2.0** and describes it as unmodified. This is a targeted dependency observation, not a complete dependency or license reconciliation.

The full Go module graph, web/build-time dependencies, runtime and development dependency sets, vendored assets, generated artifacts, fonts/images/icons, datasets, API/service terms, and contract materials remain to be reconciled against a pinned repository snapshot. A complete SBOM has not been produced or verified in this audit. Third-party completeness therefore remains **NOT VERIFIED**. Do not infer that the identified MySQL driver is the only third-party obligation.


## 10. Dependency manifest and notice coverage audit — 7 December 2026

The current `main` tree was enumerated recursively (2,754 entries; response not truncated). Dependency/build manifests identified include:

- Root Go module: `go.mod` + `go.sum`.
- Outreach service: `services/naeos-outreach/go.mod` (module currently declares no third-party requirements).
- Website: `site/package.json` + `site/package-lock.json`.
- WebSocket worker: `infra/ws-worker/package.json` + `infra/ws-worker/package-lock.json`.
- Additional example manifests: `examples/demo-cli/.run/generated/go.mod` and `examples/demo-cli/.run/generated/package.json`; `examples/templates/microservices-go/go.mod`.
- Container/build contexts include root `Dockerfile`, `Dockerfile.control-plane`, `Dockerfile.evidence-verifier`, `Dockerfile.release`, and service/example Dockerfiles.

The root `NOTICE` states that a machine-readable CycloneDX SBOM is published with each release and describes selected Go/npm/CDN licensing. `site/THIRD-PARTY-NOTICES.md` separately lists runtime CDN assets (fonts, Umami, xterm.js, swagger-ui). The repository also contains a CycloneDX license-completeness release gate (historical NOTICE change: 3 October 2026). These repository declarations and gates are useful evidence of intended controls, but they are not a substitute for inspecting a pinned release SBOM and matching it to the current manifests and distributed artifacts.

A targeted read of the current root `go.mod` confirms direct and indirect modules including `github.com/go-sql-driver/mysql` v1.10.1; root `NOTICE` identifies this dependency as MPL-2.0 and unmodified. Website package metadata includes build-time dependencies such as `sharp`; root `NOTICE` identifies `@img/sharp-libvips-*` as LGPL-3.0-or-later build-time binaries, and records other selected npm licensing. This audit did not independently resolve every transitive package license, all platform-specific optional packages, generated/example dependencies, container base-image licenses, or CDN/provider terms.

**Disposition:** manifest discovery is expanded, but a reproducible SBOM-to-lockfile-to-artifact reconciliation was not generated or independently verified in this pass. Third-party completeness remains **NOT VERIFIED**. Obtain a pinned release SBOM, verify its digest and CycloneDX contents, compare against all manifests/lockfiles and shipped artifacts, and record unresolved/unknown licenses before any asset is marked eligible.


## 11. Release SBOM generation and signature evidence — 7 December 2026

A read-only audit of the immutable v3.6.0 release and its exact tag workflow found the following evidence:

- The tag resolves to commit `7fa1487092551914a72578a327a88485c3921df2`.
- The Release workflow's `Generate and verify SBOM` step completed successfully. At that tag, the command generated a CycloneDX BOM using `naeos sbom generate --modules` and ran `naeos sbom verify` against the generated file. This supports that the release-time module SBOM was generated and passed the tool's then-current verification; it does not prove coverage of npm packages, CDN assets, container base images, example manifests, or every shipped non-Go component.
- The Release workflow's `Verify release signatures` step completed successfully. Its log reports Ed25519 signature verification PASS for `naeos_3.6.0.bom.json` and other release artifacts. The BOM signature sidecar is published with the release. The release asset metadata reports the BOM SHA-256 digest as `53ebafab645e7be13d97e3555b90e3e918693c71bb314052fcb0c55eed8161fb`; the workflow log reports the signed BOM content hash as `b18034801ce625e4d836426b24a8d9efe978dead9fa9788e98dda2c6b129f50e`. These are distinct digest contexts and must not be treated as interchangeable without verifying the exact file bytes and digest algorithm/input.
- The separate GoReleaser workflow completed successfully. The primary Release workflow failed at `Create GitHub Release` because it attempted to delete/re-upload assets on an immutable GitHub release (`Cannot delete asset from an immutable release`). Earlier build, SBOM generation/verification, signing, and signature verification steps succeeded. The release already existed and its assets were immutable; the failed step is a release-publication/update failure, not an SBOM verification failure.
- The release SBOM binary contents were not independently retrieved for line-by-line CycloneDX component/license review in this audit. The workflow logs prove the generation and command-level verification steps, not that the generated Go module inventory covers every other manifest or distributed artifact.

**Revised conclusion:** the statement that no release SBOM has ever been generated/verified is superseded. A v3.6.0 module-scoped CycloneDX SBOM was generated and passed the release workflow's verification command, and its signature verification passed. However, a reproducible SBOM-to-all-lockfiles-to-shipped-artifacts reconciliation remains NOT VERIFIED. Third-party completeness remains NOT VERIFIED; TP-003, TP-004, TP-006, and TP-007 remain open/HOLD until their respective scope is reconciled.
