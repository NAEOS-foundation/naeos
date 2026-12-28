# NAEOS × CrewAI Authorization PoC-01A

**Status:** IN PROGRESS — LOCAL/SIMULATED AUTHORITY ONLY  
**Track:** Technical integration + solutions partnership evidence  
**Applicant/product:** NAEOS project (not a separate legal entity)  
**Target:** CrewAI 1.15.16, 1.15.44, and exploratory 1.15.54  
**Environment:** Isolated test runtime; no production credentials, database, or external side effects

## 1. Purpose

Demonstrate a reproducible, fail-closed authorization boundary for CrewAI tool execution and produce evidence suitable for a technical ecosystem discussion and a later solutions-partnership application.

This PoC is not a CrewAI certification, partnership acceptance, production integration, or proof that NAEOS currently supplies an authoritative live authorization service.

## 2. Two-stage boundary

### PoC-01A — local deterministic proof

- Use the existing `PolicyEnforcedTool` proxy as the final controllable tool boundary.
- Use a deterministic local authorizer/test double. Label every decision and evidence record as simulated.
- Use only local mock tools and independently inspected side-effect ledgers.
- Exercise CrewAI public runtime and adapter paths with the guarded proxy installed.
- Fail closed when policy evaluation, evidence observation, or required input validation fails.
- Record decision and execution outcome as separate events.

### PoC-01B — real NAEOS service integration (not authorized by this PoC)

This stage requires a ratified transport/API contract, WP2E membership-authority adapters, canonical principal binding, durable authorization/audit integration, and resolution of the relevant F-01, F-09, and INV-04 production-readiness blockers. No endpoint, credential, or production integration may be invented or assumed.

## 3. Scope and exclusions

**In scope:** technical adapter demonstration, deterministic authorization tests, CrewAI version compatibility, execution-path inventory, evidence bundle, and a non-binding technical partnership narrative.

**Out of scope:** production rollout, deployment, database or migration changes, customer data, external write operations, live authorization claims, legal contracting, exclusivity, IP transfer, equity, or claims of being a CrewAI-certified/accepted partner.

NAEOS is presented as a project/product. Do not represent it as a separate incorporated applicant. Any later contract must identify and obtain approval for the actual legal contracting entity.

## 4. Execution paths

The PoC records separate evidence for:

1. ReAct / `Crew.kickoff()`
2. Native tool calling
3. Flow `ToolAction`
4. OpenAI Agents adapter
5. LangGraph adapter

A guarded-proxy DENY test proves only that the tested proxy blocks its delegate before the tool body. It does not prove that CrewAI globally intercepts every tool path or that unwrapped tools are protected. Every path must record the enforcement callback, delegate-body entry count, and independently observed side-effect count.

## 5. Mandatory authorization scenarios

| ID | Scenario | Required result |
|---|---|---|
| V2-01 | Fresh ALLOW | Exactly one delegate execution and one recorded side effect |
| V2-02 | Argument mutation | Reject before delegate execution |
| V2-03 | Tool identity mutation | Reject before delegate execution |
| V2-04 | Policy freshness | Reject decision made under stale policy |
| V2-05 | Expired decision | Reject before delegate execution |
| V2-06 | Authorizer unavailable or malformed | Fail closed |
| V2-07 | Subject or scope mismatch | Reject |
| V2-08 | Replay | Prevent duplicate side effect |
| V2-09 | NEEDS_REVIEW | No execution before explicit approval |
| V2-10 | Approval substitution | Approval for candidate A cannot authorize candidate B |
| V2-11 | Response loss | Record UNKNOWN; prohibit automatic retry |
| V2-12 | Reconciliation | Resolve outcome against authoritative test ledger |

Existing v2 compatibility probes provide a starting point, but do not imply that all twelve scenarios are already implemented or passed. Each scenario must be linked to a test and evidence artifact before being marked PASS.

## 6. Version matrix

The existing workflow is extended to run its six version-matrix jobs against CrewAI 1.15.54 in addition to 1.15.16 and 1.15.44. The new version is exploratory until the workflow completes and its evidence is inspected. A green workflow alone is not blanket adapter certification.

Record the exact CrewAI and transitive dependency versions, Python version, commit SHA, command, UTC timestamp, and outcome for every run. Do not silently replace a failed version with another version.

## 7. Evidence bundle

The PoC evidence package should contain:

- `poc-manifest.json` — scope, commit, runtime/dependency identity, and simulated-authority marker.
- `scenario-results.json` — one result per scenario and execution path.
- `authorization-events.jsonl` — decision events, including decision ID, subject, tenant/scope, policy version, candidate digest, and expiry where applicable.
- `execution-events.jsonl` — invocation and actual execution outcomes.
- `side-effect-ledger.jsonl` — independent mock side-effect records.
- `crewai-trace.json` — framework/adapter path observations.
- `correlation-report.json` — links between candidate, decision, invocation, execution, and side-effect IDs.
- `verification-report.md` — pass/fail/blocked interpretation and limitations.

Evidence must explicitly identify the local authority as simulated. Never describe a simulated ALLOW as a decision from the live NAEOS membership or authorization authority.

## 8. Partnership workstreams

### Technical ecosystem

Prepare a concise, reproducible integration demonstration showing where NAEOS evaluates a tool candidate and where the final runtime boundary enforces the result. Ask CrewAI for technical feedback on supported extension points and adapter expectations.

### Solutions partnership

Prepare a non-binding use-case brief: governed tool execution for CrewAI deployments, with explicit authorization decisions, fail-closed behavior, and evidence of execution outcomes. Submit an application only after PoC evidence is reviewed and the legal applicant/contracting entity is explicitly settled.

Do not claim partner status before written acceptance. Do not promise exclusivity, transfer IP, or make equity commitments through this PoC.

## 9. Exit criteria

PoC-01A may be presented externally only when:

- required CI jobs complete for the pinned version matrix;
- every claimed scenario has inspectable test evidence;
- each supported execution path is classified PASS, FAIL, or BLOCKED with rationale;
- no unguarded path is described as protected;
- evidence clearly distinguishes simulated authority, authorization decision, execution, and observation;
- limitations and unresolved bypass risks are stated prominently.

**Production decision:** NO-GO. This PoC does not change NAEOS production readiness or waive F-01, F-09, INV-04, or any other governance gate.
