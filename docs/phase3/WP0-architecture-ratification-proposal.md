# Phase 3 WP0 — Architecture Ratification Packet (Draft Proposal)

**Status: DRAFT — NOT RATIFIED.** This packet is for review and decision capture only. It authorizes no code/runtime behavior, schema or database changes, provisioning, credential use, deployment, endpoint activation, provider/tool dispatch, or production activity.

**Scope:** Phase 3 staging-only durable action ledger, aligned with implementation plan PR #903 and readiness audit PR #902.

## 1. Decision record

Every item below is a proposal. Accept, amend, or reject each decision before implementation. Recommendations are not approved by this document.

| ID | Decision to ratify | Proposed baseline | Required rationale / alternatives |
|---|---|---|---|
| WP0-01 | Canonical intent digest | Versioned canonicalization (intent-canon-v1); digest immutable typed intent fields: tenant ID, verified principal issuer+subject, action/tool identifier, target/resource, normalized arguments, requested constraints, and schema version. Exclude credentials, transient transport fields, approval tokens, and mutable metadata. SHA-256 over canonical bytes. | Consider RFC 8785 JSON Canonicalization Scheme or deterministic schema-specific encoding. Avoid implicit Go map/string formatting; reject unsupported values and ambiguous numeric forms. |
| WP0-02 | Idempotency scope | Unique key on tenant_id, principal_issuer, principal_subject, idempotency_key; persist canonical digest and version. Same scope/key + same digest returns existing intent; different digest is typed conflict, never overwrite. | Tenant/principal derived from trusted auth context, not request payload. Ratify retention and key entropy. |
| WP0-03 | Identity and tenant trust | Authenticated principal from verified identity context; canonical principal = issuer (iss) + subject (sub). Tenant membership/tenant ID from trusted server-side membership resolution. No tenant/principal fields accepted as authority from tool arguments. | Define issuer allowlist, token verification, tenant membership freshness, and service identities. |
| WP0-04 | Policy decision binding | Reference a durable, verifiable decision record; bind to tenant, principal, action, resource/target, exact intent digest/version, policy version, approval/grant reference (if applicable), and expiry. Revalidate immediately before dispatch at the last controllable boundary. | Lookup/validation failure, stale/revoked decision, mismatch, or indeterminate state => fail closed, no dispatch. Ledger is not policy authority. |
| WP0-05 | Lifecycle contract | Retain prototype states: PROPOSED, AUTHORIZED, DISPATCHING, SUCCEEDED, FAILED, DENIED, UNKNOWN, RECONCILING. Legal transitions explicit, append-only events; terminal outcomes immutable. UNKNOWN must enter reconciliation, never direct retry/dispatch. | Ratify transitions and whether AUTHORIZED is a decision snapshot or authorization pointer; avoid claiming atomicity across DB and external side effects. |
| WP0-06 | Dispatch ownership | Dedicated coordinator owns lifecycle orchestration; existing guarded runtime gateway remains sole policy enforcement/authorization boundary and tool invocation path. Ledger coordinator must not bypass guarded registry/grants. | Synthetic adapter only in first integration milestone. No real provider/external dispatch in initial persistence and concurrency tests. |
| WP0-07 | Dispatch attempt / crash semantics | Append durable dispatch-attempt record before invoking adapter; no DB transaction held across tool body/network. Once call may have occurred, timeout/crash/response loss is UNKNOWN; suppress retries until reconciliation proves safe. | DB+external side effect is not a distributed atomic transaction. Define pre-call marker and conservative uncertainty boundary. |
| WP0-08 | Reconciliation authority | Separate reconciliation operation; caller authorization and adapter-defined authoritative evidence. Evidence binds action ID, attempt ID, tenant/principal, digest, adapter/provider identity, observed outcome, evidence timestamp/nonce where available, and evidence digest/signature. Append evidence and transition; never edit prior events. | Provider status API/webhook/receipt may be authoritative only after adapter review. Operator override distinct, explicitly authorized, audited, and not represented as provider-authoritative. Inconclusive/tampered evidence remains UNKNOWN. |
| WP0-09 | DB role matrix | Migration role: schema DDL only, separately provisioned. Runtime role: minimum DML, no DDL, policy/grant administration, or event-history rewrite. Reconciliation role: narrow append/read privileges; no policy administration. CI test roles separate. | Test actual privileges against staging schema using real PostgreSQL; no credential/role creation in this draft. Consider stored procedures or append-only enforcement for event writes. |
| WP0-10 | Retention / archival | Proposed initial default: 90 days online for detailed events/evidence metadata, then controlled archive; minimal idempotency tombstone/digest for separately ratified window (suggest 365 days). Secrets/raw credentials never stored. | Legal, customer, regulatory, operational needs may require different windows. Define deletion, archive integrity, encryption, access logging, backup retention. These numbers are discussion proposals, not policy. |
| WP0-11 | Staging topology | Dedicated isolated staging Supabase/PostgreSQL project/schema and credentials, never production. Separate migration/runtime roles; secret-free synthetic adapter; outbound network denied by default. Ephemeral isolated PostgreSQL for CI multi-process/concurrency tests. | Verify project identity, DB target, role grants, network policy, credentials before staging action. Deployment requires separate explicit approval after WP0-WP5 evidence. |
| WP0-12 | Evidence / audit envelope | Append-only event envelope: event ID, action ID, tenant scope, event type, prior/current state, actor/service principal, timestamp, schema/version, intent/decision refs, attempt ID, evidence reference/digest, correlation ID, integrity metadata. | Avoid raw args/secrets in events/logs; digest alone is not proof of authorization. Specify tamper-evident chain/anchor only after threat model. |

