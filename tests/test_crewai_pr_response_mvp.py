# Copyright 2026 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Unit tests for the read-only CrewAI PR response MVP context/report layer."""
import unittest

from scripts.crewai_pr_response_mvp import (
    build_markdown_report, evidence_summary, validate_context,
)


class PRResponseContextTests(unittest.TestCase):
    def valid_context(self):
        return {
            "repository": "NAEOS-foundation/naeos",
            "pr_number": 898,
            "head_sha": "a" * 40,
            "title": "Example PR",
            "checks": [
                {"name": "DCO", "state": "success", "sha": "a" * 40},
                {"name": "CI", "state": "cancelled", "sha": "a" * 40},
            ],
        }

    def test_validate_normalizes_check_status_and_keeps_sha(self):
        context = validate_context(self.valid_context())
        self.assertEqual(context["checks"][0]["state"], "PASS")
        self.assertEqual(context["checks"][1]["state"], "CANCELLED")
        self.assertEqual(context["head_sha"], "a" * 40)

    def test_check_sha_mismatch_is_stale(self):
        raw = self.valid_context()
        raw["checks"][0]["sha"] = "b" * 40
        context = validate_context(raw)
        self.assertEqual(context["checks"][0]["state"], "STALE")

    def test_github_cancelled_spelling_normalizes(self):
        raw = self.valid_context()
        raw["checks"][0]["state"] = "canceled"
        context = validate_context(raw)
        self.assertEqual(context["checks"][0]["state"], "CANCELLED")

    def test_invalid_repository_rejected(self):
        for repo in ("bad", "-owner/repo", "owner/-repo", "owner/repo/extra", "owner/repo?query"):
            raw = self.valid_context()
            raw["repository"] = repo
            with self.subTest(repo=repo), self.assertRaises(ValueError):
                validate_context(raw)

    def test_non_list_context_sections_rejected(self):
        for field in ("changed_files", "reviews", "threads"):
            raw = self.valid_context()
            raw[field] = {}
            with self.subTest(field=field), self.assertRaises(ValueError):
                validate_context(raw)

    def test_non_string_metadata_rejected(self):
        for field in ("title", "description", "diff", "retrieved_at"):
            raw = self.valid_context()
            raw[field] = []
            with self.subTest(field=field), self.assertRaises(ValueError):
                validate_context(raw)

    def test_empty_check_name_rejected(self):
        raw = self.valid_context()
        raw["checks"][0]["name"] = "  "
        with self.assertRaises(ValueError):
            validate_context(raw)

    def test_invalid_pr_number_rejected(self):
        raw = self.valid_context()
        raw["pr_number"] = True
        with self.assertRaises(ValueError):
            validate_context(raw)

    def test_invalid_sha_rejected(self):
        raw = self.valid_context()
        raw["head_sha"] = "short"
        with self.assertRaises(ValueError):
            validate_context(raw)

    def test_non_list_checks_rejected(self):
        raw = self.valid_context()
        raw["checks"] = {}
        with self.assertRaises(ValueError):
            validate_context(raw)

    def test_unknown_check_state_is_unverified_not_pass(self):
        raw = self.valid_context()
        raw["checks"][0]["state"] = "approved"
        context = validate_context(raw)
        self.assertEqual(context["checks"][0]["state"], "UNVERIFIED")

    def test_empty_checks_are_not_pass(self):
        raw = self.valid_context()
        raw["checks"] = []
        context = validate_context(raw)
        self.assertIn("UNVERIFIED", evidence_summary(context))

    def test_report_never_claims_publish_or_merge(self):
        context = validate_context(self.valid_context())
        report = build_markdown_report(context, [])
        self.assertIn("No GitHub comment/review was published", report)
        self.assertIn("No approval, merge, push, deployment", report)
        self.assertIn("CI=CANCELLED", report)

    def test_head_sha_present_in_report(self):
        context = validate_context(self.valid_context())
        report = build_markdown_report(context, [])
        self.assertIn("a" * 40, report)


if __name__ == "__main__":
    unittest.main()
