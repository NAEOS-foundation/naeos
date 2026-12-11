# IR-03 — NAEOS Ownership & Provenance Report

Status: Draft / evidence collection  
Version: 0.1  
Parent control: IR-01  
Proposed transferor: Founder individually, only for proven transferable rights  
Conclusion: NO blanket ownership conclusion

## 1. Purpose

This report defines the evidence standard for establishing the chain of title and provenance of each candidate NAEOS asset. It does not certify that the founder owns all NAEOS materials.

## 2. Known baseline

- The founder has stated that all GitHub accounts currently contributing to NAEOS are controlled by the same individual.
- The founder has described NAEOS as AI-assisted and human-directed.
- Repository licensing baseline is Apache-2.0.
- Contributions are accepted under DCO-based controls.
- Source code provenance is classified as MIXED.
- Existing repository policy explicitly states that DCO is not copyright assignment.
- Patent status is NOT FILED.
- NAEOS brand origin is PROJECT; legal title remains unresolved.

These are baseline statements and policy facts; they are not a substitute for asset-level proof.

## 3. Required evidence by asset class

### 3.1 Source code

For each file or logically separable module:
- path and content hash;
- introducing and material modifying commits;
- author/committer and verified account identity evidence held privately;
- DCO/sign-off evidence;
- pull request and review context;
- whether code was written by a human, AI-assisted, generated, copied, or adapted;
- upstream source and dependency/license references;
- employer, contractor, collaboration, or assignment obligations if any;
- applicable repository license and notices;
- evidence of any separate assignment to the proposed transferor.

A DCO sign-off supports contributor certification under the project contribution process; it is not a copyright assignment to the founder or company.

### 3.2 Architecture, specifications, and documentation

Record dated source documents, revision history, authorship, decision records, AI-assistance classification, copied/reference material, and human creative contribution. Separate abstract ideas, methods, and technical facts from protectable expression and any patentable technical contribution.

### 3.3 Inventions and patents

For each invention disclosure, identify human inventor(s) based on contribution to conception of claimed subject matter, contemporaneous notes, experiments, prototypes, claim mapping, disclosure history, and any contractual/employment obligations. AI tools are not recorded as human inventors. Account control or code authorship alone does not determine inventorship.

### 3.4 Trademark and brand

Identify each word mark, logo, visual asset, creator, commissioning party, source file, date of first use, public use, domain association, prior agreements, and any existing applications/registrations. Do not represent an unfiled mark as registered or company-owned.

### 3.5 Domain and digital accounts

Collect registrar/hosting account holder, registrant data, purchase invoices, renewal records, terms of service, transfer restrictions, and evidence of control. Access credentials must never be included in the register.

## 4. Evidence grading

- A — primary contemporaneous evidence: signed agreement, verified source record, original design record, registrar statement, official filing.
- B — corroborating evidence: dated issue/PR, correspondence, invoice, review record, version history.
- C — retrospective statement or inference: founder declaration, reconstructed chronology, account-control statement.
- U — unavailable or unresolved.

A material ownership conclusion should not rely solely on C-grade evidence where primary evidence should reasonably exist. Gaps must remain explicit.

## 5. Chain-of-title tests

For each proposed right:
1. Identify the original creator/inventor and the legal nature of the right.
2. Identify the first rights holder under applicable law and any relevant contract.
3. Trace every transfer, license, waiver, or encumbrance.
4. Confirm the proposed transferor currently holds the right or has authority to contribute it.
5. Confirm the right is transferable and define the exact scope.
6. Preserve pre-existing public licenses and third-party grants.
7. Link the conclusion to evidence IDs and reviewer.

## 6. Required outputs

- Contributor and account-to-person mapping (restricted).
- File/module provenance matrix (restricted).
- Design/document authorship matrix.
- Invention disclosure and inventor matrix (restricted).
- Public disclosure timeline.
- Chain-of-title matrix.
- Exception and unresolved-issue list.
- Signed reviewer conclusion for each asset proposed as eligible.

## 7. Current conclusion

No blanket statement that all NAEOS source code, documentation, architecture, brand, or inventions are owned exclusively by the founder is supported by the currently recorded baseline. The initial status for all candidate asset classes remains HOLD pending asset-level evidence.

