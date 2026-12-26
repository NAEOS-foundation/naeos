# NAEOS Critical Boundary Audit — INV-04 Execution Surface and Bypass Inventory v0.1

**Audit ID:** NAEOS-CBA-INV04-001  
**Status:** Static source audit plus targeted containment changes; CI execution pending  
**Date:** 26 December 2026  
**Repository:** NAEOS-foundation/naeos  
**Baseline:** `main` at `a0f2bd0574569bebc8f1a6cc61133d0e135098f3`  
**Implementation branch:** `fix/inv04-plugin-execution-authorization`

## 1. Executive result

**INV-04 remains OPEN.** The repository has more than one execution-capable subsystem. The principal agent runtime path is `internal/runtime/gateway`, but plugin hosting and several API/CLI administrative surfaces can trigger side effects outside that gateway. They must not be described as governed by the same authorization, replay, observation, or evidence guarantees.

This change closes a specific high-risk subset: unauthenticated access to high-impact API execution routes when optional global API auth is disabled; undeclared plugin actions reaching plugin code through `Manager.Execute`; and the plugin-test command directly invoking `Plugin.Execute` outside the manager's capability check. Native Go `.so` plugins are now disabled by default and require explicit host opt-in.

This does not prove exhaustive whole-repository caller coverage, production deployment topology, or that all execution paths have been unified behind one authorization boundary.

## 2. Execution-surface inventory

| Surface | Observed composition | Boundary assessment |
|---|---|---|
| `naeos runtime exec` | Governance control plane → runtime gateway → sandbox; required decision revalidation | Required invocation ID; durable local SQLite replay by default, or explicitly configured shared database. Local mode is not a distributed idempotency guarantee. |
| `naeos agent request` | Adapter normalization → governance control plane → runtime gateway; required revalidation and replay protection | Required invocation ID through the gateway; durable local SQLite replay by default, or explicitly configured shared database. |
| `naeos runtime bridge` | Adapter → runtime gateway; filesystem observer; replay protection | Required invocation ID through the gateway; durable local SQLite replay by default, or explicitly configured shared database. Basic JSONL evidence and authenticated durable-ledger/receipt mode are distinct. |
| `naeos evidence log` | Governance control plane → runtime gateway → follow-on evidence-store append | Required invocation ID; durable local SQLite replay by default, or explicitly configured shared database. Evidence append occurs after gateway execution and is correlated by invocation ID. |
| `internal/pluginhost.Manager.Execute` | Plugin manager → plugin-specific capability boundary → plugin sandbox wrapper → plugin code | Separate plugin authorization model; not integrated with governance/control or runtime/gateway replay/evidence. |
| `POST /api/v1/plugins/execute` | API handler → `pluginhost.Manager.Execute` | Previously depended on optional global API auth; now explicitly requires authenticated RBAC even when global optional auth is disabled. |
| `/api/v1/cloud/*` | API handler → cloud plan/status/deploy/destroy | Cloud control surface; now requires authenticated RBAC independently of optional global auth. Deploy/destroy cause external infrastructure side effects. |
| `/api/v1/pipeline/*` | API handler → pipeline run/status | Pipeline job creation and state visibility; now require authenticated RBAC independently of optional global auth. |
| `/api/v1/mcp/*` | API handler → MCP server/tool handling | Tool-capable API surface; now requires authenticated RBAC independently of optional global auth. |
| `/api/v1/profiles/*` | API handler → profile registry mutation and remote registry subscription | Publish/sync mutate host registry; subscribe starts background remote fetches; now requires authenticated RBAC. Remote URL egress/SSRF controls remain separate work. |
| `/api/v1/ai/*` | API handler → configured LLM provider | Streaming AI endpoints can invoke external/billable providers; now require authenticated RBAC independently of optional global auth. |
| `POST /api/v1/artifacts` | API handler → artifact store and filesystem persistence | Writes host-managed artifact data to disk; route family now requires authenticated RBAC. |
| `POST /api/v1/schemas`, `DELETE /api/v1/schemas/*` | API handler → schema registry | Mutates host-managed schema state; route family now requires authenticated RBAC. |
| `POST /api/v1/tenants` | API handler → tenant workspace | Creates tenant state; tenant route family now requires authenticated RBAC. |
| `naeos plugin test` | CLI manager loads plugin and invokes its health action | Previously called `Plugin.Execute` directly; now calls `Manager.Execute` so host action declarations/capability grants are applied. |
| `pluginhost.Install` / native `.so` | Go `plugin.Open` loads native code in the NAEOS process | Native code is not OS-isolated by the plugin sandbox. Installation/loading is disabled by default; explicit `allow_native_plugins` host configuration or `--allow-native` is required. |
| Experiments | Several experiment mains construct `gateway.New` without production replay/revalidation profiles; direct-bypass scenarios intentionally write outside gateway | Experiments are not production composition roots. Do not use their output as production enforcement evidence. |
| Other administrative CLI | Cloud/Terraform, test runner, deploy, vulnerability/dependency tooling invoke external commands | These are operator/developer administrative tools, not automatically agent-authorized runtime actions. Their deployment credentials and operator controls require separate review. |

## 3. Findings and code changes

### INV04-A — protected API side-effect routes could run with optional global auth disabled

**Observed:** `handlerWithMiddleware` previously entered JWT/RBAC enforcement only when `Auth.Enabled` was true, except for the repository service route. This left multiple side-effect surfaces available without authentication in optional-auth mode: plugin actions, cloud operations, pipeline runs, MCP tools, profile publication/synchronization and remote subscriptions, external AI-provider calls, artifact filesystem writes, schema-registry mutations, and tenant creation.

