#!/usr/bin/env python3
# Copyright 2026 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Centralized, fail-closed CrewAI composition helpers for PoC-01A.

This is an opt-in PoC factory, not a production application composition root.
All framework construction in an adopting application must use this factory;
Python cannot prevent unrelated code from invoking a raw delegate it still owns.
"""
from __future__ import annotations

from dataclasses import dataclass
from typing import Any, Callable, Iterable, Mapping, Sequence

from crewai.tools import BaseTool

from scripts.naeos_tool_boundary import (
    Authorizer,
    DecisionObserver,
    GuardedToolRegistry,
    PolicyEnforcedTool,
    require_guarded_tools,
)


@dataclass(frozen=True)
class GuardedToolBinding:
    """Private construction input for one raw tool and its policy callbacks."""

    delegate: BaseTool
    authorize: Authorizer
    observe: DecisionObserver
    policy_id: str = "naeos.default-deny-boundary/1"


class NAEOSCompositionFactory:
    """Single construction boundary for CrewAI agents, crews, Flows and adapters.

    Callers provide raw tools only as GuardedToolBinding inputs. Framework
    constructors receive only PolicyEnforcedTool instances. Adapter and Flow
    entry points reject raw tools rather than silently wrapping an unknown
    execution path.
    """

    def __init__(self) -> None:
        self._registry = GuardedToolRegistry()

    def guard_bindings(
        self, bindings: Iterable[GuardedToolBinding]
    ) -> tuple[PolicyEnforcedTool, ...]:
        guarded: list[PolicyEnforcedTool] = []
        for binding in bindings:
            if not isinstance(binding, GuardedToolBinding):
                raise TypeError("tool construction requires GuardedToolBinding")
            guarded.append(
                self._registry.register(
                    binding.delegate,
                    authorize=binding.authorize,
                    observe=binding.observe,
                    policy_id=binding.policy_id,
                )
            )
        return tuple(guarded)

    def build_agent(
        self,
        agent_factory: Callable[..., Any],
        *,
        bindings: Iterable[GuardedToolBinding],
        **kwargs: Any,
    ) -> Any:
        tools = list(self.guard_bindings(bindings))
        agent = agent_factory(tools=tools, **kwargs)
        # Fail startup if the framework constructor drops or replaces wrappers.
        require_guarded_tools(tuple(getattr(agent, "tools", ())))
        return agent

    def build_crew(
        self,
        crew_factory: Callable[..., Any],
        *,
        agents: Sequence[Any],
        **kwargs: Any,
    ) -> Any:
        if not agents:
            raise ValueError("crew requires at least one guarded agent")
        for agent in agents:
            require_guarded_tools(tuple(getattr(agent, "tools", ())))
        return crew_factory(agents=list(agents), **kwargs)

    def build_flow_tool_action(
        self,
        action_factory: Callable[..., Any],
        *,
        tool: BaseTool,
        **kwargs: Any,
    ) -> Any:
        guarded = require_guarded_tools([tool])[0]
        return action_factory(tool=guarded, **kwargs)

    def build_adapter(
        self,
        adapter_factory: Callable[..., Any],
        *,
        tools: Sequence[BaseTool],
        **kwargs: Any,
    ) -> Any:
        guarded = require_guarded_tools(tools)
        return adapter_factory(tools=list(guarded), **kwargs)

    @property
    def registered_tools(self) -> tuple[PolicyEnforcedTool, ...]:
        return self._registry.tools()
