# ID-X Go API

This service is the first backend slice for the Stage 1 public directory. It is read-only: it does not create or edit directory records, accept complaints, upload evidence, or contact agencies.

## Requirements

- Go 1.23+
- PostgreSQL 15+
- The ID-X directory migration applied to a development database

## Run locally

From the repository root:

```powershell
$env:DATABASE_URL="postgres://USER:PASSWORD@HOST:5432/DATABASE?sslmode=require"
$env:PORT="8080"
cd backend
go mod tidy
go run ./cmd/api
```

Do not commit database credentials. Use a local development database and keep secrets in environment variables.

## Endpoints

- `GET /healthz` — process liveness; does not query the database.
- `GET /readyz` — database readiness.
- `GET /api/v1/agencies` — enabled agencies with verified records and approved source records.
- `GET /api/v1/agencies/{agencyID}/commands` — enabled, verified commands with approved source records.
- `GET /api/v1/officers?agency_id={uuid}&jurisdiction_id={uuid}&q={name}` — publicly listed, verified officers with approved source records. Results are limited to 50.

Directory responses deliberately omit service numbers, internal notes, evidence and other restricted fields. Empty directory results are expected until authoritative sources have been reviewed and records have been explicitly enabled.

## Current limitations

- Read-only endpoints only; there are no administration or verification write routes.
- Authentication, role-based administration, rate limiting, CORS policy and audit-event persistence are not implemented yet.
- The API does not accept or process complaints.
- The database migration has not been applied to a live or development database as part of this work.
