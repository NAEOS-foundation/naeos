# NAEOS Operational Readiness Register

- Revision: 2026-12-27
- Status: baseline register; production NO-GO
- Authority: implementation evidence and ratified decisions only

## Gate states

Use only these states:

- `PASS`: required evidence exists for the exact target commit and environment.
- `FAIL`: evidence proves a required control is not satisfied.
- `UNKNOWN`: evidence is missing, stale, or not independently attributable.
- `NOT_APPLICABLE`: the gate is explicitly outside the target deployment scope with rationale.

Never treat `UNKNOWN` as `PASS`.

## Current gate register

| Gate | Current state | Evidence required to close |
|---|---|---|
| F-01 trusted identity | FAIL / BLOCKED | Ratified issuer, audience, JWKS, algorithms, principal semantics and active profile; exact-head tests |
| Grant provisioning/backfill | UNKNOWN / BLOCKED | Approved mapping design, source inventory, collision report, dry-run evidence, separate migration approval |
| R-01/R-02 contract | UNKNOWN / BLOCKED | Explicit ratification of SQL and output contract |
| R-03/R-04 snapshot | UNKNOWN / BLOCKED | Isolated snapshot approval, access controls, immutable evidence, explicit execution approval |
| F-09 reconciliation | FAIL / BLOCKED | Persisted operator authority, distinct approver, action-bound approval, durable decisions, atomic consume/event, negative and concurrency tests |
| INV-04 execution surfaces | FAIL / BLOCKED | Complete caller/route inventory, plugin/WASM/egress controls, replay evidence, ingress and deployment boundary proof |
| Runtime database role | UNKNOWN | Exact-environment proof of dedicated LOGIN role, membership and least privilege |
| Ledger integrity | UNKNOWN | Startup verification plus periodic verified ledger evidence |
| Backup/restore | UNKNOWN | Backup provenance, restore drill, integrity check, RPO/RTO and owner |
| Observability/alerting | UNKNOWN | Environment-backed metrics/logs/traces, alert delivery test and runbook |
| Incident/rollback | UNKNOWN | Named on-call owner, escalation path, deployment receipt and tested recovery procedure |
| Production cutover | FAIL / BLOCKED | All required gates PASS and explicit production authorization |

## Evidence rules

1. Evidence must identify the exact commit SHA and environment.
2. CI results apply only to the SHA actually tested.
3. A PR marked Draft/Open is not a release artifact or deployment receipt.
4. A local or staging success cannot satisfy a production-only gate.
5. A document describing a control is not evidence that the control is deployed.
6. Missing external evidence stays UNKNOWN.
7. Any new security finding reopens the relevant gate until assessed.

## Current branch/PR context

- PR #1007: profiled identity implementation, Draft/Open; embedded trusted profile registry intentionally empty.
- PR #1012: INV-04 containment work, Draft/Open; residual execution surfaces remain.
- PR #1013: F-09A audit/contract documentation, Draft/Open; no F-09 implementation or route activation.
- This register and the accompanying operations runbook are documentation artifacts only; they do not authorize production changes.

## Decision

**Production remains NO-GO.** Do not change this decision based only on CI success, local smoke tests, or completion of documentation.
