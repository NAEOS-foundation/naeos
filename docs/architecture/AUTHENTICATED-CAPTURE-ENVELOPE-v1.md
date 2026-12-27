# Authenticated Capture Envelope v1

- **Status:** Design specification
- **Scope:** INV-04 semantic evidence verification
- **Baseline under review:** `NAEOS-foundation/naeos` PR #950, head `4adce7111c06f557846f03c284c0bd6e619d4e9b`
- **Target implementation:** Separate follow-up change; this document does not authorize production wiring
- **Security posture:** Fail closed

## 1. Purpose

INV-04 must not treat caller-constructed semantic verdicts or self-reported digests as authenticated source evidence.

This specification defines a versioned capture envelope that binds a provider and account/tenant scope, a specific event identity and its raw payload bytes, the capture boundary that attests to the capture, an independently configured trust key, and replay and causality checks required by the provider contract.

The envelope is an authenticated statement made by a trusted capture boundary. Unless the provider itself signs the event, it does **not** prove that the provider originated the event. The trust model must state this distinction explicitly.

## 2. Non-negotiable invariants

1. No successfully authenticated capture means no trusted source evidence.
2. No trusted source evidence means no `SUPPORTED` verdict.
3. A digest proves byte equality only; it does not authenticate an origin.
4. An envelope cannot nominate or supply its own trust anchor.
5. A caller-created `Verdict` or `SourceEvidence` must never be accepted as proof of authenticated capture.
6. Provider-specific event ordering must not be inferred from local NAEOS arrival order.
7. Missing required causal evidence produces `INCOMPLETE`, not a guessed predecessor.
8. Unknown, revoked, expired, out-of-scope, or otherwise unauthorized signing keys fail closed.
9. The raw payload used for semantic interpretation must be the exact payload whose digest was authenticated.
10. No production provider execution, database migration, or side effect is authorized by this design document.

## 3. Threat model

### 3.1 In scope

- Forged or caller-constructed `SUPPORTED` verdicts.
- Mutation of raw payload after capture.
- Envelope/payload substitution.
- Unknown, revoked, expired, or wrong-scope signing keys.
- Provider or account scope confusion.
- Replay of previously accepted captures.
- Duplicate event identifiers with conflicting payloads.
- Missing, reordered, or discontinuous causal evidence.
- Malformed, ambiguous, duplicate-key, or non-canonical serialization.
- Adapter confusion, including interpreting opaque provider versions as numeric sequence numbers.

### 3.2 Out of scope unless separately specified

- Compromise of the trusted capture boundary or its private key.
- Compromise of the independently configured trust registry.
- Proof that an unsigned provider event was genuinely emitted by the provider.
- Provider business correctness or semantic truth beyond the evidence contract.
- Availability guarantees for external providers and trust infrastructure.

A deployment must document residual risks for every excluded threat.

## 4. Trust model and key custody

The envelope signer is a trusted capture boundary. Its private key must be held outside untrusted clients, provider payloads, and the semantic verifier's caller-controlled input.

The verifier receives trust configuration independently of the envelope. The envelope's `issuer` and `key_id` are lookup selectors only; they are not proof of trust.

A trusted-key record must include at least:

| Field | Requirement |
|---|---|
| `issuer` | Stable identity of the capture authority |
| `key_id` | Stable identifier for one public key |
| `public_key` | Ed25519 public key, stored in trusted configuration |
| `allowed_providers` | Explicit provider allowlist |
| `allowed_tenant_scopes` | Explicit tenant-scope allowlist or an explicitly defined wildcard policy |
| `allowed_account_scopes` | Explicit account-scope allowlist or an explicitly defined wildcard policy |
| `valid_from` | Inclusive activation time |
| `valid_until` | Exclusive expiry time, if bounded |
| `revoked_at` | Revocation time, if revoked |
| `status` | Active, revoked, or disabled |

The verifier must reject a key if it is unknown, disabled, revoked, outside its validity interval, or not authorized for the envelope's provider and scopes.

Key rotation must use overlapping validity windows only when explicitly approved. Revocation must take effect according to a documented trusted-clock and cache-invalidation policy. A stale cache must not silently extend revoked-key trust.

The trust registry itself is security-sensitive configuration. Changes require authenticated administrative authorization, audit records, and controlled deployment. A key embedded in an envelope, payload, or untrusted request is never a trust anchor.

