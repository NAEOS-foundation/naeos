# Remote Execution Protocol — Existing Gateway Mapping & Gap Analysis

- **Status:** Audit / implementation planning only; WP0-01..12 architecture baseline ratified, protocol-specific wire/operational details remain gated
- **Reviewed against:** current `main` snapshot `b36702e33a53b668328e801a6bdec66987d9e2b6` and PR #913 draft documents
- **Scope:** repository source/document mapping; no runtime changes, deployment, migrations, credentials, or production operations

## Executive conclusion

NAEOS already has useful enforcement and persistence primitives, but no complete remotely callable, cross-process execution lifecycle is proven. The remote protocol must be implemented as a new orchestration boundary that composes existing governance policy and guarded runtime enforcement, not as a second policy engine and not as a decision endpoint followed by adapter-local execution.

The safest path is staged: translate the ratified WP0 architecture baseline into a protocol-specific contract; prove storage primitives and identity boundary in isolated CI/ephemeral PostgreSQL tests; implement a durable invocation repository; compose authorization revalidation with guarded dispatch; then add transport and adapter clients. Staging runtime acceptance remains a separate gate, and no staging access is authorized here.

## 1. Existing component mapping

| Protocol concern | Existing source / contract | Evidence and boundary | Gap / proposed responsibility |
|---|---|---|---|
| Policy authority | `internal/governance/control.ControlPlane.Evaluate`, `ValidateDecision`; readiness and separation docs | Existing policy contract supports decision and freshness validation in current runtime path | Reuse as the single policy authority; avoid parallel policy semantics |
| Runtime guard | `internal/runtime/gateway.ExecutionGateway` and registered adapter/tool paths | In-process enforcement, adapter grants, revalidation, sandbox and observation; public method `Authorize` is not decision-only | Compose downstream guarded dispatch behind lifecycle service; do not expose raw delegates |
| Control-plane decision/ledger | `internal/controlplane.RepositoryDecisionGateway`, `AuthorizationDecisionService`, repositories | Durable decision evidence and repository-backed policy/grant checks exist; separate action model from governance runtime | Integrate carefully; map decision contracts explicitly and preserve caller compatibility |
| Durable action lifecycle | `internal/controlplane` ledger/repositories and `docs/architecture/production-action-ledger-persistence-contract.md` | Existing ledger is not demonstrated as the required invocation aggregate with atomic scoped idempotency + immutable intent + lifecycle transitions | Add dedicated invocation/action repository, transaction and state-transition contract |
| Replay/idempotency | `internal/runtime/gateway/replay_store.go` and readiness audit | Existing replay claim is invocation-ID scoped; current API idempotency is response replay, not side-effect ledger | Scoped (tenant, verified principal, idempotency key) + digest/version binding, conflict semantics, DB uniqueness |
| Execution intent | `RepositoryDecisionGateway.Execute` | Existing boundary persists execution intent before callback and checks policy/grant, but does not prove distributed atomic claim or remote dispatch recovery | New lifecycle coordinator must atomically claim + append intent and use stable dispatch attempt identity |
| UNKNOWN handling | runtime gateway ambiguous-execution tests; repository gateway callback errors | Ambiguous outcomes can be represented conservatively; external provider lookup/reconciliation not proven | Persist UNKNOWN and require verified evidence or governed operator resolution; prohibit blind retry |
| Evidence verifier | `ExecutionEvidenceVerifier`, `HTTPExecutionEvidenceVerifier`, runtime configuration | Verifier abstraction and HTTP client/configuration exist; real provider authority, invocation binding, and staging E2E evidence are not established | Define evidence schema/provenance, bind invocation/candidate/executor, test verifier independently |
| Workload identity | Production gateway ADR and readiness audit | Issuer/audience/subject/tenant, revocation, scoped identity at remote service boundary not shown end-to-end | Implement authenticated transport/middleware; derive identity server-side; enforce audience, environment and scope |
| Privilege boundaries | `ProductionRuntime.OpenProductionRuntime` and DB role/schema checks | Dedicated control-plane runtime role checks exist for that subsystem; action lifecycle least-privilege roles not proven | Define runtime, verifier, migrator roles for new store; integration-test denied DDL/privilege escalation |
| Transport API | No approved endpoint in current draft | Protocol endpoint names are illustrative only | Implement only after contract ratification and identity/deployment topology selection |
| Adapter client | CrewAI governance validation and hook coverage inventory | #900 model/runtime hook validation is not remote protocol proof; Flow/OpenAI Agents/LangGraph hook reach remains separate | Client is protocol-only; no local execution fallback; unsupported hook path is BLOCKED |
| Receipts | runtime observation/evidence and control-plane ledger contracts | Current source-level artifacts are not a signed, invocation-bound remote receipt contract | Versioned receipt schema, integrity/signing/key-custody decisions, redaction and access control |

