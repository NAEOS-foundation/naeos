# NAEOS Critical Boundary Audit — Runtime Entry Points v0.1

**Audit ID:** NAEOS-CBA-RUNTIME-001  
**Status:** Static source and test-path audit; no runtime changes  
**Date:** 2026-12-20  
**Repository:** NAEOS-foundation/naeos  
**Baseline:** main at inspection time

## 1. Executive result

**F-03 is confirmed and refined: runtime entrypoints do not share one uniform replay or evidence-durability guarantee.**

The gateway defaults to an in-memory invocation store, but replay protection is disabled unless an entrypoint enables it. The agent request and runtime bridge commands enable replay protection; both use the in-memory store by default and support an optional named durable replay database. The runtime exec and evidence log commands enable required decision revalidation but do not enable replay protection.

The bridge has the strongest observed evidence path, but its authenticated durable ledger/receipt workflow is opt-in through a complete set of evidence flags. A bridge run without durable evidence flags uses a simpler JSONL append path. A replay database is separately optional; durable evidence mode does not itself establish durable replay storage.

## 2. Entry-point matrix

| Entry point | Revalidation | Replay protection | Replay persistence | Observer | Evidence persistence |
|---|---|---|---|---|---|
| naeos runtime exec | Required | Not enabled in composition | None configured | No first-class observer configured | Result optionally written to agent session after gateway call; this is not a durable invocation ledger |
| naeos agent request | Required | Enabled | In-memory by default; optional --replay-db | No first-class observer configured in command composition | Optional agent-session persistence after gateway call |
| naeos runtime bridge | Required | Enabled | In-memory by default; optional --replay-db | Filesystem observer, scoped to filesystem writes | JSONL evidence append; optional authenticated durable event ledger and signed completion receipt when all durable evidence flags are supplied |
| naeos evidence log | Required | Not enabled in composition | None configured | No first-class observer configured | Follow-on evidence-store append and JSON file write; not the bridge's signed durable-ledger workflow |

This matrix describes the inspected command composition, not every possible deployment or caller of the underlying packages.

## 3. Source evidence and details

### 3.1 Gateway defaults

internal/runtime/gateway/gateway.go initializes an in-memory invocation store in New, but leaves replayProtection false unless WithReplayProtection(true) is applied. Therefore an in-memory store being present does not mean replay protection is active.

### 3.2 Runtime exec

cmd/naeos/runtime_cmd.go constructs:
- control.New(reg);
- a default sandbox;
- gateway.New(..., gateway.WithRequiredRevalidation(true)).

It does not apply WithReplayProtection or configure an invocation store. --session-id optionally persists the result after gw.Authorize; the session write is not an atomic pre-execution invocation claim and does not provide replay protection.

### 3.3 Agent request

cmd/naeos/agent_request_cmd.go applies:
- WithReplayProtection(true);
- WithInvocationStore(replayStore);
- WithRequiredRevalidation(true).

loadReplayStore("") returns an in-memory invocation store. A configured --replay-db resolves a named database connection and constructs a database-backed invocation store. The command's own long description correctly warns that the default is process-local and that durable/shared protection requires the database option.

The test TestLoadReplayStoreUsesConfiguredDurableDatabase verifies that a claimed invocation remains consumed after recreating the store through the same persisted database connection. This is test-source evidence; it was not executed in this audit.

### 3.4 Runtime bridge

cmd/naeos/runtime_bridge_cmd.go applies replay protection and required revalidation through newRuntimeBridgeGateway. If no replay store is supplied, that helper creates an in-memory store. The command exposes optional --replay-db.

The filesystem observer independently reads back filesystem writes and records an artifact digest. It explicitly reports unsupported tools/actions as unavailable, and the adapter policy is restricted to filesystem/write.

Evidence modes:
- Basic mode appends runtime evidence JSONL without the full authenticated durable-ledger/receipt workflow.
- Durable mode is activated when any durable evidence parameter is present, and then requires the complete evidence configuration: evidence file, ledger, receipt, run ID, signing key, trusted public key, issuer and key ID.
- Durable mode verifies existing ledger/evidence on startup, appends evidence and ledger events, seals the ledger, and writes a signed completion receipt.
- The replay database remains a separate option. Durable evidence mode does not imply that the invocation store is durable.

Relevant tests in cmd/naeos/runtime_bridge_cmd_test.go cover replay denial before a second filesystem write, unsupported tool denial, observation identity/digest binding, evidence persistence failure after side effect, and durable receipt/evidence behaviors. Test presence is not execution evidence.

### 3.5 Evidence log

cmd/naeos/evidence_cmd.go constructs a gateway with required revalidation but does not enable replay protection. It appends an evidence record after gw.Authorize returns and persists the full store with os.WriteFile. This is a different lifecycle from the bridge's append-only runtime ledger, signed receipt and restart reconciliation.

## 4. Risks and constraints

1. **Replay guarantee is deployment/configuration dependent.** An enabled in-memory replay store is process-local and cannot establish shared multi-replica protection.
2. **Revalidation is not replay protection.** A fresh policy check does not prevent the same invocation identity from being executed again.
3. **Post-execution persistence is not pre-execution reservation.** Agent session/evidence writes that happen after the gateway call cannot by themselves prevent duplicate side effects.
4. **Evidence durability is not uniform.** The bridge's authenticated durable mode has stronger integrity and recovery checks than its basic JSONL mode or the evidence-log store.
5. **Observer scope is narrow.** The bridge observer verifies filesystem writes only. It does not independently verify arbitrary shell, network, provider or database effects.
6. **UNKNOWN remains a distinct outcome.** Evidence persistence failure after a side effect cannot be interpreted as proof that the side effect did not happen; blind retry is unsafe without reconciliation.

## 5. Minimal remediation and acceptance

### Immediate documentation and product boundary

- Document supported entrypoint guarantees in CLI help and release documentation.
- Label process-local replay as local/single-process only.
- Do not describe runtime exec or evidence log as replay protected.
- Do not describe basic bridge JSONL as equivalent to authenticated durable evidence mode.
- State explicitly that durable replay and durable evidence are independent configuration dimensions.

### Engineering acceptance

1. Decide which entrypoints are supported for the first governed release.
2. For each supported entrypoint, require replay protection and define whether a shared durable store is mandatory.
3. Add command-level tests asserting that production/golden-path configurations cannot silently fall back from durable to in-memory replay.
4. Add negative tests for missing invocation ID, duplicate invocation, concurrent claims, process restart and multi-process/multi-replica behavior where supported.
5. Define pre-execution reservation, post-execution observation, durable evidence append and UNKNOWN reconciliation as distinct lifecycle steps.
6. Test persistence failure after a successful side effect and prove the recovery path does not repeat the side effect.
7. Keep observer claims limited to effects the observer actually inspects.
8. Require current-head CI and attach test logs/results before closing F-03.

## 6. Change boundary

No runtime code, database schema, replay configuration, evidence keys, files, deployment or production state were modified. No tests or CI workflows were executed in this audit. This is static source/test-path evidence only.

## 7. Acceptance decision

**F-03 remains OPEN (P0).** Close only when supported entrypoints have explicit and enforced replay/evidence profiles, bypass and failure tests pass, and current-head CI evidence is available.
