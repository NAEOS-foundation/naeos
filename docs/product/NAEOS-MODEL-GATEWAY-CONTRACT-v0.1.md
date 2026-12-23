<!-- Copyright 2026 NAEOS contributors -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# NAEOS Model Gateway Contract v0.1

**Document ID:** NAEOS-ARCH-MODEL-GATEWAY-001  
**Status:** PROPOSAL — experimental contract; not approved for production use  
**Scope:** Provider-neutral model inference boundary for NAEOS Core and isolated model experiments  
**Initial provider adapter:** Kenari OpenAI-compatible API  
**Related:** NAEOS Core Feature Registry v0.1; Kenari Model Lab v1; NAEOS policy, authorization, runtime, observation, and evidence boundaries

## 1. Purpose

Define one provider-neutral contract between NAEOS-controlled callers and external model providers. The contract standardizes request validation, explicit model selection, provider isolation, bounded execution, response handling, and evidence metadata.

The Model Gateway is an inference transport and normalization boundary. It is not a policy engine, identity authority, tool executor, agent runtime, or source of authorization.

## 2. Non-negotiable authority boundary

The required control sequence is:

`Agent Intent → Policy Evaluation → Authorization → Runtime Execution → Model Gateway → Provider`

The result returns through:

`Provider → Output Validation → Observation → Evidence`

- The caller must present a trusted, action-bound authorization decision before the gateway performs a billable or externally visible provider request.
- The final controllable boundary must revalidate the decision's subject, tenant, intent digest, provider, model, data classification, budget, policy version, expiry, and applicable constraints.
- The model and provider response are untrusted data. Neither may grant authority, modify policy, select tools, access credentials, or trigger side effects.
- The gateway must not expose GitHub, database, filesystem, shell, deployment, or arbitrary tool capabilities to a model.
- Missing, expired, unverifiable, mismatched, or unsupported authorization and contract versions fail closed.

## 3. Contract objects

### 3.1 InferenceRequest

Required fields:

| Field | Requirement |
|---|---|
| `request_id` | Unique caller-generated identifier for correlation; not itself proof of authorization or idempotency. |
| `contract_version` | Exact supported gateway contract version. |
| `provider_id` | Explicit registered provider identifier; no caller-supplied arbitrary endpoint. |
| `model_id` | Explicit model identifier resolved against an approved provider catalog. No implicit default model. |
| `messages` | Typed, bounded input messages with supported roles and content types. |
| `max_output_tokens` | Required positive integer bounded by gateway and provider limits. |
| `timeout_ms` | Required positive timeout bounded by gateway policy. |
| `authorization_ref` | Opaque reference to a separately verified authorization decision. |
| `intent_digest` | Versioned digest binding the request to the authorized intent and canonicalization profile. |
| `data_classification` | Explicit classification used by policy to determine whether provider disclosure is permitted. |
| `budget_ref` | Reference to an approved budget or quota reservation when cost may be incurred. |

Optional fields may include a bounded temperature, response format, and provider-supported capability hints. Unsupported options must be rejected, not silently ignored.

### 3.2 InferenceResponse

The gateway returns a normalized response containing:

- `request_id`, `contract_version`, `provider_id`, and `model_id`;
- normalized output content and finish reason;
- provider request identifier when available;
- usage accounting when supplied by the provider;
- start/end timestamps and elapsed duration;
- a structured status and typed error category;
- evidence metadata linking the response to the authorization reference and intent digest.

Provider-specific raw payloads are not part of the stable public contract. They may be retained only under a separately approved, access-controlled research process.

### 3.3 ProviderAdapter

Each adapter must implement a narrow interface equivalent to:

- `Capabilities()` — report supported capabilities and adapter contract version;
- `ValidateRequest(request)` — reject unsupported or out-of-bounds requests before network access;
- `Infer(request, context)` — perform one bounded provider request using the provider credential held by the adapter boundary;
- `Normalize(response)` — produce the provider-neutral response and usage/error representation.

Adapters must not implement policy decisions, authorization, tool execution, or fallback routing.

## 4. Provider registry and model selection

- Provider endpoints are configured by trusted deployment configuration, not request payloads.
- Provider credentials are injected from a secret manager at runtime and never returned to callers or included in logs.
- The model registry records provider ID, model ID, capability claims, availability state, pricing/terms verification state, and the evidence/version source for each entry.
- Model IDs must be explicitly selected and validated against the registry before provider invocation.
- Unknown, disabled, unverified, or incompatible models fail closed.
- A model catalog response is provider/account data. Do not publish account-specific model IDs, ownership fields, counts, or raw catalog payloads in public CI logs or artifacts.

## 5. Routing and fallback

Routing is a separate, deterministic policy-controlled decision, not an adapter convenience.

- v0.1 requires explicit provider and model selection.
- Automatic model selection, cross-provider routing, and automatic fallback are disabled.
- Any future routing decision must bind provider, model, data classification, cost ceiling, region/retention constraints, policy version, and fallback sequence into the authorization decision.
- A timeout or ambiguous provider outcome must not silently trigger another billable request. Reconciliation or a separately authorized retry is required.

## 6. Security and privacy requirements

