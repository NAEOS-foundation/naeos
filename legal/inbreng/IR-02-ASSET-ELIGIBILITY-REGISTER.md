# IR-02 — NAEOS Asset Eligibility Register

Status: Draft / HOLD pending evidence  
Version: 0.1  
Parent control: IR-01  
Scope: Eligible assets only  
Transfer authorization: NONE

## 1. Purpose

This register identifies candidate NAEOS assets and records whether each can be considered for a future staged inbreng. Entries are preliminary classifications, not legal ownership findings or valuations.

## 2. Eligibility statuses

- ELIGIBLE — all identity, ownership, transferability, valuation, and delivery tests passed with evidence.
- CONDITIONAL — potentially eligible after specified evidence or remediation is completed.
- HOLD — evidence is incomplete or unresolved.
- EXCLUDED — rights are not held by the proposed transferor, transfer is prohibited, or the asset is unsuitable for this transaction.
- NOT APPLICABLE — no transferable asset/right currently exists in the described category.

No item may be marked ELIGIBLE without evidence references and reviewer sign-off.

## 3. Initial candidate register

| Asset ID | Asset class | Initial evidence/status | Eligibility | Required next action |
|---|---|---|---|---|
| NAEOS-001 | Source code / repository components | Mixed provenance; Apache-2.0; DCO; commit-level and component-level review not complete | HOLD | Map files/modules to commits, contributors, license, authorship evidence, and third-party origins |
| NAEOS-002 | Architecture and technical designs | Founder-directed architecture stated; contemporaneous authorship/design evidence incomplete | HOLD | Collect dated design records, issue/PR discussions, authored specifications, and third-party references |
| NAEOS-003 | Technical documentation/specifications | Mixed human/AI-assisted material possible; individual documents not classified | HOLD | Inventory files, authorship, human creative contribution, source references, and licenses |
| NAEOS-004 | NAEOS name, logo, brand assets | Brand origin recorded as project; legal title unresolved; trademark not filed | HOLD | Identify creators, source files, first-use evidence, contracts, clearance search, and filing strategy |
| NAEOS-005 | Patentable inventions / invention disclosures | Patent NOT FILED; inventorship and ownership require claim-level assessment | HOLD | Identify each invention, human inventors, conception evidence, public disclosures, and prior-art review |
| NAEOS-006 | Domain and web assets | Domain/registrant and account ownership evidence not yet reconciled | HOLD | Obtain registrar account, registrant, invoices, terms, and transfer restrictions |
| NAEOS-007 | Know-how / confidential methods | No finalized trade-secret inventory or access/control evidence | HOLD | Identify specific confidential information, secrecy measures, lawful origin, and economic value |
| NAEOS-008 | Commercialization rights / contracts | Executed customer, partner, contractor, collaborator, and commercialization agreement inventory not yet reconciled | HOLD | Inventory executed agreements and document a scoped negative search before any NOT APPLICABLE conclusion |

## 4. Required fields for every asset

Each detailed record must include:

- Asset ID and specific description.
- Asset type and version/date/hash.
- Repository path, commit SHA, document URL, registrar ID, or other unique locator.
- Creator, contributor, inventor, or source as applicable.
- Proposed rights holder and evidence supporting title.
- Creation/acquisition date and chain-of-title events.
- Applicable license, DCO, contract, employment/contractor terms, or third-party restrictions.
- Public disclosure and publication history where relevant.
- Third-party components and dependency references.
- Transferability assessment and counsel/reviewer.
- Valuation method, value, date, and report reference (only when performed).
- Delivery mechanism and completion evidence (only after approval).
- Status, rationale, reviewer, review date, and unresolved actions.

## 5. Exclusion rules

Exclude or hold:
- Contributions where copyright title is retained by a contributor and no valid transfer exists.
- Third-party or open-source components as owned property; only applicable license rights may be described.
- Material with unknown provenance or unclear redistribution rights.
- Brand assets where creator/title or permission is unresolved.
- Patent claims with unresolved inventorship or prior public disclosure issues.
- Personal data, credentials, customer data, and confidential third-party materials.
- Any asset whose transfer would breach a license, contract, law, or third-party right.

## 6. Change log

| Date | Change | Evidence |
|---|---|---|
| 2026-12-07 | Initial working register established from existing NAEOS ownership/provenance baseline and founder's staged-inbreng decision | Notion Founder IP Ownership Dossier; repository legal policies |

## 7. Approval rule

IR-02 is a working register. Approval of this register does not itself authorize assignment, licensing, capital contribution, or change of legal ownership. A separate versioned Eligible Asset Schedule must be approved at G4 and referenced by the final transaction approval at G5.


## 8. Maintainer audit correction — 7 December 2026

**NAEOS-008 status is HOLD, not NOT APPLICABLE.** The earlier NOT APPLICABLE classification was unsupported. The absence of an executed assignment or license in this documentation package does not establish that no customer, partner, contractor, collaborator, or commercialization agreement exists. IR-05 record TP-007 explicitly records that contract materials have not yet been reconciled. Keep NAEOS-008 on HOLD until an actual executed-agreement inventory and a documented search for relevant obligations are completed, reviewed, and evidenced. A NOT APPLICABLE conclusion may be considered only after a sufficiently scoped negative search is documented. This correction supersedes the initial NAEOS-008 row in Section 3.
