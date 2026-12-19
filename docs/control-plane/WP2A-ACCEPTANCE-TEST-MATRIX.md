# WP2A Acceptance-Test Matrix — Principal-to-Agent Binding

**Applies to:** WP2B PR #980  
**Status:** Required test plan; not all cases implemented or executed  
**Security posture:** Fail closed; no shared-database migration or runtime cutover

| ID | Scenario | Expected result | Evidence needed |
|---|---|---|---|
| WP2A-001 | Valid signed JWT under trusted profile | Canonical principal produced | API validator test |
| WP2A-002 | Invalid JWT signature | Reject | API validator test |
| WP2A-003 | Unknown issuer | Reject | API validator test |
| WP2A-004 | Wrong or multiple audience | Reject | API validator test |
| WP2A-005 | Inactive or expired token profile | Reject | API validator test |
| WP2A-006 | Disallowed signing algorithm | Reject | API validator test |
| WP2A-007 | Required client ID absent | Reject | API validator test |
| WP2A-008 | Forbidden client ID present | Reject | API validator test |
| WP2A-009 | Same stable principal key, newer profile version | Resolve same binding; preserve profile version as provenance | Resolver integration test |
| WP2A-010 | Different client ID | No cross-client binding match | Resolver integration test |
| WP2A-011 | Different principal kind | No cross-kind binding match | Resolver integration test |
| WP2A-012 | Exact active binding exists | Return exact binding | Resolver integration test |
| WP2A-013 | No binding exists | Not-found; deny | Resolver integration test |
| WP2A-014 | Suspended binding exists | Inactive; deny | Resolver integration test |
| WP2A-015 | Revoked historical binding only | Not-found; deny | Resolver integration test |
| WP2A-016 | Duplicate live binding rows | Ambiguous; deny | SQL constraint + resolver test |
| WP2A-017 | Binding exists for another agent | Not-found for requested agent; deny | Resolver integration test |
| WP2A-018 | Empty or non-canonical agent ID | Reject before query | Unit test |
| WP2A-019 | Database query fails | Unavailable; deny | Resolver unit test |
| WP2A-020 | Row scan fails | Unavailable; deny | Resolver unit test |
| WP2A-021 | Rows iteration fails | Unavailable; deny | Resolver unit test |
| WP2A-022 | Principal has multiple agents | Only exact requested agent resolves | Resolver integration test |
| WP2A-023 | Runtime attempts INSERT binding | Database permission denied | PostgreSQL role test |
| WP2A-024 | Runtime attempts UPDATE binding | Database permission denied | PostgreSQL role test |
| WP2A-025 | Runtime attempts DELETE binding | Database permission denied | PostgreSQL role test |
| WP2A-026 | RLS enabled and runtime role SELECT | Only policy-authorized rows visible | PostgreSQL role test |
| WP2A-027 | Legacy membership exists without binding | No implicit binding; deny | Migration + resolver test |
| WP2A-028 | Binding resolution audit/evidence sink unavailable | Protected operation remains denied | Runtime boundary test |

## Current evidence classification

- Implemented in repository tests: constructor and invalid-input fail-closed checks.
- Implemented in resolver source but not yet exercised with a valid canonical principal: exact-key query, no-row handling, suspended-row rejection, ambiguity detection, SQL/scan/iteration error handling.
- Requires a valid canonical-principal fixture: database-backed resolver cases. Because `api.CanonicalPrincipal` is intentionally opaque, tests must obtain it through the real profiled validator or an explicitly reviewed test seam; do not add a production constructor that allows arbitrary callers to forge it.
- Requires disposable PostgreSQL: migration syntax, unique partial index, RLS visibility, and runtime-role negative DML tests.
- Requires runtime integration: no fallback to membership and deny-on-audit-failure behavior at the protected-operation boundary.

## Exit criteria

WP2B is not complete until the untested rows above have executable tests, the full CI suite is green on the final head SHA, disposable PostgreSQL evidence is attached, and independent security review is recorded. A green CI run alone does not authorize merge, migration, cutover, or release.