## 8. Approval boundary

A completed provenance report is an input to legal clearance. It does not itself assign rights, authorize a capital contribution, or establish company ownership.


## 9. Maintainer audit addendum — 7 December 2026

An earlier preliminary review sampled 300 commits. That sample was superseded on 7 December 2026 by the repository-wide commit-list pagination recorded in Section 10. The earlier sample is retained here as audit history only; it is not the current history-inventory count and does not establish title to any file, module, design, or invention.

Remaining work includes per-file/module introduction and material-change mapping, contributor and account identity reconciliation in restricted storage, upstream/copied-source checks, AI-assisted artifact provenance, and review of employment, contractor, collaboration, and other assignment obligations. The current founder statement that contributing GitHub accounts are controlled by one individual remains C-grade retrospective evidence and does not by itself prove copyright ownership or inventorship.

Corporate status note: any statement that PT Velora Teknologi Indonesia currently has a single shareholder or has authority to accept an inbreng is founder-provided pending verification against current official corporate records and notarial advice. Do not infer corporate authority from GitHub account control or project administration.


## 10. Repository-wide history pagination — 7 December 2026

A complete pagination pass of the GitHub Commits API for the current `main` ref returned **1,606 commit records across 17 pages** (16 pages of 100 and a final page of 6). The oldest reachable commit returned was `679a3fe4f070adefaefc6029182e298d6ad49acf`, dated 9 July 2026; the first page begins at the then-current `main` head `9c4648b149891f5d082ad29f13ba1be73ba6e06b`. This replaces the earlier 300-commit sample as a repository-wide commit-list inventory for the queried ref.

Targeted per-path histories returned: `README.md` 54 commits; `NOTICE` 7; root `go.mod` 46; `site/package-lock.json` 21; `infra/ws-worker/package-lock.json` 9; `legal/IP-OWNERSHIP.md` 2; and `legal/THIRD-PARTY.md` 1. These are path-history observations, not title findings.

**Limitations:** the commit-list pagination establishes the set of commits reachable from the queried `main` ref at audit time; it does not enumerate unreachable commits, deleted refs, private forks, external source repositories, all file-level histories, or prove the identity/legal capacity of any author. Merge commits, imported material, generated artifacts, external contributions, and work created under employment/contract obligations still require asset-level attribution. The repository-wide history pagination is therefore complete for the queried ref, but chain-of-title remains **NOT VERIFIED**.


## 11. Core security code provenance sample — 7 December 2026

### Scope and method

A read-only, targeted path-history review was performed against the current `main` tree for selected identity, authentication, policy, control-plane, runtime-evidence, and capability-boundary files. For each selected path, the GitHub Commits API path filter was queried with up to 100 records; all returned histories in this sample were below that page limit. File headers and current blob identifiers were also inspected. This is a targeted sample, not a complete `git blame` or every-line authorship analysis.

### Selected file-history observations

| File | Returned path commits | Observed author-account names |
|---|---:|---|
| `internal/api/identity_adapter.go` | 1 | bayu priatno |
| `internal/api/jwt.go` | 14 | bayu priatno; Bayu; ubet1303 |
| `internal/identity/token_profile.go` | 1 | bayu priatno |
| `internal/governance/policy/evaluator.go` | 14 | bayu priatno; velora-OS; Bayu; NAEOS Core Team |
| `internal/governance/policy/context.go` | 5 | bayu priatno |
| `internal/governance/policy/registry.go` | 5 | bayu priatno; Bayu |
| `internal/controlplane/evaluator.go` | 8 | bayu priatno; Bayu; indoblockforge |
| `internal/controlplane/gateway.go` | 15 | bayu priatno; Bayu; indoblockforge |
| `internal/controlplane/model.go` | 6 | bayu priatno; Bayu; indoblockforge |
| `internal/controlplane/authorization_decision_service.go` | 1 | bayu priatno |
| `internal/controlplane/production_auth.go` | 5 | bayu priatno |
| `internal/controlplane/production_runtime.go` | 6 | bayu priatno |
| `internal/runtime/gateway/runtime_evidence.go` | 2 | bayu priatno |
| `internal/evidence/durable_runtime_event_ledger.go` | 7 | bayu priatno |
| `internal/pluginhost/capability.go` | 1 | bayu priatno |
| `internal/auth/auth.go` | 12 | bayu priatno; Bayu; ubet1303; velora-OS |
| `internal/auth/rbac.go` | 5 | bayu priatno; Bayu; ubet1303 |
| `internal/auth/oidc_provider.go` | 4 | bayu priatno; Bayu |
| `internal/auth/sso.go` | 4 | bayu priatno; Bayu |
| `internal/controlplane/repository_evaluator.go` | 1 | bayu priatno |

