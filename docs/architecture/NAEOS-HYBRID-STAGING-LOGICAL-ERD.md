# NAEOS Hybrid Staging — Logical Data Model

**Status:** Proposal / discovery aid; not a physical schema specification  
**Scope:** Staging operational database plus isolated Control Plane staging database  
**Companion:** [Hybrid Shared Database ADR](ADR-NAEOS-HYBRID-SHARED-DATABASE-STAGING.md)

This model expresses ownership and relationships, not a claim that all listed tables already exist. Existing physical names and constraints must be confirmed from migrations and application repositories before DDL is proposed.

## 1. Logical domains

```mermaid
erDiagram
  TENANT ||--o{ WORKSPACE : contains
  TENANT ||--o{ CRM_ACCOUNT : owns
  TENANT ||--o{ OUTREACH_PROSPECT : owns
  TENANT ||--o{ INTELLIGENCE_RUN : scopes
  WORKSPACE ||--o{ CRM_ACCOUNT : scopes
  WORKSPACE ||--o{ OUTREACH_PROSPECT : scopes
  CRM_ACCOUNT ||--o{ OUTREACH_ACTIVITY : records
  OUTREACH_PROSPECT ||--o{ OUTREACH_ACTIVITY : records
  IDENTITY_PRINCIPAL ||--o{ MEMBERSHIP : has
  TENANT ||--o{ MEMBERSHIP : grants
  TENANT ||--o{ AUDIT_EVENT : scopes
```

The diagram is conceptual. In particular, do not add direct foreign keys between the two physical databases. Control Plane references operational resources by stable opaque IDs and validated service contracts.

## 2. Operational database candidate entities

| Logical entity | Candidate namespace | Owner | Minimum integrity expectations |
|---|---|---|---|
| Tenant / organization | Existing `naeos_identity` | Identity | Stable immutable ID; status and lifecycle |
| Workspace | Existing `naeos_identity` | Identity | Tenant-scoped uniqueness; membership authorization |
| Principal | Identity provider + server mapping | Identity | Canonical `iss + sub`; no subject-only global uniqueness |
| Membership | Existing `naeos_identity` | Identity | Tenant/workspace scope, active/revoked state, revision |
| CRM account/contact/opportunity | Existing `public` pending inventory | CRM | Tenant scope, owner references, lifecycle constraints |
| Outreach prospect/campaign/activity | Proposed `outreach` | Outreach | Tenant scope, source/provenance, idempotency |
| Intelligence run/artifact | Proposed `naeos_intelligence` only after owner decision | Intelligence | Run identity, provenance, schema version, retention |
| Shared reference | Proposed `shared` | Platform data owner | Stable keys, controlled write ownership |
| Operational audit event | Proposed `audit` | Security/platform | Append-only interface, event version and provenance |

Do not duplicate identity memberships into CRM/Outreach tables as an authorization source. Services may keep denormalized, non-authoritative snapshots with explicit freshness/version semantics.

## 3. Control Plane database candidate entities

| Entity | Purpose | Required invariants |
|---|---|---|
| Policy version | Immutable policy snapshot | Unique policy/version; digest; no UPDATE/DELETE |
| Active policy pointer | Current policy version | Atomic switch; monotonic activation |
| Grant | Scoped capability grant | Subject/agent scope; expiry/revocation; concurrency-safe uniqueness |
| Approval | Human/service approval record | Actor/approver separation; one-time state transition; expiry |
| Ledger event | Decision/execution evidence | Append-only; unique event ID; ordered sequence; hash chain |
| Ledger head | Current committed sequence/hash | Serialized append; only owner functions may mutate |
| Reconciliation record | Authoritative external outcome | Idempotent; UNKNOWN remains unresolved until authoritative evidence |

These are logical responsibilities. Existing Control Plane migrations remain the source for current physical names and types until a reviewed migration proposal says otherwise.

## 4. Tenant and identity keys

- Canonical principal identity is the exact pair `iss + sub`; neither field is silently normalized.
- Tenant and workspace identifiers are server-issued opaque UUIDs or another explicitly ratified immutable identifier.
- Every tenant-owned resource must have an explicit tenant scope, even if tenant is currently single-valued in staging.
- Tenant scope is derived from verified principal membership and server-side authorization, never trusted from a request body, header, query parameter, or user-editable metadata.
- Resource reads and writes must validate both tenant and workspace scope at the service boundary.
- Cross-database references use opaque IDs plus a service-validated contract; no cross-database FK is implied.

## 5. Indexing and uniqueness design requirements

Final indexes require query-plan and workload evidence. At minimum, evaluate:

- tenant + stable resource ID access paths;
- tenant + normalized external identifier uniqueness where normalization is explicitly specified;
- idempotency key uniqueness scoped to service/tenant/action;
- membership uniqueness scoped to issuer, subject, tenant and membership domain;
- grant uniqueness and concurrency semantics for agent/capability scope;
- ledger event identity and sequence uniqueness;
- partial indexes for active/non-revoked records only when query patterns justify them.

Do not replace advisory-lock concurrency protocols with a non-equivalent index or constraint without race tests. Avoid globally unique constraints on identifiers whose uniqueness is tenant-scoped.

## 6. Data classification and retention

Before moving data, classify each column or entity as public, internal, confidential, or restricted. Credentials, access/refresh tokens, signing keys, raw secrets, and complete JWTs must not be stored in application audit events. Define retention and deletion obligations per domain; Control Plane ledger retention must preserve integrity and legal requirements and must not be treated as ordinary operational cleanup.

## 7. Validation needed before physical ERD

- Export table, column, constraint, index, FK and policy metadata from the isolated staging target.
- Compare migration history with repository migration files and checksums.
- Map ORM models and SQL call-sites to actual tables.
- Identify orphaned, duplicate, unowned and cross-domain tables.
- Confirm tenant semantics and principal mapping.
- Obtain service owner approval for every domain.

Until those checks are complete, this is a logical ownership map, not executable DDL.
