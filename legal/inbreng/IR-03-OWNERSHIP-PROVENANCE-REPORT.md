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

A preliminary repository-history review sampled 300 commits. This is a bounded sample only; it is not a complete review of repository history from inception and does not establish title to any file, module, design, or invention. It must not be described as a full chain-of-title audit.

Remaining work includes complete commit-history pagination to repository inception, per-file/module introduction and material-change mapping, contributor and account identity reconciliation in restricted storage, upstream/copied-source checks, AI-assisted artifact provenance, and review of employment, contractor, collaboration, and other assignment obligations. The current founder statement that contributing GitHub accounts are controlled by one individual remains C-grade retrospective evidence and does not by itself prove copyright ownership or inventorship.

Corporate status note: any statement that PT Velora Teknologi Indonesia currently has a single shareholder or has authority to accept an inbreng is founder-provided pending verification against current official corporate records and notarial advice. Do not infer corporate authority from GitHub account control or project administration.


## 10. Repository-wide history pagination — 7 December 2026

A complete pagination pass of the GitHub Commits API for the current `main` ref returned **1,606 commit records across 17 pages** (16 pages of 100 and a final page of 6). The oldest reachable commit returned was `679a3fe4f070adefaefc6029182e298d6ad49acf`, dated 9 July 2026; the first page begins at the then-current `main` head `9c4648b149891f5d082ad29f13ba1be73ba6e06b`. This replaces the earlier 300-commit sample as a repository-wide commit-list inventory for the queried ref.

Targeted per-path histories returned: `README.md` 54 commits; `NOTICE` 7; root `go.mod` 46; `site/package-lock.json` 21; `infra/ws-worker/package-lock.json` 9; `legal/IP-OWNERSHIP.md` 2; and `legal/THIRD-PARTY.md` 1. These are path-history observations, not title findings.

**Limitations:** the commit-list pagination establishes the set of commits reachable from the queried `main` ref at audit time; it does not enumerate unreachable commits, deleted refs, private forks, external source repositories, all file-level histories, or prove the identity/legal capacity of any author. Merge commits, imported material, generated artifacts, external contributions, and work created under employment/contract obligations still require asset-level attribution. The repository-wide history pagination is therefore complete for the queried ref, but chain-of-title remains **NOT VERIFIED**.