## 2. Proposed lifecycle and transition graph

| From | To | Gate / condition |
|---|---|---|
| PROPOSED | AUTHORIZED | Verified decision bound to exact intent; durable authorization reference recorded |
| PROPOSED | DENIED | Policy denial or invalid authorization request |
| AUTHORIZED | DISPATCHING | Final revalidation and durable attempt marker before adapter call |
| AUTHORIZED | DENIED | Revocation, stale decision, binding mismatch, or fail-closed pre-dispatch rejection |
| DISPATCHING | SUCCEEDED | Definite success receipt/result under adapter contract |
| DISPATCHING | FAILED | Definite failure, not ambiguous |
| DISPATCHING | UNKNOWN | Timeout, crash, response loss, or uncertain outcome |
| UNKNOWN | RECONCILING | Authorized reconciliation attempt begins |
| RECONCILING | UNKNOWN | Evidence absent, inconclusive, invalid, or non-authoritative |
| RECONCILING | SUCCEEDED | Authoritative success evidence validated |
| RECONCILING | FAILED | Authoritative failure evidence validated |

Terminal states (SUCCEEDED, FAILED, DENIED) are immutable. This graph is a draft and may need amendments to represent pre-dispatch failures separately from dispatch-attempt outcomes.

## 3. Security boundaries and required threat cases

- Spoofed/unverified issuer or subject, tenant substitution, cross-tenant lookup, membership revocation.
- Same idempotency scope/key with same digest; same key with different digest; key collision/low entropy.
- Digest-version mismatch, unsupported canonicalization, omitted target/action fields, secret leakage, canonicalization ambiguity.
- Decision reference tampering, expiry, revocation, policy-version drift, mismatched action/target/digest/tenant/principal.
- DB failure before durable intent, before attempt marker, after marker but before dispatch, during dispatch, after side effect but before receipt persistence.
- Concurrent claims/transitions across independent processes/connections; no in-process mutex as concurrency proof.
- Event update/delete/rewrites by runtime role; tenant-scoped read/write bypass; migration/runtime role confusion.
- Reconciliation replay, forged evidence, wrong attempt/action/digest, stale or non-authoritative evidence, operator override misuse.
- Logs/metrics/traces leaking secrets or raw sensitive arguments.

## 4. WP0 approval checklist

- [ ] WP0-01 canonical digest fields and canonicalization/version accepted
- [ ] WP0-02 idempotency scope and conflict semantics accepted
- [ ] WP0-03 trusted identity/tenant derivation accepted
- [ ] WP0-04 decision binding and revalidation contract accepted
- [ ] WP0-05 lifecycle graph and terminal-state semantics accepted
- [ ] WP0-06 dispatch ownership and guarded gateway boundary accepted
- [ ] WP0-07 dispatch uncertainty/crash semantics accepted
- [ ] WP0-08 reconciliation authority/evidence contract accepted
- [ ] WP0-09 DB role matrix accepted
- [ ] WP0-10 retention/archive windows accepted by legal/security/operations stakeholders
- [ ] WP0-11 staging topology, isolation, outbound restrictions accepted
- [ ] WP0-12 event/audit envelope and integrity requirements accepted
- [ ] Threat model and reviewers identified; ADR amendment recorded

