#!/usr/bin/env python3
# Copyright 2026 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Read-only GitHub PR intake using authenticated GitHub CLI (gh)."""
from __future__ import annotations

import argparse
import json
import re
import subprocess
from datetime import datetime, timezone
from typing import Any


def gh_json(endpoint: str, *, paginate: bool = False, jq: str = ".[]") -> Any:
    """Execute GitHub CLI GET-only API query and decode JSON output."""
    args = ["gh", "api", endpoint]
    if paginate:
        args.extend(["--paginate", "--jq", jq])
    proc = subprocess.run(args, check=True, capture_output=True, text=True)
    if paginate:
        rows = []
        decoder = json.JSONDecoder()
        remaining = proc.stdout.lstrip()
        while remaining:
            item, consumed = decoder.raw_decode(remaining)
            rows.append(item)
            remaining = remaining[consumed:].lstrip()
        return rows
    return json.loads(proc.stdout)


def gh_diff(repo: str, pr_number: int, max_bytes: int) -> tuple[str, bool]:
    """Retrieve PR diff and bound its payload size before context ingestion."""
    proc = subprocess.run(
        ["gh", "pr", "diff", str(pr_number), "--repo", repo],
        check=True, capture_output=True, text=True,
    )
    raw = proc.stdout
    encoded = raw.encode("utf-8")
    if len(encoded) <= max_bytes:
        return raw, False
    bounded = encoded[:max_bytes].decode("utf-8", errors="ignore")
    return bounded + "\n\n[DIFF TRUNCATED: byte limit reached]", True


def collect_pr_context(repo: str, pr_number: int, max_diff_bytes: int = 120_000) -> dict[str, Any]:
    if not isinstance(repo, str) or not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*\/[A-Za-z0-9_][A-Za-z0-9_.-]*", repo):
        raise ValueError("repo must be owner/name using valid GitHub repository characters")
    if isinstance(pr_number, bool) or not isinstance(pr_number, int) or pr_number <= 0:
        raise ValueError("PR number must be a positive integer")
    if isinstance(max_diff_bytes, bool) or not isinstance(max_diff_bytes, int) or max_diff_bytes <= 0:
        raise ValueError("max_diff_bytes must be a positive integer")
    base = f"/repos/{repo}/pulls/{pr_number}"
    pr = gh_json(base)
    head_sha = pr.get("head", {}).get("sha")
    if not isinstance(head_sha, str) or len(head_sha) != 40:
        raise ValueError("GitHub returned an invalid PR head SHA")

    files = gh_json(f"{base}/files", paginate=True)
    reviews = gh_json(f"{base}/reviews", paginate=True)
    review_comments = gh_json(f"{base}/comments", paginate=True)
    issue_comments = gh_json(f"/repos/{repo}/issues/{pr_number}/comments", paginate=True)
    check_runs = gh_json(f"/repos/{repo}/commits/{head_sha}/check-runs?per_page=100", paginate=True, jq=".check_runs[]")
    statuses_payload = gh_json(f"/repos/{repo}/commits/{head_sha}/statuses", paginate=True)
    diff, truncated = gh_diff(repo, pr_number, max_diff_bytes)

    check_runs = checks_payload.get("check_runs", [])
    checks = []
    for item in check_runs:
        state = item.get("status")
        conclusion = item.get("conclusion")
        if state == "completed":
            state = conclusion or "UNVERIFIED"
        checks.append({
            "name": item.get("name", "unnamed-check"),
            "state": state,
            "sha": item.get("head_sha"),
            "url": item.get("html_url"),
            "started_at": item.get("started_at"),
            "completed_at": item.get("completed_at"),
            "source": "check-run",
        })
    for item in statuses_payload:
        checks.append({
            "name": item.get("context", "unnamed-status"),
            "state": item.get("state", "UNVERIFIED"),
            "sha": item.get("sha"),
            "url": item.get("target_url"),
            "source": "commit-status",
        })

    # Detect a PR head change during intake so mixed-SHA evidence is never emitted.
    final_pr = gh_json(base)
    final_head_sha = final_pr.get("head", {}).get("sha")
    if final_head_sha != head_sha:
        raise ValueError("PR head changed during intake; discard context and rerun")

    return {
        "repository": repo,
        "pr_number": pr_number,
        "url": pr.get("html_url"),
        "title": pr.get("title", ""),
        "base_ref": pr.get("base", {}).get("ref", ""),
        "head_ref": pr.get("head", {}).get("ref", ""),
        "head_sha": head_sha,
        "description": pr.get("body") or "",
        "changed_files": [
            {"path": f.get("filename"), "status": f.get("status"), "additions": f.get("additions"),
             "deletions": f.get("deletions"), "changes": f.get("changes"), "patch": f.get("patch")}
            for f in files
        ],
        "diff": diff,
        "diff_truncated": truncated,
        "reviews": [
            {"id": r.get("id"), "user": r.get("user", {}).get("login"), "state": r.get("state"),
             "submitted_at": r.get("submitted_at"), "body": r.get("body", "")}
            for r in reviews
        ],
        "threads": [
            {"kind": "review-comment", "id": c.get("id"), "user": c.get("user", {}).get("login"),
             "path": c.get("path"), "line": c.get("line"), "original_line": c.get("original_line"),
             "commit_id": c.get("commit_id"), "diff_hunk": c.get("diff_hunk"),
             "position": c.get("position"), "original_position": c.get("original_position"),
             "in_reply_to_id": c.get("in_reply_to_id"), "body": c.get("body", ""), "url": c.get("html_url")}
            for c in review_comments
        ] + [
            {"kind": "issue-comment", "id": c.get("id"), "user": c.get("user", {}).get("login"),
             "body": c.get("body", ""), "url": c.get("html_url"), "created_at": c.get("created_at")}
            for c in issue_comments
        ],
        "checks": checks,
        "retrieved_at": datetime.now(timezone.utc).isoformat(),
        "intake_metadata": {
            "diff_truncated": truncated,
            "max_diff_bytes": max_diff_bytes,
            "check_runs_count": len(check_runs),
            "commit_statuses_count": len(statuses_payload),
            "source": "GitHub REST via gh CLI",
            "read_only": True,
        },
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", required=True, help="owner/name")
    parser.add_argument("--pr", type=int, required=True, help="PR number")
    parser.add_argument("--output", required=True, help="Output JSON context file")
    parser.add_argument("--max-diff-bytes", type=int, default=120_000)
    args = parser.parse_args()
    context = collect_pr_context(args.repo, args.pr, args.max_diff_bytes)
    with open(args.output, "w", encoding="utf-8") as handle:
        json.dump(context, handle, indent=2, ensure_ascii=False)
        handle.write("\n")
    print(f"Read-only PR context saved: {args.output}")
    print(f"Repository/PR: {args.repo}#{args.pr}")
    print(f"Head SHA: {context['head_sha']}")
    print(f"Checks collected: {len(context['checks'])}")
    print(f"Diff truncated: {context['diff_truncated']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