## 2. Critical design constraints

1. **No decision-then-local-execute pattern.** Authorization response must not authorize adapter execution outside gateway-controlled dispatch.
2. **Do not refactor public APIs in place without caller tracing.** Add narrow service contracts and migrate composition roots incrementally.
3. **Do not reuse API idempotency or outbox as authoritative action ledger.** They solve different problems.
4. **Do not claim distributed safety from in-process locking or fake PostgreSQL tests.** Acceptance must use independent connections/processes and the selected real staging database.
5. **Identity binding must be server-derived.** Body-supplied principal, tenant, environment, grants or decision claims are not authoritative.
6. **UNKNOWN is sticky absent evidence.** Status queries and retries must not cause a second side effect; reconciliation derives outcome from verified evidence.
7. **No production implementation/deployment is authorized by this plan.**

## 3. Recommended implementation sequence

### Phase A — Protocol-specific contract completion (docs-only)
- Reconcile protocol ADR/wire draft with the ratified WP0-01..12 architecture baseline, existing ADR-001, Stage 2 separation, action-ledger persistence contract, and readiness audit.
- Close protocol-specific details: identity provider/audience and tenant mapping; canonical wire fields and payload refs; effect classification; state transition table; receipt integrity/key custody; approval semantics; evidence authorities and operator reconciliation.
- Freeze protocol/schema version and transition table before implementation.

**Exit:** protocol-specific contract review and threat-model closure for the implementation slice; operational gates remain separate.

### Phase B — Persistence proof (CI/ephemeral isolated PostgreSQL; synthetic actions only)
- Design invocation aggregate: immutable request binding, scoped idempotency binding, invocation state, dispatch attempts, append-only event chain, receipt/evidence references.
- Enforce database unique constraints for scoped idempotency and dispatch claims; transactionally create intent and initial event.
- Add repository contract tests using PostgreSQL, independent connections and processes; include rollback/fault injection, race and recovery.
- Verify least-privilege runtime/migrator/verifier roles and DDL denial for runtime; no external tool dispatch.
- Use CI ephemeral PostgreSQL or an explicitly isolated ephemeral test instance; synthetic-only data and outbound network deny-by-default. No staging connection, schema migration, role provisioning, or credentials in this work.

**Exit:** concurrency/restart/transaction/role matrix is PASS with exact commit/test/database evidence; otherwise BLOCKED. This exit is test evidence only and does not authorize staging access or deployment.

### Phase C — Lifecycle coordinator and guarded dispatch
- Compose one authoritative governance policy contract and final revalidation.
- Revalidate identity, tenant, candidate digest, policy/grant/approval/revocation/expiry, tool and adapter scope at the dispatch boundary.
- Persist intent before dispatch; use a stable dispatch attempt and explicit states; dispatch exclusively through guarded executor registry.
- Add fault injection at every boundary: before intent commit, after commit/before dispatch, during dispatch, after effect/before receipt, and response loss.
- Persist UNKNOWN conservatively; implement evidence-based reconciliation only after verifier contract is tested.

**Exit:** zero side effects on all deny/stale/mutation/replay/identity failures; exactly-one dispatch claim under concurrency; response-loss scenarios UNKNOWN; reconciliation evidence binding PASS.

