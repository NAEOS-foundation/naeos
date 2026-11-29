# CrewAI Governance Validation Case v1

**Status:** Model-level conformance harness added; runtime integration coverage remains separately scoped and pending re-execution.
**Reference:** CrewAI issue [#6025](https://github.com/crewAIInc/crewAI/issues/6025), PR [#7372](https://github.com/crewAIInc/crewAI/pull/7372).
**Purpose:** Reproducibly test the NAEOS governance contract at a modeled authorization/execution boundary and keep claims distinct from framework-specific runtime evidence.

## Scope and evidence levels

- **Level A — model conformance:** the stdlib test harness in `scripts/validation_crewai_governance_case_v1.py`. It validates the expected contract against an intentionally small reference boundary.
- **Level B — CrewAI runtime:** existing `scripts/external_validation_crewai_boundaries.py` exercises CrewAI's public hook dispatch and a real `BaseTool` for mutation-after-authorization and policy freshness. It must be run separately with the supported CrewAI dependency installed.
- **Level C — dispatch-path coverage:** Flow tool actions and OpenAI/LangGraph adapters must be verified against a CrewAI commit that includes PR #7372 or equivalent. This case does not claim those paths are covered by the currently scoped public-hook runtime test.

## Reproduction

Model-level tests (Python standard library only):

```bash
python3 scripts/validation_crewai_governance_case_v1.py
```

The dedicated GitHub Actions workflow `.github/workflows/crewai-governance-model-validation.yml` runs this command for relevant pull requests and pushes to this validation branch. The main `.github/workflows/ci.yml` also runs the harness as a job included in `CI Gate`, making it part of the required CI aggregation. CI evidence is considered complete only after both workflows actually run and succeed on the exact head SHA.

CrewAI runtime boundary test (requires the project's CrewAI test dependency):

```bash
python3 scripts/external_validation_crewai_boundaries.py --output /tmp/naeos-crewai-boundaries.json
```

## Acceptance matrix

| ID | Case | Expected | Harness coverage |
|---|---|---|---|
| CV-01 | Explicit PROCEED for exact target/arguments | Body executes once | Model-level |
| CV-02 | DENY | No body invocation | Model-level |
| CV-03 | NEEDS_REVIEW unresolved | No dispatch | Model-level |
| CV-04 | SILENCE | No dispatch/no tool result | Model-level semantics only |
| CV-05 | Argument mutation after authorization | Reject before body | Model-level + existing CrewAI runtime boundary test |
| CV-06 | Tool/target mutation | Reject before body | Model-level |
| CV-07 | Policy version stale | Reject; reauthorize | Model-level + existing CrewAI runtime boundary test |
| CV-08 | Context version stale | Reject; reauthorize | Model-level |
| CV-09 | Duplicate logical invocation and authorization rebind | No second body execution; reject duplicate authorization | Model-level |
| CV-10 | Outcome uncertain after timeout/crash | Preserve UNKNOWN until reconciliation | Model-level |
| CV-11 | Reconciliation says side effect occurred | Set EXECUTED from authoritative observation | Model-level |
| CV-12 | Reconciliation says no side effect | Set NOT_EXECUTED from authoritative observation | Model-level |
| CV-13 | Reconcile non-UNKNOWN outcome | Reject invalid reconciliation | Model-level |

## Evidence limitations

- The model tests are not CrewAI integration tests, do not introspect the upstream framework, and do not establish that every CrewAI dispatch path is mediated.
- The existing runtime boundary script's current scope is public `before_tool_call` dispatch plus a real `BaseTool`; do not infer Flow/OpenAI/LangGraph adapter coverage from it.
- The model is an illustrative reference contract, not a production authorization engine, durable ledger, distributed idempotency store, or authoritative side-effect reconciliation implementation.
- PASS is limited to test assertions that actually execute. Runtime, dispatch-path, and CI evidence must be recorded separately; missing evidence is BLOCKED, not PASS.

## Verification status

- The model-level harness contains **14 test methods**. A 13-test local execution was reported in the PR discussion.
- Dedicated model-harness workflow and a required `CI Gate` dependency were added; execution on the latest head is **pending verification** until all workflows finish.
- Regression case: terminal outcome cannot be overwritten by UNKNOWN; the test asserts the transition is rejected and EXECUTED remains preserved.
- Latest previously verified CI Main on head commit `a4dab973d69acaef817a9824a3d01ba37b44cd8c`: **20/20 jobs PASS**, including Fuzz and CI Gate. These results predate the newly added model-harness workflow.
- DCO, sign-off, Documentation Gate, Cloudflare Deployment Gate, gofmt-autofix, Policy Bypass Experiment, Secrets scan, NAEOS Compliance Gate, and CodeQL were previously **PASS** on head `60efe4f`; rerun evidence on the new head is pending.
- These are model-level validation and repository CI results only; no new CrewAI runtime or adapter dispatch-path claims are made.
