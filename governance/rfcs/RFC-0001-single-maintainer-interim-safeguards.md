# RFC-0001: Interim Safeguards for a Single-Maintainer Project

- **Status:** Proposed
- **Type:** Governance
- **Author:** NAEOS maintainer
- **Created:** 2026-12-10
- **Target:** NAEOS Governance Model
- **Supersedes:** None
- **Decision authority:** The governance authority defined by NAEOS-GOV-006; this RFC is not self-approving.

## 1. Summary

This RFC proposes a time-limited operating model for periods when NAEOS has only one active maintainer. It preserves continuity for routine work without representing maintainer self-review as independent review and without weakening controls for security-sensitive changes.

This proposal does not amend or waive the current NAEOS-GOV-006 prohibition on single-person control. Any permanent governance amendment remains subject to the project's formal governance process and approval by the appropriate governance authority.

## 2. Motivation

The current repository evidence identifies one active maintainer/author for the PRs under review. The existing governance model rejects single-person control, while the project still needs a safe way to maintain documentation, triage issues, prepare changes, and keep verification work moving.

The absence of a second maintainer must not be hidden by treating CI, DCO, CODEOWNERS, or self-review as substitutes for independent human review.

## 3. Definitions

- **Maintainer self-review:** Review performed by the author or a person who authored commits in the change.
- **Independent review:** Substantive review by a person who did not author the change and is not merely approving their own work.
- **Critical change:** A change classified as critical/high risk by the repository's applicable change-risk policy, or one that affects authentication, authorization, identity, secrets, trust boundaries, production execution, data integrity, migrations, release signing, or security controls.
- **External reviewer:** A qualified engineer invited to review a bounded change without being granted merge, deployment, production, secret, or database privileges.

## 4. Proposed interim operating rules

### 4.1 Work that may proceed with one maintainer

Subject to normal repository checks and documented self-review, a sole maintainer may prepare and maintain:

- documentation-only changes that do not change normative governance;
- issue triage and evidence collection;
- test additions that do not weaken existing assertions;
- non-critical maintenance changes whose risk classification permits single-maintainer handling;
- draft RFCs, ADRs, implementation plans, and review packages.

A self-review must be labelled as such and must identify the exact commit SHA reviewed.

### 4.2 Changes that must remain blocked without independent review

A critical change MUST NOT be merged, released, deployed, or activated while independent review is unavailable.

This includes changes that:
- grant or expand authority;
- alter authentication, identity, authorization, policy enforcement, or trust boundaries;
- enable production execution or externally visible side effects;
- modify secrets handling, cryptographic trust, data access, migrations, or audit evidence;
- remove, bypass, or weaken a security control.

Passing CI, DCO, automated scanners, or maintainer self-review does not waive this requirement.

### 4.3 Minimum verification record

For every PR handled during the interim period, record:

1. PR URL and exact head SHA;
2. risk classification and rationale;
3. author and self-reviewer identities;
4. tests and automated checks, with pass/fail/skipped states distinguished;
5. unresolved risks and dependencies;
6. merge/release decision and decision authority.

For critical changes, also record the independent reviewer's identity, reviewed SHA, findings, and disposition before the gate can be considered satisfied.

### 4.4 External review access boundary

External reviewers should receive only the access required to inspect the proposed change and its evidence. Review participation does not imply or require access to production systems, credentials, secrets, databases, deployment controls, or merge authority.

### 4.5 Conflict and emergency handling

No emergency exception may be self-approved by the sole maintainer for a critical change. If an incident requires immediate containment, the maintainer may take the narrowest reversible action necessary to reduce exposure, document the action and evidence, and keep any restoration or authority-expanding change blocked pending independent review.

## 5. Application to current PRs

- PR #956 (production reconciliation route containment): keep Draft / NO-GO until the required independent review and all other merge gates are satisfied. The route remains unmounted.
- PR #957 (canonical identity adapter design): keep Draft / NO-GO. Runtime implementation remains blocked until independent review and authoritative production identity-profile facts are available.

This RFC does not authorize either PR to merge and does not authorize production, staging, database, secret, or deployment changes.

## 6. Alternatives considered

1. **Treat CI as independent review.** Rejected: automation does not provide contextual human review or independent accountability.
2. **Treat maintainer self-review as independent.** Rejected: this misrepresents reviewer independence.
3. **Stop all repository work until another maintainer joins.** Rejected as unnecessarily restrictive for low-risk documentation, triage, and verification preparation.
4. **Grant an external reviewer broad operational access.** Rejected: review does not require production or privileged access.

## 7. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Sole maintainer becomes a single point of failure | Keep governance decisions transparent; recruit external reviewers and additional maintainers |
| Critical changes are delayed | Prepare review-ready evidence packages and keep changes isolated |
| Automated checks are mistaken for human review | Record check results and human review as separate evidence |
| Interim process becomes permanent by default | Require periodic review and explicit governance approval for any permanent amendment |

## 8. Exit criteria

The interim model should be reviewed when at least one additional qualified maintainer or a standing independent review arrangement is established.

A permanent governance change requires a separate, explicit decision under NAEOS-GOV-006. This RFC does not automatically become accepted after a period of time.

## 9. Required review questions

1. Does the interim model preserve the intent of NAEOS-GOV-006?
2. Is the definition of critical change sufficiently precise and aligned with the repository change-risk policy?
3. Are the minimum evidence requirements auditable?
4. Are the external reviewer access boundaries adequate?
5. What governance authority must approve adoption and any sunset or replacement?

## 10. References

- `governance/NAEOS-GOV-006.md` — Governance Model
- `governance/change-risk-policy.json` — Change risk policy
- `.github/PULL_REQUEST_TEMPLATE.md` — PR self-review and DCO checklist
- `docs/EXTERNAL-EVALUATOR-QUICKSTART.md` — Independent evaluation workflow
- `docs/EXTERNAL-EVALUATOR-SCORECARD.md` — Independent evaluation record

## 11. Decision record

**Current disposition: PROPOSED — NOT APPROVED.**

Until the appropriate governance authority records an explicit decision, the existing NAEOS-GOV-006 remains authoritative. This RFC is a proposal for review, not an authorization to bypass existing governance or merge gates.
