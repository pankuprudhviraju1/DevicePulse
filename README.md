# DevicePulse

**Which devices have stopped checking in?** A Go service tracks fleet health in PostgreSQL, distinguishing devices that went quiet from devices that never connected. Late heartbeats cannot move a device’s last contact time backwards.

[Heartbeat query](internal/postgres/store.go) · [Fleet simulator](cmd/simulator/main.go) · [Concurrency tests](internal/device/service_test.go)

## Quick start

Prerequisites: Docker with Compose, plus Go 1.25+ only if running the simulator or tests locally.

```bash
git clone https://github.com/pankuprudhviraju1/DevicePulse.git
cd DevicePulse
docker compose up --build -d
curl http://localhost:8080/healthz
go run ./cmd/simulator --devices=100 --concurrency=20
curl 'http://localhost:8080/v1/devices/inactive?inactive_after=1440h&include_never=true'
curl 'http://localhost:8080/v1/fleet/summary?inactive_after=1440h'
```

The database starts with 12 idempotently seeded Windows, macOS, and Linux devices: healthy, older than 60 days, and never synchronized. To rebuild seed data from scratch: `docker compose down -v && docker compose up --build -d`.

## Architecture

```text
cmd/api -> HTTP transport -> device service -> repository interface -> PostgreSQL
cmd/simulator ---------------- HTTP --------------------------^
```

- `internal/device` owns domain types, validation, use cases, and the repository contract.
- `internal/httpapi` owns REST decoding, status codes, structured errors, request IDs, and access logs.
- `internal/postgres` contains SQL and connection-pool behavior.
- `cmd/api` wires dependencies and handles SIGINT/SIGTERM gracefully.
- `cmd/simulator` uses a bounded worker pool and an HTTP client timeout.

This deliberately uses Go's standard `net/http` router: the API is small, Go 1.22+ supports method/path routing, and an extra framework would add little value. Dependencies point inward through an interface, making business behavior fast to test without a database.

## API

All bodies are JSON. Errors use `{"error":{"code":"...","message":"..."}}`. Unknown JSON fields and multiple JSON objects are rejected. Responses include an `X-Request-ID`.

### Register a device

```bash
curl -i -X POST http://localhost:8080/v1/devices \
  -H 'Content-Type: application/json' \
  -d '{"hostname":"eng-laptop-42","platform":"linux","os_version":"24.04","owner":"dev@example.test"}'
```

Returns `201 Created` and a `Location` header. `id` is optional; the service generates a UUID v4 when absent. Supplying an existing ID returns `409 Conflict`. Platforms are exactly `windows`, `macos`, and `linux` after case normalization.

### Send a heartbeat

```bash
curl -X POST http://localhost:8080/v1/devices/DEVICE_ID/heartbeats \
  -H 'Content-Type: application/json' \
  -d '{"synchronized_at":"2026-08-21T10:00:00Z"}'
```

An omitted/zero timestamp means server time. Timestamps more than one minute in the future are rejected. The SQL update uses `GREATEST`, so delayed or repeated requests can never move `last_sync_at` backward; concurrent updates are a single atomic statement.

### Retrieve, list, filter, and search

```bash
curl http://localhost:8080/v1/devices/DEVICE_ID
curl 'http://localhost:8080/v1/devices?platform=linux&status=active&search=eng&limit=25&offset=0'
```

`limit` defaults to 50 and is capped at 200. The response includes `devices`, `total`, `limit`, and `offset`. Missing devices return `404 Not Found`.

### Inactive devices

```bash
curl 'http://localhost:8080/v1/devices/inactive?inactive_after=1440h&include_never=true&limit=50&offset=0'
```

`inactive_after` is a Go duration (`1440h` = 60 days) and defaults to `DEFAULT_INACTIVE_AFTER`. A synchronized device is inactive when `last_sync_at < now - inactive_after`. A device that never synchronized is intentionally treated as inactive by default because it has never demonstrated management health. Set `include_never=false` to exclude it.

