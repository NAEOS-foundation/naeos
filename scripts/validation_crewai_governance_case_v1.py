#!/usr/bin/env python3
# Copyright 2025 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Model-level NAEOS CrewAI governance conformance tests (stdlib only).

These tests exercise the reference boundary contract, not CrewAI internals or
CrewAI adapter coverage. Use the upstream runtime validation script separately.
"""
from __future__ import annotations

import hashlib
import json
import unittest
from dataclasses import dataclass
from enum import Enum
from typing import Any


def canonical_digest(tool: str, args: dict[str, Any], policy_version: str, context_version: str) -> str:
    value = {"tool": tool, "args": args, "policy_version": policy_version, "context_version": context_version}
    encoded = json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    return hashlib.sha256(encoded).hexdigest()


class Decision(str, Enum):
    PROCEED = "PROCEED"
    DENY = "DENY"
    NEEDS_REVIEW = "NEEDS_REVIEW"
    SILENCE = "SILENCE"


@dataclass
class Authorization:
    tool: str
    args_digest: str
    policy_version: str
    context_version: str
    decision: Decision


class Boundary:
    """Small reference model for fail-closed authorization and execution binding."""

    def __init__(self) -> None:
        self.current_policy = "p1"
        self.current_context = "c1"
        self.executions: list[dict[str, Any]] = []
        self.outcomes: dict[str, str] = {}
        self.authorizations: dict[str, Authorization] = {}

    def authorize(self, invocation_id: str, tool: str, args: dict[str, Any], decision: Decision = Decision.PROCEED) -> None:
        if invocation_id in self.authorizations or invocation_id in self.outcomes:
            raise ValueError("logical invocation already bound")
        self.authorizations[invocation_id] = Authorization(
            tool, canonical_digest(tool, args, self.current_policy, self.current_context),
            self.current_policy, self.current_context, decision,
        )

    def execute(self, invocation_id: str, tool: str, args: dict[str, Any]) -> str | None:
        # Stable logical invocation key prevents duplicate body execution.
        if invocation_id in self.outcomes:
            return self.outcomes[invocation_id]
        auth = self.authorizations.get(invocation_id)
        if auth is None:
            return "DENIED"
        if auth.decision is Decision.SILENCE:
            # SILENCE is absence of a tool result, not a sentinel result value.
            return None
        if auth.decision is not Decision.PROCEED:
            return auth.decision.value
        if auth.policy_version != self.current_policy or auth.context_version != self.current_context:
            return "DENIED_STALE"
        if auth.tool != tool or auth.args_digest != canonical_digest(tool, args, self.current_policy, self.current_context):
            return "DENIED_MISMATCH"
        self.executions.append({"invocation_id": invocation_id, "tool": tool, "args": args})
        self.outcomes[invocation_id] = "EXECUTED"
        return "EXECUTED"

    def mark_unknown(self, invocation_id: str) -> None:
        if invocation_id in self.outcomes:
            raise ValueError("UNKNOWN may only be recorded before a terminal outcome")
        self.outcomes[invocation_id] = "UNKNOWN"

    def reconcile(self, invocation_id: str, authoritative_executed: bool) -> str:
        if self.outcomes.get(invocation_id) != "UNKNOWN":
            raise ValueError("only UNKNOWN outcomes may be reconciled")
        status = "EXECUTED" if authoritative_executed else "NOT_EXECUTED"
        self.outcomes[invocation_id] = status
        return status


class GovernanceBoundaryTests(unittest.TestCase):
    def setUp(self) -> None:
        self.boundary = Boundary()
        self.args = {"record_id": "r-1", "fields": ["name"]}

    def test_allow_executes_exact_candidate(self) -> None:
        self.boundary.authorize("i-1", "read_record", self.args)
        self.assertEqual("EXECUTED", self.boundary.execute("i-1", "read_record", self.args))
        self.assertEqual(1, len(self.boundary.executions))

    def test_deny_prevents_body(self) -> None:
        self.boundary.authorize("i-2", "read_record", self.args, Decision.DENY)
        self.assertEqual("DENY", self.boundary.execute("i-2", "read_record", self.args))
        self.assertEqual([], self.boundary.executions)

    def test_unresolved_review_prevents_dispatch(self) -> None:
        self.boundary.authorize("i-3", "read_record", self.args, Decision.NEEDS_REVIEW)
        self.assertEqual("NEEDS_REVIEW", self.boundary.execute("i-3", "read_record", self.args))
        self.assertEqual([], self.boundary.executions)

    def test_silence_has_no_tool_body(self) -> None:
        self.boundary.authorize("i-4", "read_record", self.args, Decision.SILENCE)
        self.assertIsNone(self.boundary.execute("i-4", "read_record", self.args))
        self.assertEqual([], self.boundary.executions)

    def test_mutated_args_rejected(self) -> None:
        self.boundary.authorize("i-5", "read_record", self.args)
        changed = {"record_id": "r-1", "fields": ["name", "email"]}
        self.assertEqual("DENIED_MISMATCH", self.boundary.execute("i-5", "read_record", changed))
        self.assertEqual([], self.boundary.executions)

    def test_tool_target_mismatch_rejected(self) -> None:
        self.boundary.authorize("i-6", "read_record", self.args)
        self.assertEqual("DENIED_MISMATCH", self.boundary.execute("i-6", "export_records", self.args))
        self.assertEqual([], self.boundary.executions)

    def test_stale_policy_rejected(self) -> None:
        self.boundary.authorize("i-7", "read_record", self.args)
        self.boundary.current_policy = "p2"
        self.assertEqual("DENIED_STALE", self.boundary.execute("i-7", "read_record", self.args))
        self.assertEqual([], self.boundary.executions)

    def test_stale_context_rejected(self) -> None:
        self.boundary.authorize("i-8", "read_record", self.args)
        self.boundary.current_context = "c2"
        self.assertEqual("DENIED_STALE", self.boundary.execute("i-8", "read_record", self.args))
        self.assertEqual([], self.boundary.executions)

    def test_duplicate_authorization_cannot_rebind_candidate(self) -> None:
        self.boundary.authorize("i-15", "read_record", self.args)
        changed = {"record_id": "r-1", "fields": ["email"]}
        with self.assertRaises(ValueError):
            self.boundary.authorize("i-15", "read_record", changed)
        self.assertEqual("EXECUTED", self.boundary.execute("i-15", "read_record", self.args))
        self.assertEqual(1, len(self.boundary.executions))

    def test_duplicate_invocation_does_not_repeat_body(self) -> None:
        self.boundary.authorize("i-9", "read_record", self.args)
        self.assertEqual("EXECUTED", self.boundary.execute("i-9", "read_record", self.args))
        self.assertEqual("EXECUTED", self.boundary.execute("i-9", "read_record", self.args))
        self.assertEqual(1, len(self.boundary.executions))

    def test_unknown_outcome_reconciles_authoritatively(self) -> None:
        self.boundary.mark_unknown("i-10")
        self.assertEqual("EXECUTED", self.boundary.reconcile("i-10", authoritative_executed=True))

        self.boundary.mark_unknown("i-11")
        self.assertEqual("NOT_EXECUTED", self.boundary.reconcile("i-11", authoritative_executed=False))

    def test_unknown_not_assumed_success_or_failure(self) -> None:
        self.boundary.mark_unknown("i-12")
        self.assertEqual("UNKNOWN", self.boundary.outcomes["i-12"])
        self.assertEqual("NOT_EXECUTED", self.boundary.reconcile("i-12", authoritative_executed=False))

    def test_reconciliation_rejects_non_unknown(self) -> None:
        self.boundary.outcomes["i-13"] = "EXECUTED"
        with self.assertRaises(ValueError):
            self.boundary.reconcile("i-13", authoritative_executed=True)

    def test_unknown_transition_cannot_overwrite_terminal_outcome(self) -> None:
        self.boundary.authorize("i-14", "read_record", self.args)
        self.assertEqual("EXECUTED", self.boundary.execute("i-14", "read_record", self.args))
        with self.assertRaises(ValueError):
            self.boundary.mark_unknown("i-14")
        self.assertEqual("EXECUTED", self.boundary.outcomes["i-14"])


if __name__ == "__main__":
    unittest.main(verbosity=2)
