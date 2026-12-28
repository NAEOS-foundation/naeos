#!/usr/bin/env python3
# Copyright 2026 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Tests for mandatory guarded-tool composition in the PoC factory."""
from __future__ import annotations

import unittest
from dataclasses import dataclass
from typing import Any, ClassVar

from crewai.tools import BaseTool

from scripts.naeos_crewai_factory import (
    GuardedToolBinding,
    NAEOSCompositionFactory,
)
from scripts.naeos_tool_boundary import PolicyEnforcedTool


class ProbeTool(BaseTool):
    name: str = "naeos_factory_probe"
    description: str = "Local test tool."

    calls: ClassVar[int] = 0

    def _run(self, value: str) -> str:
        type(self).calls += 1
        return value


@dataclass
class FakeAgent:
    tools: list[BaseTool]


@dataclass
class FakeCrew:
    agents: list[Any]


@dataclass
class FakeAction:
    tool: BaseTool


@dataclass
class FakeAdapter:
    tools: list[BaseTool]


class CompositionFactoryTests(unittest.TestCase):
    def setUp(self) -> None:
        ProbeTool.calls = 0
        self.events: list[Any] = []
        self.factory = NAEOSCompositionFactory()
        self.raw = ProbeTool()
        self.binding = GuardedToolBinding(
            delegate=self.raw,
            authorize=lambda _name, _args: False,
            observe=self.events.append,
            policy_id="naeos.factory-test/1",
        )

    def test_agent_receives_only_guarded_tool(self) -> None:
        agent = self.factory.build_agent(FakeAgent, bindings=[self.binding])
        self.assertEqual(len(agent.tools), 1)
        self.assertIsInstance(agent.tools[0], PolicyEnforcedTool)
        with self.assertRaises(PermissionError):
            agent.tools[0].run(value="blocked")
        self.assertEqual(ProbeTool.calls, 0)

    def test_raw_tool_binding_is_rejected(self) -> None:
        with self.assertRaises(TypeError):
            self.factory.build_agent(FakeAgent, bindings=[self.raw])  # type: ignore[list-item]

    def test_crew_rejects_agent_with_raw_tool(self) -> None:
        raw_agent = FakeAgent(tools=[self.raw])
        with self.assertRaises(TypeError):
            self.factory.build_crew(FakeCrew, agents=[raw_agent])

    def test_flow_action_rejects_raw_tool_and_accepts_guarded(self) -> None:
        with self.assertRaises(TypeError):
            self.factory.build_flow_tool_action(FakeAction, tool=self.raw)
        guarded = self.factory.guard_bindings([self.binding])[0]
        action = self.factory.build_flow_tool_action(FakeAction, tool=guarded)
        self.assertIs(action.tool, guarded)

    def test_adapter_rejects_raw_tools(self) -> None:
        with self.assertRaises(TypeError):
            self.factory.build_adapter(FakeAdapter, tools=[self.raw])
        guarded = self.factory.guard_bindings([self.binding])[0]
        adapter = self.factory.build_adapter(FakeAdapter, tools=[guarded])
        self.assertEqual(adapter.tools, [guarded])

    def test_duplicate_tool_identity_fails_closed(self) -> None:
        self.factory.guard_bindings([self.binding])
        with self.assertRaises(ValueError):
            self.factory.guard_bindings([self.binding])


if __name__ == "__main__":
    unittest.main(verbosity=2)