### Phase D — Transport boundary
- Add authenticated workload middleware and versioned transport handlers for authorize/execute/status/reconcile only after contract and topology decisions.
- Validate payload sizes, schema, canonicalization, audience, environment and scopes; rate-limit; redact; protect invocation reads from cross-principal access.
- Ensure no endpoint accepts caller-selected terminal outcome or raw delegate instructions.

**Exit:** black-box service integration tests using real authentication and isolated PostgreSQL; unauthenticated/wrong audience/revoked/cross-tenant cases dispatch zero.

### Phase E — Python protocol client + adapter integration
- Implement client that calls protocol only; client may query status but cannot run local fallback.
- Contract tests shared across ReAct, Flow ToolAction, OpenAI Agents, LangGraph and native tool calling.
- Mark unavailable upstream hook paths BLOCKED; keep test harness independent from claims about upstream runtime support.

**Exit:** staging end-to-end evidence with pinned upstream versions, source commit, configuration and test digest.

### Phase F — Staging readiness review
- Deploy only to isolated NAEOS staging with explicit target verification and synthetic/no external side effects.
- Collect evidence bundle: exact source SHA, schema migration digest, DB target identity, role proof, test command/results, logs redaction scan, receipts and reconciliation proof.
- Independent security review and explicit staging acceptance.

**Exit:** signed/readable evidence package; production remains a separate approval decision.

## 4. P0 acceptance gates

| Gate | Required evidence | Current status |
|---|---|---|
| Contract/schema ratified | ADR, versioned schema, state transition matrix approved | **BLOCKED — proposed** |
| Verified workload identity | Service-boundary auth, issuer/audience/subject/tenant/scopes/revocation tests | **BLOCKED** |
| Exact candidate binding | Canonical digest/version tests incl. identity/target/adapter/context mutation | **BLOCKED** |
| Durable scoped idempotency | PostgreSQL unique constraint + multi-process same-key tests | **BLOCKED** |
| Intent-before-dispatch | Transaction + fault-injection proof, zero dispatch on persistence failure | **BLOCKED** |
| Final revalidation | Policy/grant/approval/revocation race tests at dispatch boundary | **PARTIAL — in-process primitives only** |
| Guarded executor only | Raw delegate bypass tests, dispatch counter zero for deny/stale/mismatch | **PARTIAL — existing guarded-runtime tests, no remote service proof** |
| UNKNOWN recovery | Crash/response-loss tests, no automatic duplicate side effect | **PARTIAL — simulation exists; provider reconciliation unproven** |
| Evidence reconciliation | Independent verifier validates invocation/digest/executor/provenance | **BLOCKED — verifier integration not proven for protocol** |
| Runtime privilege isolation | Real DB roles, runtime DDL denied, verifier/migrator least privilege | **BLOCKED for new action store** |
| Cross-principal read isolation | Invocation status/receipt cannot be read across tenant/principal scopes | **BLOCKED** |
| Staging E2E | Real staging gateway, isolated DB, pinned versions and evidence | **BLOCKED — not run** |

## 5. Proposed work packages

1. **WP0 Contract ratification:** finalize identity, canonicalization, scope, payload references, state machine, effect classes/retry, receipt and reconciliation decisions.
2. **WP1 Invocation storage:** schema + repository + PostgreSQL transaction/concurrency/privilege tests.
3. **WP2 Lifecycle coordinator:** authorize/intent/final revalidate/dispatch/observe/reconcile state machine and fault injection.
4. **WP3 Transport + identity:** authenticated handlers, authorization for invocation access, request limits, redaction.
5. **WP4 Python SDK:** typed protocol client, fail-closed behavior, status polling and no-local-fallback guarantee.
6. **WP5 Adapter coverage:** framework-specific hook reach + contract conformance + real staging test harness.
7. **WP6 Staging evidence & security review:** isolated deploy, evidence bundle, review and explicit gate.

## 6. Safe sequencing decision

Start with **WP0**, followed by **WP1 in an isolated PostgreSQL test environment using synthetic actions only**. Do not start external dispatch, deploy endpoints, change production credentials/roles, or run schema migrations against any production target. Implementation and staging rollout are separate approvals.