The current file headers inspected in this sample carry Apache-2.0 SPDX identifiers and contributor/project copyright notices. Such headers identify the repository's licensing declaration; they do not independently establish the natural-person owner or prove a valid assignment.

### Specific provenance exceptions observed

- Control-plane introduction commits `65b111df276b118549ca0f0b504e775387287fe8`, `7825d22f473a828b603a1c5edc14b2ac65d800f6`, and `3ca01110a998acab3310261db6097de35883bfe6` are attributed in GitHub metadata to `indoblockforge` and each message contains `Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>`. These are direct AI-assistance indicators for the affected control-plane changes. The exact human creative contribution and code-level AI-generated portions have not yet been independently mapped.
- Commit `727548b82911dd7641b596e3891664fb308dff75`, touching `internal/api/jwt.go`, `internal/auth/auth.go`, and `internal/auth/rbac.go` among other files, is attributed to `ubet1303`.
- Commit `bb0f1a87cb5a93abe05fada1a1ed4bcbb17120d7`, touching `internal/auth/auth.go` and other files, and commit `2a581cabbefcb03f61165f281350ed2007d58a70`, touching `internal/governance/policy/evaluator.go`, are attributed to `velora-OS`.
- Commit `615904d4d9c36a3e12b61048b77b95642c4e37ac` is attributed to the Git author label `NAEOS Core Team`; the GitHub commit response did not resolve a corresponding GitHub user ID for that author. The commit includes policy and governance files, including `internal/governance/policy/evaluator.go`.
- The inspected commit messages for the specific commits above did not contain a `Signed-off-by` trailer. This is a bounded observation about those commit objects, not a statement about every historical commit or any separate attestation outside the commit message.

### Founder account-control statement and limits

The founder previously stated that the GitHub accounts contributing to the project, including historical accounts, are controlled by the founder. This is recorded as a founder attestation (evidence grade C) and is not independently verified by this repository review. It does not, by itself, establish that every line was personally authored, resolve the `NAEOS Core Team` author label, establish rights in AI-assisted material, eliminate employer/contractor or third-party rights, or prove a copyright assignment.

### Updated finding and required action

**NAEOS-001 remains MIXED / HOLD.** The selected histories show multiple Git author labels and explicit Copilot co-author metadata in early control-plane commits. Before any asset is marked ELIGIBLE:

1. Map each affected file/line range to the introducing and materially modifying commits, including merge/import/generated history.
2. Reconcile the account labels above to the founder's private account-control evidence; resolve the `NAEOS Core Team` author identity or keep the affected portions unresolved.
3. Inventory AI-assisted code changes and document human direction, review, modification, and protectable human contribution; retain relevant tool terms and source provenance.
4. Review the missing `Signed-off-by` trailers on the sampled historical commits against the repository contribution policy and determine whether separate reliable attestations or permissions exist. Do not backfill or fabricate historical sign-offs.
5. Review contracts, employment obligations, upstream sources, dependencies, and any third-party rights for the affected modules.
6. Preserve Apache-2.0 and all existing third-party grants; do not treat DCO as an assignment.

No code ownership conclusion or transaction eligibility is established by this sample. No rights transfer, license grant, corporate change, or filing is authorized by this report.


## 12. DCO trailer reconciliation for sampled core paths — 7 December 2026

A second pass checked the current path-history responses for seven core files. This pass refines Section 11: absence of a DCO trailer is commit-specific and must not be generalized to an entire file or all contributors.

### Observations

