# ID-X Go API

This service is the first backend slice for the Stage 1 public directory. It currently exposes read-only directory endpoints; it does not create or edit directory records, accept complaints, upload evidence, or contact agencies.

## Requirements

- Go 1.23+
- PostgreSQL 15+
- A database dedicated to the environment being migrated

## Run locally

From the repository root:

```powershell
$env:DATABASE_URL="postgres://USER:PASSWORD@HOST:5432/DATABASE?sslmode=require"
$env:PORT="8080"
cd backend
go mod tidy
go run ./cmd/migrate
go run ./cmd/api
```

The migration command defaults to `../database/migrations`. To use another directory, pass it as the sole argument:

```powershell
go run ./cmd/migrate ../database/migrations
```

The runner creates a `schema_migrations` ledger, applies pending numbered SQL files in order, records a SHA-256 checksum, and uses a PostgreSQL advisory lock to prevent concurrent migration runs. Each migration and its ledger entry commit in one transaction. Re-running is safe; editing an already-applied migration is rejected. Add a new numbered migration instead.

**Back up important databases before applying migrations.** Use a disposable development database first. Never point this command at production without a reviewed backup and recovery plan. Do not commit database credentials.

## Tests

Unit tests run with:

```powershell
go test ./...
go vet ./...
```

PostgreSQL integration tests run when `ID_X_TEST_DATABASE_URL` is set. They apply migrations to the supplied database, run the migration command twice, and verify directory seed state plus administrator access schema constraints. The test database must be disposable: the migration test expects a fresh database and creates project tables.

GitHub Actions provisions a temporary PostgreSQL 16 service and runs both unit and integration tests on backend or migration changes.

## Endpoints

- `GET /healthz` — process liveness; does not query the database.
- `GET /readyz` — database readiness.
- `GET /api/v1/agencies` — enabled agencies with verified records and approved source records.
- `GET /api/v1/agencies/{agencyID}/commands` — enabled, verified commands with approved source records.
- `GET /api/v1/officers?agency_id={uuid}&jurisdiction_id={uuid}&q={name}` — publicly listed, verified officers with approved source records. Results are limited to 50.

Directory responses deliberately omit service numbers, internal notes, evidence and other restricted fields. Empty directory results are expected until authoritative sources have been reviewed and records have been explicitly enabled.

## Administrator access foundation

Migration `0002_admin_access_foundation.sql` adds administrator accounts, opaque session-token digests, and append-only audit-event storage. It deliberately creates **no default administrator** and exposes no public sign-up route.

The initial role vocabulary is `platform_admin`, `directory_manager`, `verifier`, and `auditor`. These role labels are data constraints only: server-side permission checks, secure login/session handling, controlled first-admin provisioning, CSRF protection, rate limiting, and audited administration routes have **not yet been implemented**. Do not treat the database schema as a working authentication system.

See [the administrator access design](../docs/admin-access-design.md) for the permission model and security requirements.

## Current limitations

- Public directory endpoints are read-only; there are no administration or verification write routes.
- Administrator schema exists, but authentication, role enforcement, session handling, rate limiting, CORS policy and audit-event application integration are not implemented.
- The API does not accept or process complaints.
- CI uses a disposable PostgreSQL database. No user database has been migrated and no live deployment or live data testing has taken place.