## 5. Envelope v1 logical schema

The following is a logical schema, not permission to rely on default Go JSON serialization as a cryptographic wire format.

```json
{
  "version": 1,
  "capture_id": "opaque-unique-capture-id",
  "provider": "provider-a",
  "tenant_scope": "tenant-scope-id",
  "account_scope": "account-scope-id",
  "event_id": "provider-event-id",
  "sequence": "12345",
  "previous_event_id": "provider-predecessor-id",
  "captured_at": "2026-12-07T04:00:00Z",
  "payload_digest": "sha256:<lowercase-hex>",
  "issuer": "naeos-capture-boundary",
  "key_id": "capture-key-2026-01",
  "algorithm": "Ed25519",
  "signature": "<base64url-without-padding>"
}
```

### 5.1 Field semantics

- `version`: required integer, exactly `1`.
- `capture_id`: required globally unique capture identifier generated by the trusted capture boundary.
- `provider`: required provider identifier from a controlled registry.
- `tenant_scope`: required tenant boundary identifier.
- `account_scope`: required account boundary identifier.
- `event_id`: required provider event identifier. Its semantics and uniqueness scope must be documented per provider.
- `sequence`: optional provider-specific sequence evidence. Its type and comparison semantics are provider-contract-specific. Do not coerce opaque versions such as `v7` into integers.
- `previous_event_id`: optional provider-supplied predecessor identifier. It may be populated only when the source contract actually supplies or cryptographically binds that relation.
- `captured_at`: required RFC 3339 UTC timestamp with a single accepted precision and representation defined by the wire profile.
- `payload_digest`: required SHA-256 digest of the exact raw payload bytes.
- `issuer`: required capture authority identifier.
- `key_id`: required key selector within the issuer's namespace.
- `algorithm`: required exact value `Ed25519` for v1.
- `signature`: required signature over the canonical signed representation defined below.

Fields that are optional at the logical level must have an unambiguous absent representation. Null, empty string, zero, and omission must not be treated as interchangeable.

## 6. Raw payload binding

The raw payload must be preserved losslessly. It may be transported separately from the envelope or in a separately specified lossless encoding. The implementation must not parse and re-serialize the payload before digest verification.

Compute:

```text
payload_digest = "sha256:" || lowercase_hex(SHA256(raw_payload_bytes))
```

The verifier recomputes this value from the exact bytes supplied to the semantic adapter. A mismatch is a hard authentication failure.

If the capture pipeline transforms, redacts, normalizes, or decompresses payload bytes, that transformation must be explicitly represented as a separate authenticated stage. The verifier must not silently treat transformed bytes as the original provider payload.

## 7. Canonicalization and signature

### 7.1 Protocol requirement

V1 must define one deterministic, cross-language canonical representation before implementation is accepted. Acceptable approaches include a rigorously specified canonical JSON profile or a canonical binary encoding with published test vectors.

Default Go `encoding/json` output is not, by itself, a protocol specification. Map iteration, optional-field handling, number formatting, Unicode normalization, and cross-language differences must not be left implicit.

### 7.2 Signed bytes

The signature field is excluded from the signed representation. All other required envelope fields, including `payload_digest`, issuer, key ID, provider, scopes, event identity, and timestamp, are included.

```text
domain = UTF8("naeos:authenticated-capture-envelope:v1:")
signed_bytes = domain || canonical_encode(envelope_without_signature)
signature = Ed25519.Sign(trusted_capture_private_key, signed_bytes)
```

The verifier reconstructs the same bytes using the specified canonical encoding and verifies the signature using the public key obtained from the independent trust registry.

The wire profile must define UTF-8 validity and Unicode normalization policy; field ordering or canonical map ordering; integer and string encoding; timestamp precision and UTC representation; absent versus null semantics; base64url alphabet and padding policy; maximum envelope and payload sizes; and rejection behavior for duplicate keys, unknown fields, trailing data, and malformed encodings.

### 7.3 Test vectors

Before production implementation, publish positive and negative cross-language vectors containing canonical envelope bytes, raw payload bytes, payload digest, public key, signature, and expected verification result.

At least two independent implementations must agree on every positive vector. Negative vectors must mutate one field or byte sequence at a time and be rejected.

## 8. Verification pipeline