- The three sampled Copilot-co-authored control-plane introduction commits (`65b111d`, `7825d22`, `3ca0111`) have no `Signed-off-by` trailer in their commit messages.
- The sampled historical commits attributed to `ubet1303` (`727548b`) and `velora-OS` (`bb0f1a8`, `2a581ca`) also have no `Signed-off-by` trailer in their commit messages.
- The sampled `NAEOS Core Team` policy/specification commit (`615904d`) has no `Signed-off-by` trailer in its commit message.
- The initial sampled `internal/auth/auth.go` and `internal/auth/rbac.go` changes attributed to `ubet1303` / `Bayu` in July 2026, and the September 2026 commit that introduced SPDX/NOTICE/DCO governance (`c351227`), have no `Signed-off-by` trailer in their commit messages.
- Later material changes by the founder-attributed GitHub account do include sign-off trailers. Examples include `internal/controlplane/evaluator.go` commits `36d96c7`, `8acb19a`, `9184633`; `internal/controlplane/gateway.go` commits `0f4fca4`, `7a9f436`, `a6180b6`, `c322bf9`; `internal/governance/policy/evaluator.go` commits `8160501`, `daf7981`, `0ddad07`; and `internal/api/jwt.go` commits `0813171`, `7b6cd6c`, `9eee8ca`. These later trailers evidence sign-off on those particular commits only; they do not retroactively sign off earlier commits or transfer copyright.

### Interpretation

The repository history shows a mixed chronology: some early commits lack DCO trailers, while later commits include them. The absence of a trailer is not by itself proof that a contributor did not agree to project terms or that the project lacks a license grant; equally, a later trailer cannot be treated as a retroactive cure or assignment. Review the contribution policy in force at each contribution date, PR records, any contemporaneous attestations, and applicable license/contract evidence.

**Required disposition:** retain the affected early changes as provenance exceptions pending evidence review. Do not amend historical commit messages, fabricate attestations, rewrite history, or claim retroactive DCO compliance. Keep NAEOS-001 MIXED / HOLD until the legal effect and rights chain for each affected contribution are established.


## 13. Origin and PR-context audit for earliest sampled security paths — 7 December 2026

### Scope

A read-only follow-up examined the earliest returned path-history entries and their introducing commit objects for `internal/auth/auth.go`, `internal/auth/rbac.go`, `internal/api/jwt.go`, and `internal/governance/policy/evaluator.go`. The review also checked GitHub's commit-to-pull-request association endpoint for selected later commits. This remains a targeted origin review, not a complete line-level authorship, upstream-code similarity, or legal title analysis.

### Earliest path-introduction observations

| Path | Earliest returned introducing commit | Git author metadata | Observed change |
|---|---|---|---|
| `internal/auth/auth.go` | `970aa18c671185eedc6efb53212ca8873037f74a` (11 Jul 2026) | `Bayu <bayu@naeos.dev>` | File added with initial user, role, permission, RBAC and manager implementation |
| `internal/api/jwt.go` | `76273a722f1470419fca698f5225a66d62667ed7` (11 Jul 2026) | `Bayu <bayu@naeos.dev>` | File added with initial HMAC-SHA256 JWT generation/validation implementation |
| `internal/auth/rbac.go` | `71139bd30576ce14a5de9048c0e2e539b2ac11b2` (20 Jul 2026) | `Bayu <bayu@naeos.dev>` | File added with resource/action constants and default role-permission definitions |
| `internal/governance/policy/evaluator.go` | `ae60980f3a784577db461e51b6e575bc2aa7d252` (9 Jul 2026) | `bayu911-source` / `bayu priatno` | Initial file added with evaluator interface and a minimal default evaluator |

