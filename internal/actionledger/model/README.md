# Phase 3 Action Ledger — Pure Lifecycle Prototype

**Status: prototype only; not ratified and not production code.**

This package validates a proposed lifecycle graph only. It intentionally contains
no persistence, authorization, identity resolution, policy evaluation, network
calls, tool execution, retry logic, or reconciliation evidence verification.

## Prototype invariants
- No self-transition and no unknown enum values.
- Denied and resolved outcomes are terminal.
- Dispatching can resolve to success, failure, or UNKNOWN.
- UNKNOWN cannot dispatch or retry directly; it must enter reconciliation.
- Inconclusive reconciliation returns to UNKNOWN; only an authoritative result
  resolves it to success/failure.

The graph is deliberately minimal and remains subject to WP0 design ratification.
Do not import this package into runtime code before architecture approval and
compatibility review. Tests cover every state pair in the current graph.
