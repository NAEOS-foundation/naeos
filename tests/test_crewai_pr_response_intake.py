# Copyright 2026 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Unit tests for read-only GitHub PR intake data assembly."""
import unittest
from unittest.mock import patch

from scripts.crewai_pr_response_intake import collect_pr_context, gh_json


class PRIntakeTests(unittest.TestCase):
    @patch("scripts.crewai_pr_response_intake.gh_diff", return_value=("diff text", False))
    @patch("scripts.crewai_pr_response_intake.gh_json")
    def test_collects_pr_review_comments_and_check_evidence(self, api, _diff):
        def fake(endpoint, paginate=False, jq=None):
            if endpoint == "/repos/org/repo/pulls/7":
                return {
                    "html_url": "https://github.com/org/repo/pull/7",
                    "title": "test PR",
                    "body": "description",
                    "base": {"ref": "main"},
                    "head": {"ref": "feature", "sha": "a" * 40},
                }
            if endpoint.endswith("/files"):
                return [{"filename": "src/a.py", "status": "modified", "patch": "@@ -1 +1 @@"}]
            if endpoint.endswith("/reviews"):
                return [{"id": 2, "user": {"login": "reviewer"}, "state": "COMMENTED", "body": "please test"}]
            if endpoint.endswith("/comments"):
                return [{"id": 3, "user": {"login": "reviewer"}, "path": "src/a.py", "line": 3, "body": "nit", "html_url": "https://github.com/org/repo/pull/7#discussion"}]
            if endpoint.endswith("/issues/7/comments"):
                return [{"id": 4, "user": {"login": "reviewer"}, "body": "overall note", "html_url": "https://github.com/org/repo/pull/7"}]
            if "/check-runs?" in endpoint:
                return [{"name": "CI", "status": "completed", "conclusion": "success", "head_sha": "a" * 40, "html_url": "https://actions"}]
            if endpoint.endswith("/statuses"):
                return [{"context": "DCO", "state": "success", "sha": "a" * 40, "target_url": "https://status"}]
            raise AssertionError(f"unexpected endpoint: {endpoint}")
        api.side_effect = fake
        context = collect_pr_context("org/repo", 7)
        self.assertEqual(context["head_sha"], "a" * 40)
        self.assertEqual(context["diff"], "diff text")
        self.assertEqual(context["checks"][0]["state"], "success")
        self.assertEqual(context["checks"][1]["state"], "success")
        self.assertEqual(len(context["reviews"]), 1)
        self.assertEqual(len(context["threads"]), 2)
        self.assertTrue(context["intake_metadata"]["read_only"])

    @patch("scripts.crewai_pr_response_intake.subprocess.run")
    def test_paginated_gh_json_parses_multiline_objects(self, run):
        run.return_value.stdout = '{\n  "id": 1\n}\n{\n  "id": 2\n}\n'
        rows = gh_json("/example", paginate=True)
        self.assertEqual(rows, [{"id": 1}, {"id": 2}])
        self.assertEqual(run.call_args.args[0][-3:], ["--paginate", "--jq", ".[]"])

    @patch("scripts.crewai_pr_response_intake.gh_diff", return_value=("diff text", False))
    @patch("scripts.crewai_pr_response_intake.gh_json")
    def test_rejects_head_sha_change_during_intake(self, api, _diff):
        original = {
            "html_url": "https://github.com/org/repo/pull/7",
            "title": "test PR",
            "body": "",
            "base": {"ref": "main"},
            "head": {"ref": "feature", "sha": "a" * 40},
        }
        changed = {**original, "head": {**original["head"], "sha": "b" * 40}}
        base_calls = 0

        def fake(endpoint, paginate=False, jq=None):
            nonlocal base_calls
            if endpoint == "/repos/org/repo/pulls/7":
                base_calls += 1
                return original if base_calls == 1 else changed
            if endpoint.endswith("/files") or endpoint.endswith("/reviews") or endpoint.endswith("/comments"):
                return []
            if endpoint.endswith("/issues/7/comments") or endpoint.endswith("/statuses"):
                return []
            if "/check-runs?" in endpoint:
                return []
            raise AssertionError(f"unexpected endpoint: {endpoint}")

        api.side_effect = fake
        with self.assertRaisesRegex(ValueError, "head changed during intake"):
            collect_pr_context("org/repo", 7)
        self.assertEqual(base_calls, 2)

    @patch("scripts.crewai_pr_response_intake.subprocess.run")
    def test_paginated_check_runs_jq_argument(self, run):
        run.return_value.stdout = '{\n  "name": "CI"\n}\n{\n  "name": "CodeQL"\n}\n'
        rows = gh_json("/checks", paginate=True, jq=".check_runs[]")
        self.assertEqual(rows, [{"name": "CI"}, {"name": "CodeQL"}])
        self.assertEqual(run.call_args.args[0][-3:], ["--paginate", "--jq", ".check_runs[]"])

    def test_invalid_repo_rejected(self):
        with self.assertRaises(ValueError):
            collect_pr_context("-bad/repo", 1)

    def test_invalid_pr_number_rejected(self):
        with self.assertRaises(ValueError):
            collect_pr_context("org/repo", 0)

    def test_invalid_repo_format_rejected(self):
        with self.assertRaises(ValueError):
            collect_pr_context("org/repo/extra", 1)

    def test_non_integer_pr_number_rejected(self):
        with self.assertRaises(ValueError):
            collect_pr_context("org/repo", "1")

    def test_non_positive_diff_limit_rejected(self):
        with self.assertRaises(ValueError):
            collect_pr_context("org/repo", 1, max_diff_bytes=0)


if __name__ == "__main__":
    unittest.main()
