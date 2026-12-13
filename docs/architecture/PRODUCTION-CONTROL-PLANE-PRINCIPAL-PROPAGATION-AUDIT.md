# Production Control Plane Principal Propagation Audit

**Status:** Static source audit — findings confirmed in reviewed code; no runtime identity provider or shared database was contacted.
**Baseline:** source audit at `main` commit `52618329eb1d7ee0efe75d26f89456945c04d2a4`; `main` subsequently advanced to `b47ffab098296dfd753e1d7ec99824ef32cddd0f` through the unrelated WP1-B reducer reliability change.
**Scope:** JWT claims, production decision/reconciliation handlers, repository authorization gateway, and route authorization tests.

## 1. Executive result

The production Control Plane has a real JWKS-backed decision endpoint and repository-backed authorization. However, the identity contract is not fully enforced at the HTTP boundary. Three material gaps remain:

1. The JWKS validator overwrites the returned `JWTClaims.Sub` with `client_id` whenever it is present, while retaining `ClientID` separately. This collapses machine-client identity and human subject identity into one field.
2. `POST /api/control-plane/decision` verifies JWT signature/issuer/audience/time and binds the selected identity to `agent_id`, but does not enforce a route-specific decision scope.
3. The runtime treats the verified token identity string as the agent ID directly. No persisted issuer-qualified principal-to-agent binding repository is wired into `ProductionRuntime`.

These are source-level findings. They do not prove a live token can exploit a deployment; deployed issuer/audience configuration and real token profiles were not inspected.

## 2. Source evidence

### 2.1 JWT claim model

`internal/api/jwt.go` defines distinct `Sub`, `ClientID`, `Scope`, and `Scopes` fields.

`internal/api/jwks.go` parses `iss`, `sub`, `client_id`, `aud`, `scope`, and `scopes`, validates signature, configured issuer/audience, expiry, not-before and issued-at bounds. But after validation it selects:

- `client_id` when non-empty;
- otherwise `sub`;

and assigns that selected value to `JWTClaims.Sub`. `JWTClaims.ClientID` is also populated.

This contradicts the principal contract in `docs/control-plane/production-api-identity-contract.md`, which requires `iss`, `sub`, and `client_id` to remain distinct and prohibits overwriting `sub`.

**Required correction:** preserve the actual JWT `sub` in `JWTClaims.Sub`; preserve `client_id` in `JWTClaims.ClientID`; add explicit trusted token-profile selection for whether the endpoint is acting as a human subject or machine client. Never infer principal kind merely from the presence of `client_id`.

### 2.2 Decision route scope

`internal/controlplane/production_auth.go` validates the bearer token and calls `r.identity.Validate`. It then binds `claims.Sub` to request `AgentID` and `Action.AgentID`, strips caller-supplied grant/policy/context and calls `RepositoryDecisionGateway.Authorize`.

The helper `hasReconciliationScope` exists and is enforced on the reconciliation route. The decision handler does not call an equivalent scope check.

`internal/api/jwks.go` returns the validated `scope` and `scopes` values, but validation of claim syntax is not authorization for a route. Existing handler tests use a claims object without scope and expect decision authorization to succeed, confirming the current test suite does not enforce a route-specific decision scope.

**Required correction:** define and enforce an explicit decision-write scope (the existing identity contract proposes `naeos:control-plane:decision:write`) before invoking the repository gateway. Add tests for missing, malformed, wrong and valid scope. Preserve the distinct 401 (invalid token) and 403 (valid token lacking authority) semantics.

### 2.3 Principal-to-agent binding

The decision handler assigns the selected JWT identity directly to `authorization.AgentID` and `authorization.Action.AgentID`. `RepositoryDecisionGateway.Authorize` resolves policy and grant using that agent ID. There is no issuer-qualified principal binding lookup in the reviewed production runtime.

A verified token establishes that the configured issuer signed claims for a subject/client. It does not, by itself, prove that this identity is entitled to act as a particular NAEOS agent.

**Required correction:** resolve a typed principal keyed by at least `(issuer, principal_kind, principal_id)` through an explicit enabled binding to the permitted agent and scope. Reject missing, disabled, ambiguous, or mismatched bindings. Do not use user-editable metadata or caller-supplied agent IDs as authority.

### 2.4 Reconciliation identity is stronger but still depends on scope semantics

The reconciliation handler requires `naeos:execution:reconcile` and passes the validated `claims.Sub` as `reconcilerID`. The repository contract correctly states that this ID is attribution, not authentication evidence. However, because JWKS validation currently maps `client_id` into `Sub`, the reconciler identity can be a machine client rather than the actual subject. The accepted actor type and operator eligibility must be explicit.

### 2.5 Execution boundary

`RepositoryDecisionGateway.Execute` revalidates canonical decision, active policy and grant, then calls `ClaimExecution` to atomically persist approval consumption and `EXECUTION_STARTED` before invoking the side effect. It records ambiguous callback outcomes as UNKNOWN and instructs callers to reconcile rather than retry.

The production HTTP handler currently registers decision and reconciliation routes, not a corresponding protected remote tool-execution route. The decision endpoint must not be represented as proof that an external CrewAI/Python tool side effect is gated at execution time.

## 3. Required test matrix

| Area | Negative cases | Positive case |
|---|---|---|
| JWT principal preservation | token with both `sub` and `client_id` must not overwrite either claim | exact issuer-qualified subject and client fields returned |
| Principal kind | ambiguous or unsupported token profile | configured human or machine profile explicitly selected |
| Decision scope | absent, wrong, malformed scope | exact `naeos:control-plane:decision:write` scope |
| Agent binding | missing, disabled, ambiguous, cross-agent, wrong issuer binding | enabled issuer/principal-kind/principal-ID binding resolves expected agent |
| Reconciliation | missing scope; wrong actor class; disabled operator binding | authorized operator identity with reconcile scope |
| Execution | decision-only token cannot invoke side effect route; stale/replayed decision denied | authorized request passes durable claim before callback |

Tests must assert that rejected requests do not call repository mutation or execution callbacks. A test path that cannot be exercised is BLOCKED, not PASS.

## 4. Recommended implementation order

1. Fix claim preservation and add unit tests in `internal/api/jwks.go` / `jwks_test.go`.
2. Define a typed verified-principal/token-profile model preserving issuer, subject, client ID, audience, scopes and principal kind.
3. Add a principal-to-agent resolver interface and explicit fail-closed production dependency; do not invent an in-memory production fallback.
4. Enforce decision scope before gateway invocation and test it.
5. Define reconciliation actor type/eligibility separately from a generic service client scope.
6. Design and test a protected execution API only after the remote execution contract defines idempotency, intent, tool identity, policy revalidation, UNKNOWN and authoritative reconciliation.
7. Only then design DB mutation functions and privilege reduction. Keep all tests on disposable PostgreSQL.

## 5. Disposition

- JWKS cryptographic validation and issuer/audience checks: **PRESENT IN SOURCE**.
- Distinct `sub` / `client_id` preservation: **FAIL — current mapping collapses them**.
- Decision route scope enforcement: **FAIL — no check in handler**.
- Principal-to-agent persisted binding: **BLOCKED / NOT WIRED in the audited baseline**.
- Reconciliation scope check: **PRESENT; actor-class mapping still needs definition**.
- Production remote tool-execution route: **NOT REGISTERED**.
- Live issuer/JWKS/token configuration audit: **NOT RUN**.
- Shared staging/production changes: **NOT PERFORMED; NOT AUTHORIZED**.

This is a static source audit only. No tokens, secrets, live JWKS endpoints, databases, deployments or external side effects were accessed.