## 5. Hard stop / scope guard

Until WP0 is explicitly ratified, only documentation review and non-persistent, side-effect-free prototypes/tests may proceed. Do not create schemas/tables/roles, provision infrastructure, connect to staging databases, deploy, activate endpoints, run provider actions, or modify production. WP0 ratification itself does not authorize WP2 storage work, staging deployment, or external dispatch; those require their own acceptance gates and explicit approvals.

## 6. Suggested review record

For each WP0 decision, record APPROVE / AMEND / REJECT, rationale, reviewer, and date. An approval must be explicit; silence, PR merge, CI success, or prototype tests are not ratification.


## 7. Review clarifications (proposal; not ratified)

- `AUTHORIZED -> DENIED` is intended only for a **pre-dispatch** rejection (for example, revalidation finds revocation, expiry, or binding mismatch). Record the precise rejection reason/event. Once a durable dispatch attempt exists, do not reinterpret the outcome as `DENIED`; uncertain outcomes are `UNKNOWN` and resolved only through reconciliation.
- `DISPATCHING -> FAILED` is permitted only when the adapter contract establishes a definite failure and that the external action did not succeed. If success/failure cannot be established, use `UNKNOWN`.
- Reconciliation evidence authority is adapter-specific and must be reviewed before any real adapter is introduced. Evidence validation must bind to the action, dispatch attempt, tenant/principal scope, immutable intent digest, and adapter/provider. Operator resolution is a separate, explicitly authorized and audited decision; it is not provider-authoritative evidence and must not erase the prior `UNKNOWN` history.
- The 90-day online / 365-day tombstone suggestions are placeholders for stakeholder discussion only. Do not implement retention defaults until legal, security, and operations ratify actual windows.

## 8. Ratification record — 2026-11-30

**Status: RATIFIED BY THE PROJECT OWNER FOR THE BASELINE DESIGN.** On 2026-11-30, the project owner explicitly approved all twelve WP0 baseline decisions (WP0-01 through WP0-12) as presented in this proposal. This approval is recorded from the explicit confirmation in the project conversation; it is not inferred from PR merge, CI, or silence.

Approved baseline:

- WP0-01: Versioned canonical intent digest, typed immutable fields, SHA-256 over deterministic canonical bytes.
- WP0-02: Idempotency scope is tenant + verified issuer + subject + key; same digest replays existing intent, different digest conflicts.
- WP0-03: Trusted verified identity and server-side tenant membership derivation.
- WP0-04: Durable policy decision binding to exact intent and revalidation at final dispatch boundary.
- WP0-05: Explicit lifecycle and fail-closed UNKNOWN/reconciliation semantics; terminal outcomes immutable.
- WP0-06: Coordinator orchestration only through guarded runtime gateway.
- WP0-07: Durable attempt marker before adapter invocation; ambiguous result becomes UNKNOWN and suppresses retry pending reconciliation.
- WP0-08: Adapter-reviewed authoritative evidence for reconciliation; operator decisions separately authorized and audited.
- WP0-09: Separate least-privilege migration/runtime/reconciliation database roles.
- WP0-10: 90-day online detailed-event baseline and 365-day minimal idempotency tombstone baseline are approved as design targets only. Legal/security/operations review must validate retention, archive, deletion, and backup policy before implementation or enforcement.
- WP0-11: Dedicated isolated staging PostgreSQL/Supabase topology; synthetic-only first integration, outbound deny-by-default; verify environment identity and isolation before any staging connection. CI uses ephemeral isolated PostgreSQL.
- WP0-12: Append-only audit envelope with event identity, action/tenant scope, sequence/state, actor, timestamps, schema/version, references, correlation and integrity metadata. Integrity claims require the threat model and mechanism to be verified.

### Ratification scope and limits

This ratifies the **architecture baseline**, not operational authorization. It does not authorize creating or altering database schemas/roles, provisioning infrastructure, using credentials, connecting to staging, deploying, activating endpoints, sending external/provider/tool actions, or any production activity. WP2 persistence, staging deployment, and external dispatch remain separate gates requiring their scoped acceptance and authorization. WP0-10 retention values are design targets pending stakeholder validation, and WP0-11 requires staging target/credential/topology verification before access.

**Ratified:** 2026-11-30, by explicit project-owner confirmation in conversation. Implementation must follow the baseline and the Phase 3 acceptance gates; deviations require an ADR amendment and explicit approval.
