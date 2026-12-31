# NAEOS Outreach Server — Phase 1B

**Status:** Foundation skeleton with authorization boundary and configuration hardening.  
**Safety:** No email sending, provider integration, prospect ingestion, or production configuration.

NAEOS Outreach is a separate service boundary from NAEOS core and CRM business logic. This initial skeleton is placed in the canonical NAEOS repository only because automated repository creation is not available through the connected GitHub tooling. Move it to a standalone NAEOS Outreach repository once repository creation/administration is available and the boundary is ratified.

## Run locally

```bash
cd services/naeos-outreach
go test ./...
go run ./cmd/naeos-outreach-server
```

Server listens on `127.0.0.1:8088` by default. Override with `NAEOS_OUTREACH_ADDR`. Non-loopback binding is rejected unless `NAEOS_OUTREACH_ALLOW_NON_LOOPBACK=true` is explicitly set.

## Build (Docker)

```bash
cd services/naeos-outreach
docker build -t naeos-outreach:local .
docker run --rm -p 8088:8088 naeos-outreach:local
```

The container image explicitly enables non-loopback binding so Docker port publishing can reach the service. Do not reuse this opt-in for an untrusted direct host deployment; restrict network exposure at the container runtime or orchestration layer.

## Endpoints

- `GET /health`: process health (public, no authentication required).
- `GET /ready`: readiness (public, no authentication required).

All other routes require a trusted principal supplied by a NAEOS identity adapter (`401 Unauthorized` otherwise). Only these endpoints are implemented in Phase 1B. API contract files under `api/outreach/v1` are design artifacts and not yet fully implemented.

## Phase 1B changes

- Fail-closed principal boundary (`internal/authboundary`): identity must be supplied by a trusted upstream NAEOS identity adapter; this package intentionally does not parse credentials.
- Strict configuration (`internal/config`): validates `NAEOS_OUTREACH_ADDR`, enforces loopback-only host binding by default, and rejects malformed addresses.
- Graceful shutdown on `SIGINT`/`SIGTERM` with 10-second shutdown timeout.
- Security headers (`X-Content-Type-Options: nosniff`, `Cache-Control: no-store`).

## Explicitly disabled

- Live sending or sending provider adapters.
- Autonomous outreach.
- LinkedIn automation/scraping.
- Production credentials or deployment.
- Persistent data stores.
- JWT identity parsing.

## Authorization foundation (Phases 2A–2C)

- Phase 2A: issuer-qualified principal contract (`internal/identitycontract`); no credential verification.
- Phase 2B: deterministic authorization engine (`internal/authorization`) with tenant and scope checks.
- Phase 2C: injected trusted membership resolver interface and fail-closed middleware (`internal/authzboundary`). Route policy is server-defined. The middleware is not yet wired to live routes or a database.

**Still disabled:** real identity adapter, membership persistence/resolver, protected business routes, durable authorization audit, resource ownership checks, provider execution, side effects, and production deployment. Phase 2C test coverage proves handler-not-invoked for denied requests only within the middleware harness.

Next: adapter integration contract and persistence design, with security tests before any protected endpoint or provider capability.
