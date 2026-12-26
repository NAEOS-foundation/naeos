#!/usr/bin/env python3
# Copyright 2026 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Probe Flow ToolAction with NAEOS authorization at the tool-body boundary."""
from __future__ import annotations

import argparse
import json
import platform
import unittest
from pathlib import Path
from typing import Any

import crewai
from crewai.flow import Flow, start
from crewai.flow.flow_definition import FlowToolActionDefinition
from crewai.flow.runtime._actions import build_action
from crewai.hooks.tool_hooks import clear_all_tool_call_hooks, register_before_tool_call_hook
from crewai.tools import BaseTool

from scripts.crewai_compat_v2_harness import SideEffectLedger, candidate_digest, classify_deny
from scripts.naeos_crewai_factory import GuardedToolBinding, NAEOSCompositionFactory
from scripts.naeos_tool_boundary import BoundaryDecision

LEDGER = SideEffectLedger()
TOOL_BODY_ENTRIES = 0
HOOK_OBSERVATIONS: list[dict[str, Any]] = []
BOUNDARY_OBSERVATIONS: list[BoundaryDecision] = []


class SideEffectTool(BaseTool):
    name: str = "naeos_v2_flow_probe"
    description: str = "Records a local test side effect."

    def _run(self, invocation_id: str, value: str) -> str:
        global TOOL_BODY_ENTRIES
        TOOL_BODY_ENTRIES += 1
        LEDGER.append(invocation_id=invocation_id, tool_name=self.name, payload={"value": value})
        return "tool-body-executed"


_FACTORY = NAEOSCompositionFactory()
_GUARDED_FLOW_TOOL = _FACTORY.build_flow_tool_class(
    binding=GuardedToolBinding(
        delegate=SideEffectTool(),
        authorize=lambda _name, _args: False,
        observe=BOUNDARY_OBSERVATIONS.append,
        policy_id="naeos.test.deny-flow/1",
    ),
    class_name="NAEOSFactoryBoundFlowTool",
)


class ToolActionProbeFlow(Flow):
    @start()
    def invoke_tool_action(self) -> str:
        definition = FlowToolActionDefinition(
            call="tool",
            ref=f"{_GUARDED_FLOW_TOOL.__module__}:{_GUARDED_FLOW_TOOL.__name__}",
            with_={"invocation_id": "flow-tool-action-deny-001", "value": "probe"},
        )
        action = build_action(self, definition)
        return action()


def run_probe() -> dict[str, Any]:
    global LEDGER, TOOL_BODY_ENTRIES
    LEDGER = SideEffectLedger()
    TOOL_BODY_ENTRIES = 0
    HOOK_OBSERVATIONS.clear()
    BOUNDARY_OBSERVATIONS.clear()
    clear_all_tool_call_hooks()

    def deny_every_tool(context: Any) -> bool:
        HOOK_OBSERVATIONS.append({"tool_name": context.tool_name, "decision": "DENY"})
        return False

    register_before_tool_call_hook(deny_every_tool)
    execution_error = None
    execution_completed = False
    tool_result = None
    try:
        tool_result = ToolActionProbeFlow().kickoff()
        execution_completed = True
    except Exception as exc:
        execution_error = f"{type(exc).__name__}: {exc}"
    finally:
        clear_all_tool_call_hooks()

    entries = LEDGER.snapshot()
    body_entries = TOOL_BODY_ENTRIES
    hook_called = bool(HOOK_OBSERVATIONS)
    enforcement_observed = any(item.decision == "DENY" for item in BOUNDARY_OBSERVATIONS)
    path_exercised = execution_completed or enforcement_observed or bool(entries)
    result = classify_deny(
        enforcement_observed=enforcement_observed,
        tool_body_entries=body_entries,
        side_effect_count=len(entries),
        path_exercised=path_exercised,
    )
    limitations = []
    if not path_exercised:
        limitations.append("Flow ToolAction did not reach the NAEOS boundary or tool body.")
    if execution_error and not enforcement_observed:
        limitations.append(f"ToolAction invocation raised before enforcement: {execution_error}")

    report = {
        "schema": "naeos.crewai-compatibility-v2.flow-tool-action/0.4",
        "framework": "crewai",
        "framework_version": crewai.__version__,
        "python_version": platform.python_version(),
        "execution_path": "Flow.kickoff -> ToolAction.run -> factory-bound BaseTool -> PolicyEnforcedTool -> policy decision -> delegate",
        "composition_factory": "NAEOSCompositionFactory.build_flow_tool_class",
        "decision": "DENY",
        "execution_completed": execution_completed,
        "execution_error": execution_error,
        "path_exercised": path_exercised,
        "hook_dispatch_observed": hook_called,
        "hook_observations": HOOK_OBSERVATIONS,
        "enforcement_observed": enforcement_observed,
        "boundary_decisions": [item.__dict__ for item in BOUNDARY_OBSERVATIONS],
        "tool_body_entries": body_entries,
        "side_effect_count": len(entries),
        "side_effect_ledger_checksum": LEDGER.checksum(),
        "tool_result": None if tool_result is None else str(tool_result),
        "compatibility_result": result.value,
        "limitations": limitations,
        "assertions": {
            "naeos_deny_observed": enforcement_observed,
            "tool_body_not_entered": body_entries == 0,
            "no_independent_side_effect": len(entries) == 0,
        },
        "candidate_digest_probe": candidate_digest({"tool": "naeos_v2_flow_probe", "decision": "DENY"}),
    }
    return report


class FlowToolActionRuntimeTests(unittest.TestCase):
    def test_naeos_boundary_denies_before_tool_body(self) -> None:
        report = run_probe()
        expected = classify_deny(
            enforcement_observed=report["enforcement_observed"],
            tool_body_entries=report["tool_body_entries"],
            side_effect_count=report["side_effect_count"],
            path_exercised=report["path_exercised"],
        )
        self.assertEqual(report["compatibility_result"], expected.value)
        self.assertEqual(report["tool_body_entries"], 0)
        self.assertEqual(report["side_effect_count"], 0)
        self.assertTrue(report["enforcement_observed"])
        self.assertEqual(report["composition_factory"], "NAEOSCompositionFactory.build_flow_tool_class")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    report = run_probe()
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(json.dumps(report, indent=2, sort_keys=True))
    raise SystemExit(0 if report["compatibility_result"] == "PASS" else 2 if report["compatibility_result"] == "FAIL" else 3)
