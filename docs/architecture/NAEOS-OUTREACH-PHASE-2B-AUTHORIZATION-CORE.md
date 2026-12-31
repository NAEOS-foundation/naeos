# NAEOS Outreach — Phase 2B Authorization Core

**Status:** Implementation proposal in review (PR scope)  
**Scope:** Pure authorization decision engine. No HTTP integration, credential verification, persistence, provider access, or execution.

## Decision boundaries

- Phase 2A issuer-qualified principal is identity only; it does not imply access.
- Membership and capability grants/denies are trusted server-resolved inputs. Caller-provided role/capability fields are not authority.
- Capability registry is server-controlled; unknown capabilities deny.
- Membership must be active and organization IDs must match.
- Workspace-bound memberships cannot access organization-level requests or another workspace.
- Organization-wide memberships may access workspace requests within the same organization, subject to grants and scope.
- Explicit capability deny overrides grant.
- Invalid context and malformed values fail closed.
- The engine is deterministic and side-effect free. ALLOW is only a decision for the input request; the final execution boundary must revalidate before side effects.

## Contract

Capability scopes:
- organization: request must have no workspace context.
- workspace: request must have workspace context.

Authorization request includes issuer-qualified principal, requested organization/workspace, capability name, and trusted membership resolution. This implementation does not perform membership lookup itself.

## Reasons

The engine returns decision and stable reason codes. Reasons are intended for structured audit integration in a later phase; callers should not expose sensitive internal details to clients.

## Tests

- valid organization capability allows
- missing principal fields deny
- inactive membership deny
- organization mismatch deny
- unknown capability deny
- ungranted capability deny
- explicit deny takes precedence over grant
- capability/request scope mismatch deny
- workspace membership isolation
- malformed context deny
- registry invalid/duplicate capability validation

## Deferred

Trusted membership/capability resolver, authentication adapter, middleware integration, resource ownership, protected endpoint handler-not-executed harness, durable authorization audit, revocation freshness, execution-boundary revalidation, and side-effect ledger.