- Enforce HTTPS and a configured provider-host allowlist; reject redirects for credential-bearing requests.
- Apply strict connect/read/overall timeouts, bounded request and response sizes, token limits, and concurrency quotas.
- Prevent SSRF by disallowing arbitrary request URLs and caller-controlled endpoint overrides.
- Redact credentials, authorization headers, sensitive request content, and provider response bodies from errors and routine logs.
- Default logs contain correlation IDs, provider/model identifiers where policy permits, status, duration, usage, and evidence references—not prompts or completions.
- Do not send secrets, private repository contents, personal data, production evidence, or other restricted data unless an explicit policy decision permits that classification and provider terms are verified.
- Provider retention, training use, data residency, and pricing are unknown until verified from authoritative terms; do not assume zero retention or zero cost.
- Provider output is untrusted. Validate schema, size, encoding, and any structured output before it is consumed by downstream components.

## 7. Reliability and cost controls

- Every request has a bounded deadline, output-token ceiling, request-size ceiling, and concurrency/quota control.
- No automatic retry by default. Retry is permitted only when the provider outcome is known not to have executed, or when a separate policy explicitly authorizes a bounded retry with a new attempt identity and budget treatment.
- Treat network timeout after dispatch as an ambiguous outcome; do not infer provider non-execution.
- Record usage and cost estimates as provider-reported or estimated values with provenance; never represent estimates as settled invoices.
- Circuit breaking and provider health state may prevent calls but must not bypass authorization or silently reroute.

## 8. Evidence and audit

For each provider invocation, record an evidence envelope with:

- request/correlation ID and attempt ID;
- tenant and issuer-qualified principal reference where applicable;
- intent digest and canonicalization version;
- authorization decision reference, policy version, and final revalidation result;
- provider ID, model ID, adapter version, and gateway contract version;
- data classification and budget/quota reference;
- dispatch timestamp, completion timestamp, status, normalized error category;
- provider request ID and usage metadata when available;
- response digest or approved content reference, subject to retention policy.

Evidence must distinguish proposal, authorization decision, dispatch, provider observation, and normalized result. A response body alone is not proof that authorization was valid or that a downstream action was executed.

## 9. Error model

The stable error categories are:

- `INVALID_REQUEST` — malformed or out-of-bounds input;
- `UNSUPPORTED_VERSION` — unsupported contract, schema, adapter, or capability version;
- `MODEL_NOT_ALLOWED` — model is unknown, disabled, or not approved;
- `AUTHORIZATION_REQUIRED` — authorization reference absent, invalid, expired, or mismatched;
- `POLICY_DENIED` — policy explicitly denies the request;
- `BUDGET_EXCEEDED` — budget/quota unavailable or exceeded;
- `PROVIDER_UNAVAILABLE` — provider cannot accept the request before dispatch;
- `PROVIDER_REJECTED` — provider returned a normalized rejection;
- `TIMEOUT_AMBIGUOUS` — dispatch may have occurred but outcome is unknown;
- `RESPONSE_INVALID` — provider response failed normalization or validation;
- `INTERNAL_ERROR` — unexpected gateway failure without leaking sensitive details.

Error messages must be safe for logs and callers. Never include credentials, raw authorization material, or unredacted provider error bodies.

## 10. Kenari v0.1 adapter profile

The initial Kenari adapter is limited to the isolated Model Lab:

- fixed trusted base URL: `https://kenari.id/v1`;
- API key supplied only through `KENARI_API_KEY`;
- explicit model ID required;
- bounded prompt and output-token limits;
- HTTPS-only, trusted-host validation, redirect rejection, and bounded timeout;
- mocked/offline contract tests as the default CI verification;
- synthetic or approved non-sensitive test inputs only;
- no public artifact containing account-specific model inventory or raw provider responses.

The existing Model Lab is experimental and does not yet implement this full production contract. This profile documents the intended adapter boundary; it does not claim production integration.

## 11. Conformance tests

A conforming implementation must test at least:

1. unsupported gateway/adapter/schema versions fail closed;
2. missing, expired, denied, or mismatched authorization never reaches the adapter;
3. tenant, principal, intent digest, provider, model, data classification, and budget drift are rejected;
4. explicit model selection is mandatory; unknown or disabled models are rejected;
5. malformed, oversized, and out-of-bound requests are rejected before network access;
6. credentials are not forwarded through redirects and are absent from logs/errors;
7. arbitrary endpoint overrides and SSRF attempts are rejected;
8. provider errors and malformed responses are safely normalized;
9. timeout-after-dispatch is represented as ambiguous and does not auto-retry;
10. fallback and cross-provider routing are disabled unless separately authorized;
11. evidence links the decision, request, attempt, provider observation, and normalized result;
12. provider output cannot invoke tools or create authority.

Tests must use mocks/synthetic data by default. Live provider tests require separately verified terms and an explicitly approved budget.

## 12. Adoption gates

This proposal is not production approval. Before any runtime adoption:

- reconcile this contract with the current NAEOS Core and NAEOS Intelligence provider interfaces;
- define canonical serialization and digest semantics for the request/intent binding;
- define trusted identity and authorization-reference verification at the final gateway boundary;
- define evidence durability, retention, access control, and tamper-evidence;
- verify Kenari pricing, grant terms, retention, training use, and data residency;
- implement adapter conformance and security tests, including negative and ambiguity cases;
- obtain independent architecture/security review and explicit project-owner approval.

Until all gates pass, Kenari remains isolated in the experimental Model Lab. No production routing, paid inference, runtime side effects, or authorization changes are authorized by this document.