The later July and September changes are not the original creation of these files. For example, `727548b` (PR #33) modified existing JWT/RBAC/auth code and added tests; `bb0f1a8` (PR #22) changed error handling in `auth.go`; and `2a581ca` (PR #100) modified the policy evaluator's JSON/YAML tags. PR #22 and PR #33 were merged in July 2026; PR #100 was merged in September 2026. Their commit metadata still carries the distinct Git author labels recorded in Section 11.

### PR and commit-context observations

- GitHub associates `bb0f1a87cb5a93abe05fada1a1ed4bcbb17120d7` with PR #22, authored by `velora-OS`, merged 20 July 2026.
- GitHub associates `727548b82911dd7641b596e3891664fb308dff75` with PR #33, authored by `ubet1303`, merged 22 July 2026.
- GitHub associates `2a581cabbefcb03f61165f281350ed2007d58a70` with PR #100, authored by `velora-OS`, merged 13 September 2026.
- The API returned no associated pull request for the sampled earliest commits `970aa18`, `76273a7`, `ae60980`, and `71139bd`, nor for the sampled `NAEOS Core Team` commit `615904d`. This is an API observation, not proof that no review, discussion, or other agreement existed outside a linked PR.
- The commit messages inspected for the earliest introducing commits and the selected later commits do not contain a `Signed-off-by` trailer. This remains a commit-specific observation; no historic trailer was added or inferred.

### Assessment and limits

This follow-up improves chronology: the initial auth implementation and JWT implementation were introduced in commits whose Git author metadata says `Bayu`; the RBAC constants/default roles were added in a separate `Bayu` commit; the policy evaluator's initial skeleton was attributed to `bayu911-source`; and selected later changes were made under `ubet1303`, `velora-OS`, and `NAEOS Core Team` labels. The founder's prior statement that these accounts were under their control remains a C-grade attestation and has not been independently verified here.

No evidence from this pass establishes whether code was adapted from an external source, whether any work was created under employment/contract obligations, whether all human creative contributions are attributable to the founder, or whether any assignment exists. Commit metadata, merged PR status, and a founder account-control statement do not by themselves prove copyright ownership. A similarity/upstream scan and review of the original contribution context and applicable contracts remain outstanding.

**Disposition:** NAEOS-001 remains MIXED / HOLD. The newly mapped initial files do not justify a blanket founder-ownership conclusion. Preserve Apache-2.0 and all third-party grants; do not backfill DCO; do not transfer any rights or classify any source-code component ELIGIBLE on this evidence alone.


## 14. Public GitHub code-search screening — selected earliest auth/RBAC implementation — 7 December 2026

### Method

A limited public GitHub code-search screen was run using distinctive signatures from the initial auth/RBAC implementation, including:
- `type OAuth2ProviderInterface`
- `func NewRBAC() *RBAC`
- `func generateSecureKey() (string, error)` in combination with `APIKeyManager`
- `GetAuthorizationURL(state string) string`
- `func (r *RBAC) HasPermission(user *User, resource, action string) bool`
- mock identifiers `google-user-1` and `github-user-1`

Search covered publicly indexed GitHub code available to the search connector at the time of review. It is not a complete search of all public GitHub history, deleted/private repositories, non-GitHub sources, package registries, or code not indexed by the search service. Results are query-dependent and can change over time.

### Results

- The exact interface signature `type OAuth2ProviderInterface` returned the NAEOS file only in the search response; no exact external signature match was surfaced.
- The exact receiver/method signature for `HasPermission(user *User, resource, action string)` returned the NAEOS file only in the response.
- The combined `generateSecureKey` / `APIKeyManager` query returned NAEOS plus a documentation-only result discussing naming conventions; it did not surface a matching implementation of the NAEOS function.
- `NewRBAC` returned multiple unrelated Go RBAC implementations. This is a generic, common identifier and does not indicate copying.
- `GetAuthorizationURL(state string) string` returned multiple unrelated OAuth provider implementations. The method shape is a conventional OAuth abstraction and is not, by itself, evidence of derivation.
- The mock identifiers appeared in unrelated social-auth test code and fixtures; those generic placeholder values do not establish code provenance.

### Assessment

This limited search did not identify a verified external source from which the sampled NAEOS auth/RBAC code was copied. It also cannot establish originality or exclude derivation from unindexed, private, deleted, non-GitHub, or differently worded sources. No external repository has been attributed as an upstream source on this evidence.

**Disposition:** no provenance reclassification. NAEOS-001 remains MIXED / HOLD. A broader similarity review, source/commit chronology review, founder confirmation of any known templates/snippets, and employment/contract review remain necessary before any component can be considered ELIGIBLE for inbreng.
