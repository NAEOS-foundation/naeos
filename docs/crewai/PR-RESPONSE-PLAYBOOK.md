# NAEOS PR Response Playbook

Use this playbook for responses prepared by the CrewAI PR Response workflow.

## Response template

```markdown
**Status:** [ACCEPTED_AND_FIXED / ACCEPTED_PENDING_FIX / NEEDS_CLARIFICATION / EVIDENCE_ADDED / TECHNICAL_DISAGREEMENT / ALREADY_RESOLVED / BLOCKED / UNVERIFIED]

**Response:** [Directly address the reviewer request.]

**Changes / rationale:**
- [Specific change or reason, linked to commit/file.]

**Verification:**
- [Exact test or check name]: [status + evidence URL]
- Head SHA: [full SHA]

[Remaining limitation/blocker, if any.]
```

## Response quality rules

- Answer the reviewer directly before providing background.
- Acknowledge a valid issue without defensiveness.
- Be concise, technical, and evidence-oriented.
- Do not claim a fix until a commit containing it exists.
- Do not claim tests passed unless the results are available and tied to the relevant commit.
- For pending work, state the planned action and avoid implying completion.
- For disagreement, explain the tradeoff and point to evidence; ask for reviewer alignment when appropriate.
- For missing information, ask one concrete question.
- Never include secrets, private data, or unrelated implementation details.

## Example: accepted and fixed

```markdown
**Status:** ACCEPTED_AND_FIXED

Acknowledged. The authorization boundary was not covered by the regression suite.

**Changes:** Added a regression test asserting that the unauthorized request is rejected before the side-effecting tool handler runs.

**Verification:** `TestUnauthorizedActionDoesNotExecuteTool` passed on head `[SHA]`. CI evidence: [link].
```

## Example: accepted, pending fix

```markdown
**Status:** ACCEPTED_PENDING_FIX

Agreed. The current path does not validate [condition] before [operation]. I will add a guard and a regression test. This remains unresolved until the new commit and test evidence are available.
```

## Example: evidence-only reply

```markdown
**Status:** EVIDENCE_ADDED

This behavior is covered by [test/file] at [path]. The test was executed on head [SHA] and result is [verified status]. I have not changed code for this item.
```

## Example: technical disagreement

```markdown
**Status:** TECHNICAL_DISAGREEMENT

I believe the current implementation is consistent with [contract]. The relevant evidence is [source and test]. The proposed alternative would [tradeoff/risk]. If the intended contract is different, please confirm the expected behavior and I can adjust the implementation.
```

## Example: blocked

```markdown
**Status:** BLOCKED

I cannot verify this item because [specific dependency/evidence] is unavailable. It remains open; no passing status is claimed. Required next step: [action].
```
