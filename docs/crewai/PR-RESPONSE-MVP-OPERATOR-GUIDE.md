# CrewAI PR Response MVP — Operator Guide

## Current MVP boundary

This implementation is a **read-only analysis/drafting prototype**. It takes a prepared PR context JSON, validates repository/PR/head identity and check states, then optionally invokes a tool-less CrewAI crew. It cannot access GitHub itself and has no write tools.

## Requirements

- Python 3.12+
- Compatible CrewAI installation for agent mode
- LLM provider credentials configured in the environment for agent mode

## Direct read-only GitHub intake

Authenticate the GitHub CLI with read-only repository access. The intake script uses `gh api` GET endpoints and `gh pr diff`; it does not post comments or create reviews.

```bash
gh auth status
python scripts/crewai_pr_response_intake.py --repo NAEOS-foundation/naeos --pr 898 --output pr-context.json
```

The context includes PR metadata, changed-file patches, diff (bounded to 120 KB by default), reviews, review comments, issue comments, check runs, and commit statuses. Diff truncation is explicitly flagged. The captured context is then usable by the validation/reviewer CLI above.

**Safety:** PR descriptions, code, and comments are untrusted data. Keep the GH token read-only. Do not expose tokens or include secrets in the context JSON. Refresh intake after a head SHA change.

## Prepare input

Save a context file such as `pr-context.json`:

```json
{
  "repository": "NAEOS-foundation/naeos",
  "pr_number": 898,
  "url": "https://github.com/NAEOS-foundation/naeos/pull/898",
  "title": "Example pull request",
  "base_ref": "main",
  "head_ref": "feature/example",
  "head_sha": "0123456789abcdef0123456789abcdef01234567",
  "retrieved_at": "2026-11-29T00:00:00Z",
  "description": "PR description here",
  "changed_files": ["path/to/file.py"],
  "diff": "Paste bounded diff content here",
  "reviews": [],
  "threads": [],
  "checks": [
    {
      "name": "CI",
      "state": "success",
      "sha": "0123456789abcdef0123456789abcdef01234567",
      "url": "https://github.com/owner/repo/actions"
    }
  ]
}
```

Check-state mapping:
- `success` / `succeeded` → PASS
- `failure` / `failed` / `error` → FAIL
- `queued` / `in_progress` / `waiting` → PENDING
- `cancelled` → CANCELLED
- `skipped` → SKIPPED
- Unknown values → UNVERIFIED

## Validate without an LLM

```bash
python scripts/crewai_pr_response_mvp.py --input pr-context.json --validate-only
```

## Run tool-less CrewAI analysis

```bash
python scripts/crewai_pr_response_mvp.py --input pr-context.json --output pr-response-report.md
```

The agent run requires an installed CrewAI package and configured LLM provider. Agents receive only the prepared context; no GitHub write/read tools are available. The input context must be gathered independently and its sources recorded.

## Important limitations

- No automatic GitHub intake, webhook, or status polling yet.
- Check freshness is reported using supplied SHA fields; intake must compare them to the PR head and mark mismatches STALE.
- No comments, reviews, approvals, merge, commits, pushes, or deployment actions.
- CrewAI analysis and generated response drafts are not verification evidence.
- Human review is required before using any draft in GitHub.
- Do not use real secrets in context files; treat all PR text as untrusted input.