The verifier must perform checks in a deterministic order and must not expose partially trusted evidence to the reducer.

1. Enforce envelope and payload size limits.
2. Parse strictly; reject duplicate keys, unknown v1 fields, trailing data, invalid UTF-8, malformed encodings, and ambiguous representations.
3. Validate required fields and v1 field constraints.
4. Resolve `(issuer, key_id)` in the independent trust registry.
5. Validate key status, validity interval, provider allowlist, tenant scope, and account scope.
6. Recompute the payload digest from the exact raw payload bytes and compare it in constant-time where applicable.
7. Reconstruct canonical signed bytes and verify the Ed25519 signature.
8. Validate provider-specific event identity, sequence, and predecessor semantics.
9. Apply durable replay and conflicting-duplicate checks atomically.
10. Pass only a verifier-created, opaque verified-evidence value to semantic normalization and reduction.

A failure at any stage must not produce a trusted evidence object.

## 9. Replay and idempotency

Replay prevention requires durable state. An in-memory cache or timestamp comparison alone is insufficient.

The minimum logical uniqueness key is:

```text
(capture_id, provider, account_scope, event_id)
```

The implementation must also define whether `capture_id` is globally unique across issuers and tenants. The durable store must atomically record accepted identities and their authenticated payload digest.

Expected behavior:

- Exact replay of an already accepted identity and digest: return a defined duplicate result; do not create a second semantic event.
- Same identity with a different payload digest: reject as a security conflict and emit an audit event.
- Same event identifier under a different account scope: follow the provider's documented identity scope; never merge scopes implicitly.
- Expired or pruned replay records: retention policy must preserve the replay-protection guarantee for the provider's maximum replay window.

Replay-store unavailability must fail closed for workflows that require replay protection. The implementation must not silently fall back to accepting the event.

## 10. Provider-specific causality

Causality is defined by provider contracts, not by arrival order at NAEOS.

For each provider, document whether sequence is authoritative, monotonic, contiguous, or merely informational; whether predecessor IDs are supplied and authenticated; the scope in which sequence/event IDs are unique; reset, rollover, pagination, and backfill behavior; acceptable reordering and retry behavior; and how gaps are recovered and independently verified.

Rules:

- If a required predecessor is missing, classify the evidence as `INCOMPLETE`.
- If a required sequence gap exists, classify the evidence as `INCOMPLETE` pending verified recovery.
- If the same provider event identity is presented with conflicting authenticated payloads, reject and audit the conflict.
- Never synthesize `previous_event_id` from local receipt order.
- Do not interpret an opaque provider version as a sequence number.
- A local NAEOS ledger may establish local append order and integrity; it does not establish provider-origin causality.

For the current INV-04 evidence reviewed in PR #950, Provider A's parsed `receipt.sequence` can be carried as typed sequence evidence, while Provider B's `event.version` remains opaque. Neither current synthetic schema establishes provider-supplied predecessor identity. Therefore manual predecessor tests do not establish provider-to-reducer causal authenticity.

## 11. Verified evidence API boundary

The public reducer boundary must not accept a plain exported `Verdict` or caller-constructible `SourceEvidence` as proof of authenticated capture.

Illustrative API shape:

```go
type CaptureTrustStore interface {
    Lookup(issuer string, keyID string) (TrustedCaptureKey, error)
}

// Fields are private. Only the verifier package can construct this value.
type VerifiedSourceEvidence struct {
    verdict   Verdict
    captureID string
    issuer    string
    keyID     string
}

func VerifyAndNormalizeCapture(
    rawEnvelope []byte,
    rawPayload []byte,
    trust CaptureTrustStore,
    adapter Adapter,
) (VerifiedSourceEvidence, error)

func ReduceVerifiedWithPolicy(
    evidence []VerifiedSourceEvidence,
    policy ReducerPolicy,
) Verdict
```

This is an architectural sketch, not a final package/API commitment. Implementation must address Go package boundaries carefully: unexported fields prevent ordinary external struct literals, but package-internal code, unsafe operations, deserialization, or test helpers can still violate assumptions if the boundary is poorly designed.

Required properties:

- Only the verifier can construct the verified-evidence token through ordinary supported APIs.
- No exported constructor accepts caller-supplied `Verdict` as authenticated evidence.
- Zero-value tokens are rejected.
- The reducer checks token validity and binds it to the expected provider, adapter, payload digest, policy version, and scope.
- No serialization/deserialization path can restore trust merely by populating fields.
- Any internal bypass is isolated, test-only where possible, and explicitly audited.
- The semantic adapter receives only the raw payload bytes whose digest was verified.

A stronger design may keep the token and reducer in the same package or use a private verifier-owned registry/handle. Select the least complex design that makes the trust boundary enforceable and testable.

## 12. Verdict and failure classification

| Condition | Required result |
|---|---|
| Invalid signature | `REJECT` |
| Payload digest mismatch | `REJECT` |
| Unknown, disabled, revoked, or expired key | `REJECT` |
| Provider or scope not authorized by key | `REJECT` |
| Malformed or ambiguous envelope | `REJECT` |
| Conflicting duplicate event identity | `REJECT` and security audit |
| Replay of exact accepted event | Defined duplicate outcome; never a second event |
| Missing required predecessor | `INCOMPLETE` |
| Required sequence gap | `INCOMPLETE` |
| Insufficient semantic evidence | `UNKNOWN` |
| Contradictory authenticated evidence | `CONTRADICTED` |
| All authentication, scope, replay, causality, semantic, and policy gates pass | `SUPPORTED` |

`SUPPORTED` is a derived conclusion, not an input assertion. No caller-provided state label can override failed verification.

## 13. Audit requirements

Every acceptance or rejection relevant to security must emit a durable audit record containing decision and reason code; capture ID and provider event identity; issuer and key ID (never private key material); tenant/account scope identifiers subject to the system's data-handling policy; payload digest; policy and verifier version; trusted-key registry version or immutable key-record identifier; event time and verifier observation time; replay/cause-validation outcome; and correlation ID.

Do not log raw payloads, signatures' private inputs, secrets, or sensitive provider data unless a separately approved data policy explicitly permits it. Audit failure behavior must be defined; a security-sensitive acceptance must not proceed if its required durable audit cannot be committed.

## 14. Required test matrix

### 14.1 Cryptographic and byte-binding tests

- Valid signature and matching payload accepted.
- One-byte payload mutation rejected.
- One-byte signed-field mutation rejected.
- Signature mutation rejected.
- Wrong key rejected.
- Unknown issuer/key ID rejected.
- Revoked, disabled, not-yet-valid, and expired key rejected.
- Provider mismatch rejected.
- Tenant/account scope mismatch rejected.
- Unsupported algorithm/version rejected.
- Cross-language canonicalization vectors match.

### 14.2 Parsing and protocol tests

- Duplicate JSON keys rejected.
- Unknown v1 fields rejected.
- Trailing JSON value rejected.
- Invalid UTF-8 rejected.
- Non-canonical timestamp rejected.
- Ambiguous null/empty/omitted optional fields rejected.
- Oversized envelope/payload rejected.
- Invalid base64url rejected.
- Malformed numeric sequence rejected according to provider contract.

### 14.3 Replay and concurrency tests

- Exact replay does not create a second event.
- Conflicting duplicate identity/digest rejected.
- Concurrent duplicate submissions have one atomic winner.
- Replay-store failure fails closed.
- Retention/pruning does not violate the documented replay window.

### 14.4 Causality tests

- Valid provider sequence accepted according to provider rules.
- Required missing predecessor becomes `INCOMPLETE`.
- Required sequence gap becomes `INCOMPLETE`.
- Out-of-order event is held/rejected according to provider policy.
- Opaque version remains opaque.
- Local arrival order never manufactures predecessor evidence.
- Conflicting trusted predecessor claims are rejected or classified as contradiction according to the provider contract.

### 14.5 Caller-injection and reducer tests

- Caller-created `Verdict{State: SUPPORTED}` cannot enter trusted reducer path.
- Caller-created `SourceEvidence` cannot enter trusted reducer path.
- Zero-value verified token rejected.
- Token from another provider/adapter rejected.
- Token bound to a different payload digest rejected.
- Token cannot be revived by serialization/deserialization.
- Policy version mismatch rejected or returns the explicitly specified non-supported outcome.
- End-to-end authenticated capture is required for `SUPPORTED`.

### 14.6 Fuzzing

