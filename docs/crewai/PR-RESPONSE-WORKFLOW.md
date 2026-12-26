# CrewAI PR Response Workflow v1

## Status

Proposal / documentation-only MVP specification. This document does not authorize automated approvals, merges, deployments, or changes to protected branches.

## Objective

Provide a reproducible CrewAI-assisted workflow for analyzing GitHub pull requests, triaging review feedback, drafting evidence-backed replies, and proposing remediation. Human reviewers retain decision authority.

## Scope

- Manual invocation for a repository + PR number (webhook trigger is a later phase).
- Intake PR metadata, diff, review submissions, inline threads, and CI/check status.
- Specialized read-only analysis agents.
- Structured evidence-backed findings and response drafts.
- Optional remediation-plan generation.
- Human confirmation required before publishing comments, submitting reviews, committing, pushing, or modifying repository state.

Out of scope for v1: autonomous approval, merge, release, deployment, secrets access, production access, automatic reviewer dismissal, and unreviewed code changes.

## Architecture

```
Operator Request
      |
      v
PR Intake (read-only GitHub tools)
      |
      v
CrewAI Flow / Context Pack
      |
      +--> Engineering Reviewer
      +--> Security & Governance Reviewer
      +--> CI & Evidence Reviewer
      +--> Review Feedback Analyst
      |
      v
Evidence Normalizer + Deduplicator
      |
      v
Response Coordinator
      |
      +--> Findings report
      +--> Reviewer response drafts
      +--> Remediation plan
      +--> Verification checklist
      |
      v
Human approval gate
      |
      +--> Publish comment/review (explicit approval)
      +--> Implement fix (separate authorized task)
      +--> Re-run verification and refresh evidence
```

## Required context

The intake stage records:

- Repository owner/name, PR number, title, URL.
- Base/head refs and exact head commit SHA.
- PR description and changed file list.
- Diff or per-file patches, respecting size limits.
- Review submissions and unresolved inline threads.
- CI/check results associated with the head commit, including check name, conclusion, URL, and timestamps where available.
- Retrieved-at timestamp and retrieval source for every item.

If any source is unavailable, the report marks it `UNAVAILABLE`; agents must not infer or fabricate it.

## Crew roles

### Engineering Reviewer

Review correctness, maintainability, compatibility, architecture, edge cases, and regression risk. Every finding must reference concrete changed code and explain impact.

### Security & Governance Reviewer

Check authorization boundaries, identity/principal handling, least privilege, policy enforcement, tool registration, trust boundaries, data exposure, side effects, audit durability, replay/idempotency, and fail-closed behavior. Distinguish model intent from policy decision and runtime execution.

### CI & Evidence Reviewer

Inspect tests and CI evidence. Verify that test claims are tied to the PR head SHA. Missing, cancelled, stale, or unavailable checks are not PASS. Untestable paths are BLOCKED, not PASS.

### Review Feedback Analyst

Categorize reviewer feedback: actionable defect, request for evidence, design question, clarification, disagreement, stale/duplicate, or already addressed. Track resolution evidence and current thread status.

### Response Coordinator

Consolidate agent outputs, deduplicate findings, assign severity, produce response drafts, remediation steps, and a verification matrix. Do not invent evidence or silently downgrade security findings.

## Finding schema

Each finding must contain:

- `id`: stable identifier for this run.
- `severity`: BLOCKER, HIGH, MEDIUM, LOW, or INFO.
- `category`: engineering, security, governance, tests, CI, docs, or reviewer-feedback.
- `status`: CONFIRMED, NEEDS-VERIFICATION, or NOT-REPRODUCED.
- `location`: file and line/range or review-thread URL, when available.
- `evidence`: direct evidence from diff, source, test, or check output.
- `impact`: concrete risk or consequence.
- `recommendation`: smallest compatible remediation.
- `verification`: required test or evidence to close.

Findings without a source reference must be labeled hypothesis/needs verification.

## Response classifications

- `ACCEPTED_AND_FIXED`: fix and verification evidence are available.
- `ACCEPTED_PENDING_FIX`: agree; remediation remains outstanding.
- `NEEDS_CLARIFICATION`: request is ambiguous; ask a focused question.
- `EVIDENCE_ADDED`: attach verified evidence without claiming a code change.
- `TECHNICAL_DISAGREEMENT`: explain rationale and evidence; invite reviewer confirmation.
- `ALREADY_RESOLVED`: cite commit, code location, and verification.
- `BLOCKED`: dependency or verification prevents resolution.
- `UNVERIFIED`: no adequate evidence yet.

## Evidence and freshness rules

- All claims about code changes are anchored to the PR head SHA.
- CI results must be from that SHA or explicitly identified as stale.
- A passing job does not imply all checks passed; list required checks individually.
- Cancelled, skipped, queued, missing, or failing jobs are not successful evidence.
- Test execution is distinguished from static inspection.
- A tool action proposal is not proof the tool executed.
- If the PR head changes, the workflow invalidates evidence that is commit-dependent and refreshes it.

## Safety and authorization

Default tool permissions are read-only. Write tools are not exposed to the CrewAI agents.

Publishing a comment or review requires a separate operator-confirmed action with a preview of the exact body, repository, PR number, and head SHA. Approvals and merges are always human actions. No agent can grant itself capabilities.

If policy, tool schema, or authorization cannot be verified, fail closed and return BLOCKED.

## Output artifacts

1. PR overview and exact head SHA.
2. CI/check evidence table.
3. Findings with severity and source.
4. Reviewer-thread response matrix.
5. Copy-ready response drafts.
6. Minimal remediation plan.
7. Verification checklist and unresolved blockers.

## Suggested implementation phases

- Phase 1: manual read-only PR review and response drafting.
- Phase 2: tests for structured output, evidence freshness, finding deduplication, and fail-closed tool behavior.
- Phase 3: explicit human-approved comment/review publishing tool.
- Phase 4: webhook intake with deduplication, rate limiting, and durable run ledger.
- Phase 5: optional remediation agent on a dedicated branch with sandboxed execution; no merge permission.

## Acceptance criteria for v1 implementation

- No GitHub write action can be called from a reviewer agent.
- Every finding has evidence and a verification status.
- PR head SHA is included in output.
- CI results are reported by individual check and SHA.
- Unavailable evidence remains unavailable; no fabricated PASS.
- Reviewer feedback is mapped to a response classification.
- Draft replies are clearly separated from published replies.
- Human approval is required for every external write.
- Workflow tests include unauthorized-write rejection and stale-evidence invalidation.
- Security-sensitive or untested paths are BLOCKED, not PASS.
