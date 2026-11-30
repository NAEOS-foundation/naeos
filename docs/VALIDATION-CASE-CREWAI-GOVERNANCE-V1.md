# CrewAI Governance Validation Case v1

**Status:** Model-level conformance harness merged; Level B public-hook runtime probe expanded in Phase 2. Runtime evidence must be verified on the exact PR SHA.
**Reference:** CrewAI issue [#6025](https://github.com/crewAIInc/crewAI/issues/6025), PR [#7372](https://github.com/crewAIInc/crewAI/pull/7372).
**Purpose:** Reproducibly test NAEOS governance contracts while separating modeled policy decisions from framework runtime evidence.

## Scope and evidence levels

- **Level A — model conformance:** `scripts/validation_crewai_governance_case_v1.py` validates the expected contract against a small reference boundary (stdlib-only).
- **Level B — public hook runtime:** `scripts/external_validation_crewai_boundaries.py` runs CrewAI's public `before_tool_call` hook dispatch and a real `BaseTool` body. Scenarios include allow/exact candidate, explicit deny, unresolved review mapped to hook block, mutation-after-authorization, and policy freshness.
- **Level C — dispatch-path coverage:** Flow tool actions and OpenAI/LangGraph adapters require separate probes against a CrewAI commit with the relevant upstream implementation. No adapter coverage is inferred from Level B.

## Reproduction

Model-level tests:

```bash
python3 scripts/validation_crewai_governance_case_v1.py
```

Real CrewAI runtime probe (requires supported CrewAI dependency):

```bash
python3 scripts/external_validation_crewai_boundaries.py --output /tmp/naeos-crewai-boundaries.json
```

The `.github/workflows/external-validation-crewai-boundaries.yml` workflow runs the public-hook probe on PRs touching the relevant paths and by manual dispatch. Evidence is complete only when the workflow succeeds on the exact head SHA and its uploaded JSON artifact is present.

## Runtime acceptance cases

| ID | Scenario | Expected | Evidence level |
|---|---|---|---|
| RT-01 | Unblocked exact candidate | Real BaseTool body executes once | Public-hook runtime |
| RT-02 | Explicit deny | Body not invoked | Public-hook runtime |
| RT-03 | Unresolved review | Harness maps review to block; body not invoked | Public-hook runtime; semantics supplied by harness |
| RT-04 | Mutation after authorization | Reject before body | Public-hook runtime |
| RT-05 | Stale policy version | Reject before body | Public-hook runtime |
| RT-06 | UNKNOWN after response loss | Preserve/reconcile authoritative outcome | Separate response-loss runtime probes |
| RT-07 | Flow ToolAction | Framework dispatch path validated separately | Level C |
| RT-08 | OpenAI Agents / LangGraph adapter | Adapter dispatch path validated separately | Level C |

## Evidence limitations

- The runtime tests execute CrewAI's public hook dispatcher and a real local tool body. Policy and authorization semantics are supplied by the harness; CrewAI is not claimed to natively implement NAEOS policy semantics.
- NEEDS_REVIEW is modeled by mapping it to the public hook's block result; no native review workflow is asserted.
- The harness is not a production authorization engine, durable ledger, distributed idempotency system, or authoritative side-effect reconciliation service.
- PASS is limited to assertions that actually execute. Missing runtime or CI evidence is BLOCKED, not PASS.

## Verification record

- Level A model harness: 14 tests.
- Level B runtime probe: 5 scenarios; execution on a PR head SHA remains pending until CI completes.
- Level C adapter and Flow coverage: separately reported by the dedicated runtime matrix; do not assume pass without exact-SHA evidence.
