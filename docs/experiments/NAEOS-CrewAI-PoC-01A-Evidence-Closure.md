# NAEOS × CrewAI PoC-01A — Evidence Closure Matrix

**Status:** PARTIAL — BOUNDED PoC EVIDENCE UPDATED; NOT READY FOR EXTERNAL PRESENTATION  
**Validated code commit:** `fbca5f56bc24f41acedf5d9e07a7b67b30ba9681`  
**External Validation run:** [51908184245](https://github.com/NAEOS-foundation/naeos/actions/runs/51908184245) — 20/20 jobs successful  
**Main CI run:** [51908184200](https://github.com/NAEOS-foundation/naeos/actions/runs/51908184200) — 22/22 jobs successful  
**DCO:** [51908184229](https://github.com/NAEOS-foundation/naeos/actions/runs/51908184229) — success  
**Documentation Gate:** [51908184192](https://github.com/NAEOS-foundation/naeos/actions/runs/51908184192) — success  
**Sign-off check:** [51908184277](https://github.com/NAEOS-foundation/naeos/actions/runs/51908184277) — success  
**Environment:** GitHub Actions, Python 3.12.16, isolated local test doubles and ledgers  
**Authority:** simulated/local only; no live NAEOS authorization service was called.

## 1. Verification envelope

- Main CI on validated code commit: 22/22 jobs completed successfully, including CI Gate.
- External Validation on validated code commit: 20/20 jobs completed successfully.
- Boundary unit-test job: `tests.test_naeos_tool_boundary` 10/10 and `tests.test_crewai_compat_v2_harness` 26/26 passed; command for the latter: `python -m unittest tests.test_crewai_compat_v2_harness -v`.
- CrewAI runtime matrix: 1.15.16, 1.15.44, and 1.15.54.
- Tested runtime paths: ReAct, native tool calling, Flow ToolAction, OpenAI Agents adapter, LangGraph adapter, and response-loss reconciliation.
- The adapter probes for Flow, OpenAI Agents, and LangGraph exercise a `PolicyEnforcedTool` proxy. They do not demonstrate universal framework hook interception.
- The separate public hook validation harness contains five scenarios and explicitly states that its policy semantics are supplied by the harness; NEEDS_REVIEW is mapped to hook blocking.

## 2. Twelve-scenario evidence matrix

| ID | Requirement | Evidence located | Classification | Boundary / gap |
|---|---|---|---|---|
| V2-01 | Fresh ALLOW executes exactly once | `external-validation-crewai-boundaries.json`: `allow-exact-candidate`, one side effect; response-loss runtime also has one committed effect | **PASS — bounded harness** | ALLOW scenario is hook harness with simulated policy. Response-loss ALLOW is a separate Flow proxy test. Not live NAEOS. |
| V2-02 | Argument mutation rejected before delegate | Hook harness `mutation-after-authorization`, blocked with zero effects; boundary unit test also proves argument digest changes | **PASS — bounded harness** | Evidence is local/harness-level; not an end-to-end live decision token protocol. |
| V2-03 | Tool identity mutation rejected | `test_candidate_digest_binds_tool_policy_and_arguments` shows distinct digest for alternate tool identity | **PASS — DecisionGate unit scope** | `DecisionLifecycleTests.test_v2_03_tool_identity_mutation_is_rejected` issues a decision for one tool and proves authorization rejects a changed tool identity. This proves local gate binding, not service-side final dispatch. |
| V2-04 | Stale policy decision rejected | Hook harness `policy-v1-to-v2-freshness`, blocked until reauthorized | **PASS — bounded harness** | Simulated policy versions and hook harness, not live policy authority. |
| V2-05 | Expired decision rejected | `DecisionGate.authorize` contains expiry check | **PASS — DecisionGate unit scope** | `DecisionLifecycleTests.test_v2_05_expired_decision_is_rejected` advances the deterministic clock to the expiry boundary and proves authorization rejects the decision. |
| V2-06 | Authorizer unavailable or malformed fails closed | `test_policy_exception_fails_closed`, `test_non_boolean_policy_result_fails_closed`; observer failure test | **PASS — boundary unit scope** | Tests exercise local proxy callback behavior, not service transport failure against a live authority. |
| V2-07 | Subject/scope mismatch rejected | `DecisionGate.authorize` contains subject and scope equality checks | **PASS — DecisionGate unit scope** | `DecisionLifecycleTests.test_v2_07_subject_and_scope_mismatch_rejected` separately rejects a changed subject and a changed scope. |
| V2-08 | Single-use decision replay rejected | `DecisionLifecycleTests.test_v2_08_single_use_decision_replay_rejected` | **PASS — DecisionGate unit scope** | The local gate rejects reuse of a consumed decision. This test does **not** assert downstream side-effect count; end-to-end replay/no-duplicate-effect remains NOT EVIDENCED. |
| V2-09 | NEEDS_REVIEW blocks execution pending approval | Hook harness `unresolved-review-block`, blocked with zero effects | **PASS — bounded harness** | Harness maps NEEDS_REVIEW to hook block; CrewAI itself does not implement NAEOS review semantics. Explicit approval/resume is not proven here. |
| V2-10 | Approval cannot be substituted across candidates | `DecisionGate.approve` compares candidate digest | **PASS — DecisionGate unit scope** | `DecisionLifecycleTests.test_v2_10_approval_candidate_substitution_rejected` proves approval for a changed candidate is rejected and cannot authorize that candidate. |
| V2-11 | Response loss becomes UNKNOWN and no retry occurs | Response-loss runtime artifacts for 1.15.16, 1.15.44, 1.15.54 | **PASS — simulated runtime** | One local delegate commit precedes a simulated timeout; retry is forbidden and state reconciles. Not a real network fault or durable production gateway. |
| V2-12 | Reconciliation uses authoritative effect evidence | Same response-loss artifacts: stable action ID, invocation, tool, payload matched one effect; state becomes SUCCEEDED | **PASS — simulated runtime** | Authority is the local test ledger, not production persistence or a live service. |

### Classification totals

- **PASS within explicitly bounded test scope:** 12
- **PARTIAL:** 0
- **NOT EVIDENCED:** 0

The five previously open scenarios are now explicit deterministic `DecisionGate` lifecycle unit tests and were executed in External Validation CI (26/26 harness tests passed). Their PASS status is strictly limited to local deterministic gate behavior. In particular, V2-08 proves local replay rejection only; downstream side-effect count on rejected replay remains NOT EVIDENCED. None of these tests proves live service-side final dispatch/revalidation.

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

Runtime matrix artifacts were downloaded and inspected from the earlier full runtime run 51903648278. The latest External Validation run 51908184245 also produced refreshed artifacts for commit `fbca5f5`; artifact inventory includes `external-validation-crewai-boundaries` (ID `17896467889`), CrewAI ReAct 1.15.54 (ID `17896930587`), Flow ToolAction 1.15.54 (ID `17897080152`), and response-loss 1.15.54 (ID `17897125177`), alongside the remaining version-matrix artifacts. The lifecycle unit-test job completed successfully in the same run.

Representative and matrix artifacts from the original runtime matrix run 51903648278:

- `crewai-v2-react-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-native-tool-calling-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-flow-tool-action-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-openai-agents-adapter-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-langgraph-adapter-1.15.16`, `1.15.44`, `1.15.54`
- `crewai-v2-response-loss-1.15.16`, `1.15.44`, `1.15.54`
- `external-validation-crewai-boundaries`

The three 1.15.54 response-loss and adapter artifacts record Python 3.12.16; OpenAI Agents SDK 0.20.0 and LangGraph 1.3.6 / langchain-core 1.9.6 are recorded in their respective artifacts. The 1.15.54 Flow and ReAct artifacts record the exercised public entry points and zero delegate-body entries on DENY.

## 5. Required work before PoC-01A exit

1. Publish and retain a consolidated machine-readable `scenario-results.json` linked to the current CI run and raw artifact IDs.
2. Add a reproducible evidence manifest with exact commit SHA, runtime/dependency versions, commands, UTC run metadata, and `authority_mode: simulated`.
3. Add decision, execution, and side-effect event correlation; keep authorization decision distinct from execution outcome. Existing local lifecycle tests do not yet establish this end-to-end correlation.
4. Audit repository composition roots for raw-tool registration and classify each discovered route PASS, FAIL, or BLOCKED.
5. Add an integration-level replay test that asserts downstream side-effect count remains exactly one/zero on rejected replay, and test final service-side revalidation under a live-like service boundary.
6. Re-run affected workflows after evidence/report changes and inspect the resulting raw artifacts.

## 6. Composition-root and registration audit

**Classification: BLOCKED — application-wide enforcement not established.**

Repository evidence reviewed:
- scripts/naeos_tool_boundary.py defines PolicyEnforcedTool, GuardedToolRegistry, and require_guarded_tools.
- tests/test_naeos_tool_boundary.py exercises registry wrapping and rejects raw tools only when callers explicitly use the registry/helper.
- The CrewAI runtime probes construct and pass PolicyEnforcedTool instances directly into their test Crew/Flow/adapter paths.
- The PR #1010 file set contains workflow and evidence-document changes; it does not add an application composition root that constructs production CrewAI agents, Flows, or adapters.
- Code search found the registry referenced in the helper, its tests, and documentation; no application-level mandatory registration integration was evidenced.

Therefore:
- **PASS:** tested proxy paths deny before delegate execution under the harness conditions.
- **BLOCKED:** mandatory registration across all application composition roots; no central factory/container guard was demonstrated.
- **NOT EVIDENCED:** exhaustive inventory of every possible raw BaseTool registration or third-party/custom dispatch path.
- No FAIL is assigned to an application runtime path because no live application composition root was identified and exercised in this PoC.

Required next proof: introduce or identify the actual application composition root, route all CrewAI tool construction through a mandatory guarded factory/registry, and add negative tests showing raw-tool registration is rejected at each root, including Flow and adapter routes.

## 7. Evidence consistency correction

V2-08 is PASS only for local DecisionGate single-use replay rejection. The downstream side-effect assertion remains NOT EVIDENCED. This distinction is preserved in the scenario table and must not be collapsed into an end-to-end replay safety claim.
## 8. Governance decision

**PoC-01A remains PARTIAL. PR #1010 must remain Draft. Do not merge or present the PoC as complete yet.**

- No live NAEOS authorization or membership authority was exercised.
- No production credentials, database, migrations, deployment, or external write operations are authorized.
- This does not establish CrewAI certification or partnership acceptance.
- F-01, F-09, and INV-04 remain production blockers. Production remains NO-GO.
- NAEOS remains a project/product, not a separate legal entity. No IP transfer, exclusivity, equity, or contract is authorized.

---

Validated code commit: `fbca5f56bc24f41acedf5d9e07a7b67b30ba9681`  
Evidence report revision: 2026-12-26  

Signed-off-by: Bayu Priatno <bayu@naeos.dev>