**Change:** The middleware now classifies these protected route families and requires authentication plus the existing RBAC checks regardless of the optional global-auth switch. If the authorization manager is absent, the request fails closed with service unavailable. Read-only/compute-only spec parsing and validation routes are not included in this protected side-effect set.

**Regression test:** `TestHighImpactExecutionRoutesRequireAuthenticationWhenGlobalAuthIsDisabled` asserts unauthenticated requests to representative routes from each protected family return 401 before the handler can execute.

### INV04-B — plugin actions without host declarations or enabled state could execute

**Observed:** `Manager.Execute` previously applied capability authorization only when `GetInfo` found a plugin in the persisted config list. In-memory registered plugin metadata lived in a separate map and was not found by `GetInfo`. Also, missing action declarations were treated like an empty capability list, which allowed the action to continue. Lazy loading happened before the capability check, so plugin initialization could run before authorization. A further review found that an already-loaded plugin could still execute after its persisted `Enabled` flag was set to false because the loaded-plugin path did not re-check enabled state.

**Change:**
- `GetInfo` now resolves both persisted and in-memory host metadata.
- In-memory registrations are explicitly marked enabled at registration.
- Every execution requires the plugin to be enabled and the action to have an explicit host-defined `action_capabilities` entry. A declared empty list remains a capability-free action; an absent entry or disabled plugin is denied.
- Action declaration, enabled-state check, and capability authorization happen before lazy loading or plugin execution.
- Tests cover undeclared-action denial before lazy load, explicitly declared capability-free actions, and denial of an already-loaded plugin after disable.

### INV04-C — plugin test command bypassed manager authorization

**Observed:** `naeos plugin test` called the loaded plugin's `Execute("health", ...)` method directly.

**Change:** The health check now uses `Manager.Execute`; a denied/failed governed health action is reported as failure rather than a successful plugin test.

### INV04-E — runtime CLI execution paths had no replay boundary

**Observed:** `naeos runtime exec` and `naeos evidence log` constructed the execution gateway without replay protection. A repeated command could therefore reach the sandbox again even if the caller reused the same logical invocation.

**Change:**
- Both commands now require an explicit stable `--invocation-id`.
- Replay protection is enabled and the invocation ID is consumed before the sandbox side effect.
- A permission-restricted local SQLite replay store is used by default, surviving CLI process restarts on the same machine.
- The invocation ID is also persisted in agent-session action metadata and the tamper-evident evidence record, so the audit trail can be correlated to the replay claim.
- An explicitly named database connection may be supplied for shared/multi-replica replay protection. Its first use creates the `naeos_invocation_replay` table; this option must be configured and authorized by the operator.
- Replay-denied results now produce a non-zero CLI exit instead of silently returning success.

**Regression tests:** local replay claims survive store close/reopen; symlinked local DB paths are rejected; both commands require an invocation ID; replay-denied results fail the command.

### INV04-D — native plugin loading was described as sandboxed

**Observed:** Native Go `.so` plugins are loaded through `plugin.Open` and execute inside the host process. The plugin sandbox's timeout wrapper runs plugin code in a goroutine; it is not OS process isolation and cannot forcibly terminate arbitrary native code after timeout.

**Change:** Native plugin install/load is disabled by default. The explicit `allow_native_plugins` host setting or CLI `--allow-native` flag is required. Documentation now describes this as a trusted in-process exception, not a sandbox. WASM remains the recommended format for untrusted plugins.

## 4. Residual risks and non-closure

1. `pluginhost` remains a distinct authorization/runtime subsystem. Its capability grants are local host configuration, not NAEOS membership authority or governance policy decisions.
2. Plugin initialization and shutdown are host lifecycle operations, not runtime/gateway invocations. Native plugins remain arbitrary in-process code when explicitly enabled; no OS isolation claim is made.
3. WASM runtime isolation and host-import permissions require a separate threat-model and negative-test review before accepting arbitrary third-party WASM as safe.
4. All four direct CLI execution paths (`runtime exec`, `agent request`, `runtime bridge`, and `evidence log`) now use the durable local SQLite replay store by default, with an explicitly named database connection for shared/multi-replica protection. Invocation IDs are required by the gateway and replay claims survive process restarts on the same machine.
5. Runtime bridge evidence durability and replay durability remain independent dimensions.
6. Experiment mains are not production entrypoints and must remain labeled accordingly.
7. Administrative CLI commands and API routes beyond the explicitly gated set need a complete route/caller classification. No claim is made that every API side effect or command execution is covered by this bounded patch.
8. Production deployment configuration, route exposure, ingress authentication, RBAC role assignments, plugin directory permissions, WASM host imports, and operational audit retention are not verified by repository source changes.
9. Profile registry subscription accepts a caller-supplied remote registry URL. Authentication now gates the route, but outbound URL allowlisting, DNS/IP rebinding defenses, private-address blocking, and egress policy require separate SSRF review.

## 5. Required follow-up and acceptance

- Run current-head CI and focused tests for `./internal/pluginhost`, `./internal/api`, `./cmd/naeos`.
- Confirm all high-impact route tests pass and no handler is reached before auth/RBAC.
- Add an exhaustive inventory of all route handlers that invoke cloud, pipeline, plugin, MCP, process, or filesystem side effects; explicitly classify each as governed, admin-only, local-only, experiment-only, or disabled.
- Review plugin-host initialization, native trust, WASM runtime/host imports, plugin directory ownership, and plugin config write access.
- Decide which runtime CLI entrypoints are supported for production; require explicit replay/evidence profiles and reject silent in-memory fallback where shared protection is required.
- Verify exact deployment composition and ingress policy before claiming production closure.

**Disposition:** Partial containment implemented in this branch. **INV-04 remains OPEN / NO-GO for production claims** until the residual inventory, focused tests, current-head CI, and deployment evidence are complete.
