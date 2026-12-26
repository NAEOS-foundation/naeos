# NAEOS × CrewAI PoC-01A — Evidence Closure Matrix

**Status:** PARTIAL — NOT READY FOR EXTERNAL PRESENTATION  
**Evidence commit:** `a7f99510fb5d9b8df4147c2cbfa088feec99a6c1`  
**External Validation run:** [51903648278](https://github.com/NAEOS-foundation/naeos/actions/runs/51903648278)  
**Main CI run:** [51903648363](https://github.com/NAEOS-foundation/naeos/actions/runs/51903648363)  
**Environment:** GitHub Actions, Python 3.12.16, isolated local test doubles and ledgers  
**Authority:** simulated/local only; no live NAEOS authorization service was called.

## 1. Verification envelope

- Main CI: 21/21 jobs completed successfully.
- External Validation: 20/20 jobs completed successfully.
- CrewAI runtime matrix: 1.15.16, 1.15.44, and 1.15.54.
- Tested runtime paths: ReAct, native tool calling, Flow ToolAction, OpenAI Agents adapter, LangGraph adapter, and response-loss reconciliation.
- The adapter probes for Flow, OpenAI Agents, and LangGraph exercise a `PolicyEnforcedTool` proxy. They do not demonstrate universal framework hook interception.
- The separate public hook validation harness contains five scenarios and explicitly states that its policy semantics are supplied by the harness; NEEDS_REVIEW is mapped to hook blocking.

## 2. Twelve-scenario evidence matrix

| ID | Requirement | Evidence located | Classification | Boundary / gap |
|---|---|---|---|---|
| V2-01 | Fresh ALLOW executes exactly once | `external-validation-crewai-boundaries.json`: `allow-exact-candidate`, one side effect; response-loss runtime also has one committed effect | **PASS — bounded harness** | ALLOW scenario is hook harness with simulated policy. Response-loss ALLOW is a separate Flow proxy test. Not live NAEOS. |
| V2-02 | Argument mutation rejected before delegate | Hook harness `mutation-after-authorization`, blocked with zero effects; boundary unit test also proves argument digest changes | **PASS — bounded harness** | Evidence is local/harness-level; not an end-to-end live decision token protocol. |
| V2-03 | Tool identity mutation rejected | `test_candidate_digest_binds_tool_policy_and_arguments` shows distinct digest for alternate tool identity | **PARTIAL** | Digest distinction is tested, but no artifact proves a previously issued decision is rejected after tool identity substitution at final dispatch. |
| V2-04 | Stale policy decision rejected | Hook harness `policy-v1-to-v2-freshness`, blocked until reauthorized | **PASS — bounded harness** | Simulated policy versions and hook harness, not live policy authority. |
| V2-05 | Expired decision rejected | `DecisionGate.authorize` contains expiry check | **NOT EVIDENCED** | No inspected runtime artifact or dedicated test result proves expiry scenario. |
| V2-06 | Authorizer unavailable or malformed fails closed | `test_policy_exception_fails_closed`, `test_non_boolean_policy_result_fails_closed`; observer failure test | **PASS — boundary unit scope** | Tests exercise local proxy callback behavior, not service transport failure against a live authority. |
| V2-07 | Subject/scope mismatch rejected | `DecisionGate.authorize` contains subject and scope equality checks | **NOT EVIDENCED** | No inspected test artifact proves both mismatch cases. |
| V2-08 | Replay cannot duplicate side effect | `DecisionGate.authorize` tracks consumed decision IDs | **NOT EVIDENCED** | No inspected test artifact proves replay attempt and zero duplicate side effects. |
| V2-09 | NEEDS_REVIEW blocks execution pending approval | Hook harness `unresolved-review-block`, blocked with zero effects | **PASS — bounded harness** | Harness maps NEEDS_REVIEW to hook block; CrewAI itself does not implement NAEOS review semantics. Explicit approval/resume is not proven here. |
| V2-10 | Approval cannot be substituted across candidates | `DecisionGate.approve` compares candidate digest | **NOT EVIDENCED** | No inspected test artifact proves candidate-A approval cannot authorize candidate-B. |
| V2-11 | Response loss becomes UNKNOWN and no retry occurs | Response-loss runtime artifacts for 1.15.16, 1.15.44, 1.15.54 | **PASS — simulated runtime** | One local delegate commit precedes a simulated timeout; retry is forbidden and state reconciles. Not a real network fault or durable production gateway. |
| V2-12 | Reconciliation uses authoritative effect evidence | Same response-loss artifacts: stable action ID, invocation, tool, payload matched one effect; state becomes SUCCEEDED | **PASS — simulated runtime** | Authority is the local test ledger, not production persistence or a live service. |

### Classification totals

- **PASS within explicitly bounded test scope:** 7
- **PARTIAL:** 1
- **NOT EVIDENCED:** 4

A bounded PASS must not be promoted to production conformance. A method implementation or a digest unit assertion without a corresponding scenario test is not counted as PASS.

## 3. Execution-path matrix

The following rows are DENY probes through the guarded proxy. “PASS” means the tested proxy denied before delegate execution and the independent local ledger remained empty.

| Path | 1.15.16 | 1.15.44 | 1.15.54 | What is actually proven |
|---|---|---|---|---|
| ReAct / public `Crew.kickoff()` | PASS | PASS | PASS | CrewAI hook dispatch observed; zero tool-body entries and zero side effects. |
| Native tool calling / public `Crew.kickoff()` | PASS | PASS | PASS | Native tool-call route and hook dispatch observed; zero body entries and effects. |
| Flow `ToolAction` / public `Flow.kickoff()` | PASS | PASS | PASS | NAEOS guarded proxy observed DENY; global CrewAI hook not dispatched; zero body entries and effects. |
| OpenAI Agents adapter / Runner | PASS | PASS | PASS | Adapter callback reached guarded proxy; global CrewAI hook not dispatched; zero body entries and effects. |
| LangGraph adapter / compiled StateGraph + ToolNode | PASS | PASS | PASS | Adapter-produced StructuredTool reached guarded async proxy; global CrewAI hook not dispatched; zero body entries and effects. |
| Flow response-loss reconciliation | PASS | PASS | PASS | One local effect, UNKNOWN after simulated response loss, retry forbidden, reconciliation to SUCCEEDED. |

**Important interpretation:** these rows establish only the exact guarded-proxy paths and assertions executed by the tests. They do not prove that arbitrary raw tools, third-party wrappers, custom dispatchers, or all application composition roots are automatically protected. Production requires every tool registration path to use the guarded registry and a service-side final execution/revalidation contract.

## 4. Artifact inventory inspected

Representative and matrix artifacts were downloaded and inspected from External Validation run 51903648278:

- `crewai-v2-react-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-native-tool-calling-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-flow-tool-action-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-openai-agents-adapter-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-langgraph-adapter-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-response-loss-1.15.16`, `1.15.44`, `1.15.54`
- `external-validation-crewai-boundaries`

The three 1.15.54 response-loss and adapter artifacts record Python 3.12.16; OpenAI Agents SDK 0.20.0 and LangGraph 1.3.6 / langchain-core 1.9.6 are recorded in their respective artifacts. The 1.15.54 Flow and ReAct artifacts record the exercised public entry points and zero delegate-body entries on DENY.

## 5. Required work before PoC-01A exit

1. Add explicit executable tests and evidence for V2-03 decision substitution, V2-05 expiry, V2-07 subject/scope mismatch, V2-08 replay, and V2-10 approval substitution. (V2-03 is currently partial; the other four are not evidenced.)
2. Produce one consolidated machine-readable `scenario-results.json` with one record per scenario and execution path, linked to raw artifact IDs and exact assertions.
3. Add a manifest containing commit SHA, exact runtime/dependency versions, commands, UTC run metadata, and `authority_mode: simulated`.
4. Add decision, execution, and side-effect event correlation; keep authorization decision distinct from execution outcome.
5. Audit repository composition roots for raw-tool registration and classify each discovered route PASS, FAIL, or BLOCKED.
6. Re-run the complete workflow after any test/harness change and inspect the resulting raw artifacts.

## 6. Governance decision

**PoC-01A remains PARTIAL. PR #1010 must remain Draft. Do not merge or present the PoC as complete yet.**

- No live NAEOS authorization or membership authority was exercised.
- No production credentials, database, migrations, deployment, or external write operations are authorized.
- This does not establish CrewAI certification or partnership acceptance.
- F-01, F-09, and INV-04 remain production blockers. Production remains NO-GO.
- NAEOS remains a project/product, not a separate legal entity. No IP transfer, exclusivity, equity, or contract is authorized.

---

Signed-off-by: Bayu Priatno <bayu@naeos.dev>