### Fleet summary

```bash
curl 'http://localhost:8080/v1/fleet/summary?inactive_after=1440h'
```

Returns total, healthy, inactive, never-synchronized, per-platform counts, the threshold, and the evaluation time. `inactive` excludes `never_synced`, so the categories are mutually exclusive and add to `total`.

## Simulator

```bash
go run ./cmd/simulator \
  --api=http://localhost:8080 \
  --devices=100 \
  --concurrency=20 \
  --inactive-ratio=0.20 \
  --never-ratio=0.10
```

Each device has a deterministic UUID, making reruns safe: registration conflicts are accepted, then heartbeats continue. Devices are distributed across all three platforms. Roughly 20% report a timestamp 90 days old and 10% never heartbeat. Work is bounded rather than spawning an unbounded goroutine per device. Each request has a timeout, failures are counted, Ctrl-C cancels in-flight work, and any failure produces a non-zero exit code.

## Database design and reliability

The `devices` table uses UUID identity, constrained platform/status values, UTC-aware timestamps, and indexes for platform/status filters, inactivity scans, and deterministic pagination. PostgreSQL—not process memory—owns all shared state, so multiple API replicas behave consistently.

Heartbeats are atomic and monotonic. No read-modify-write race exists. The API uses a bounded connection pool, connection lifetimes, request/server timeouts, panic recovery, and graceful shutdown. A temporary database failure returns a sanitized `503`; detailed errors stay in structured server logs. The seed is idempotent. No secret is committed; local Compose credentials are development-only and production configuration comes from environment variables.

Offset pagination is simple and appropriate for this assessment. For a very large/changing fleet, I would replace it with cursor pagination on `(created_at, id)`, partition or tune the inactivity index based on query plans, use read replicas for fleet analytics, and emit heartbeat events to a durable stream before asynchronous aggregation.

## Tests and quality checks

```bash
go test ./...
go test -race ./...
go vet ./...
```

Tests cover registration validation, duplicates, future timestamps, not-found behavior, never-synchronized policy, stale/repeated heartbeat ordering, filtering/pagination behavior, and many concurrent heartbeats retaining the newest timestamp. The race detector validates the in-memory test implementation and concurrent service calls. PostgreSQL constraints and atomic SQL provide the equivalent production guarantee.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | `postgres://uem:uem@localhost:5432/uem?sslmode=disable` | PostgreSQL DSN |
| `HTTP_ADDR` | `:8080` | Listen address |
| `DB_MAX_CONNS` | `20` | Maximum database connections |
| `DEFAULT_INACTIVE_AFTER` | `1440h` | Default inactivity threshold |

Copy `.env.example` for local non-Docker use. Apply `migrations/001_init.sql` and `002_seed.sql`, then run `go run ./cmd/api`.

## Deliberate scope and next steps

Within the assessment scope I favored correctness and an explainable design over optional breadth. Authentication/RBAC, TLS termination, schema-migration tooling, heartbeat history, metrics/tracing, rate limiting, and generated OpenAPI are intentionally omitted. With another 4-8 hours I would add Testcontainers integration tests, keyset pagination, Prometheus metrics, OpenTelemetry, per-tenant authorization, migration versioning, and CI that runs tests, race detection, vet, and a container scan.

## AI tooling disclosure

OpenAI Codex was used to accelerate requirement extraction, scaffolding, code review, test generation, and documentation. I manually selected the architecture and contracts, checked the inactivity and monotonic-heartbeat semantics, reviewed all generated code, ran formatting/tests/race detection/static analysis, and performed an end-to-end Docker demonstration. AI suggestions were not accepted without local verification.

---

[DevicePulse on GitHub](https://github.com/pankuprudhviraju1/DevicePulse) · [Prudhvi Raju Panku](https://github.com/pankuprudhviraju1) · [LinkedIn](https://www.linkedin.com/in/p-prudhvi-raju/)