Fuzz strict envelope parsing, canonicalization, signature input reconstruction, payload binding, adapter decoding, and reducer boundary validation. Fuzz tests must assert no panic, no acceptance of malformed inputs, and no creation of verified evidence on any failed verification path.

## 15. Operational and privacy controls

- Private signing keys must be stored in an approved secret manager or hardware-backed boundary where available.
- Key generation, rotation, revocation, and recovery must be auditable.
- Key access must be least-privilege and separated from ordinary application callers.
- Trust registry changes must be reviewed and versioned.
- Clock synchronization and clock-skew policy must be explicit.
- Payload retention, encryption, deletion, and access controls must be defined.
- Metrics must distinguish invalid signature, unknown key, scope denial, replay, causal gap, semantic unknown, and contradiction without leaking payload contents.
- Rate limits and size limits must prevent resource exhaustion.
- Incident response must cover signer compromise and trust-registry compromise.

## 16. Rollout plan

1. **Design approval:** approve canonical wire profile, provider contracts, trust registry model, replay semantics, and audit behavior.
2. **Reference vectors:** publish deterministic positive/negative vectors and verify them in at least two independent implementations.
3. **Isolated verifier:** implement the verifier behind a non-production boundary with no provider side effects.
4. **Adversarial validation:** complete the test matrix, fuzzing, key lifecycle tests, and independent security review.
5. **Staging-only integration:** enable only after explicit staging authorization, with test keys and synthetic data; prove that untrusted caller inputs cannot produce `SUPPORTED`.
6. **Production readiness review:** require separate authorization, operational controls, key custody evidence, monitoring, rollback, and incident procedures.
7. **Production activation:** separate decision; this document does not authorize it.

At every stage, absence of authenticated capture must remain non-supported.

## 17. INV-04 acceptance gates

INV-04 must remain **NO-GO** until all applicable gates are evidenced:

- [ ] Canonical wire format and cross-language test vectors approved.
- [ ] Independent trust registry and key lifecycle implemented and reviewed.
- [ ] Raw payload bytes cryptographically bound to the envelope.
- [ ] Verified-evidence type boundary prevents caller injection.
- [ ] Provider/account/tenant scope authorization enforced.
- [ ] Durable replay protection and concurrency behavior tested.
- [ ] Provider-specific sequence/predecessor contracts documented and tested.
- [ ] Missing required causal evidence produces `INCOMPLETE`.
- [ ] Audit records are durable and failure behavior is fail-closed.
- [ ] Adversarial, fuzz, race, and end-to-end tests pass.
- [ ] Independent security review completed.
- [ ] Staging evidence demonstrates authenticated capture end to end.
- [ ] No production activation occurs without a separate explicit approval.

A green general CI workflow does not substitute for these gates. Synthetic evaluation results do not establish provider accuracy, production authenticity, or statistical generalization.

## 18. Current PR #950 findings carried forward

At the reviewed baseline:

- Provider A sequence propagation is useful typed evidence but does not authenticate the provider event.
- Provider B version remains opaque and must not be treated as numeric sequence.
- Neither synthetic provider schema currently supplies predecessor identity.
- Manually constructed predecessor evidence does not prove provider-to-reducer causal authenticity.
- Exported caller-constructible `Verdict` and `SourceEvidence` values leave an authenticity gap.
- SHA-256 consistency is integrity evidence, not signer authenticity.
- Existing signed runtime receipt code is a useful Ed25519 design reference, but it attests runtime receipts and must not be repurposed as provider-event authentication without a separate contract.
- A generic artifact signature verified only against a key embedded in the artifact is not an independent trust anchor.

These findings keep PR #950 **NO-GO MERGE** until the required trust and causal boundaries are implemented and independently verified.

## 19. Explicit non-goals

This specification does not implement the verifier, change INV-04 production behavior, authorize provider credentials or provider execution, create or modify database schemas, authorize staging or production deployment, assert that any current provider supplies predecessor IDs or signed events, assert that a capture-boundary signature proves provider origin, or change PR #950 or its review status.

## 20. Decision record

The design is acceptable for implementation planning only after maintainers approve the canonical encoding, provider-specific contracts, trust registry, replay semantics, and audit failure policy.

Implementation must be delivered in a separate reviewed change. The maintainer must keep PR #950 **NO-GO MERGE** until the INV-04 acceptance gates are met with reproducible evidence.