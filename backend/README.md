# ID-X Go API

This service provides the Stage 1 public directory API and a feature-gated complaint-intake API. Directory endpoints are read-only; the public report and case-status forms are connected but intake is disabled by default. A feature-gated multipart evidence upload endpoint is connected to the citizen evidence picker; role-restricted audited evidence listing/download is available in the administrator workspace. Agency referral is not implemented.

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

PostgreSQL integration tests run when `ID_X_TEST_DATABASE_URL` is set. They apply migrations to the supplied database, run the migration command twice, and verify directory seed state, administrator access constraints, encrypted anonymous/confidential complaint intake, and status-only case lookup. The test database must be disposable: the migration test expects a fresh database and creates project tables, then verifies encrypted anonymous/confidential intake and status-only lookup.

GitHub Actions checks the public JavaScript syntax when root web assets change, and provisions a temporary PostgreSQL 16 service to run Go unit/integration tests plus `go vet` on backend, migration, or public asset changes.

## Endpoints

- `GET /healthz` — process liveness; does not query the database.
- `GET /readyz` — database readiness.
- `GET /api/v1/agencies` — enabled agencies with verified records and approved source records.
- `GET /api/v1/jurisdictions/states` — verified Nigerian states and the FCT with approved source records.
- `GET /api/v1/jurisdictions/states/{stateID}/lgas` — verified LGAs for one verified state/FCT.
- `GET /api/v1/agencies/{agencyID}/commands` — enabled, verified commands with approved source records.
- `GET /api/v1/officers?agency_id={uuid}&jurisdiction_id={uuid}&command_id={uuid}&q={name}` — publicly listed, verified officers with approved source records. State filters include officers assigned to child LGAs; LGA filters match that LGA. Results are limited to 50.
- `POST /api/v1/admin/sources` — directory managers submit a source for review.
- `POST /api/v1/admin/agencies` — directory managers submit an agency linked to a pending source.
- `GET /api/v1/admin/agencies/review-queue` — verifiers view pending agency submissions.
- `POST /api/v1/admin/agencies/{agencyID}/review` — a different administrator with the verifier role approves or rejects the source and agency record.
- `POST /api/v1/admin/agencies/{agencyID}/publish` — directory managers publish an agency only after successful verification.
- `POST /api/v1/admin/commands` and `POST /api/v1/admin/officers` — submit command and officer records linked to pending sources.
- `GET /api/v1/admin/commands/review-queue` and `GET /api/v1/admin/officers/review-queue` — verifiers inspect pending records.
- `POST /api/v1/admin/commands/{commandID}/review` and `POST /api/v1/admin/officers/{officerID}/review` — independent verification decisions.
- `POST /api/v1/admin/commands/{commandID}/publish` and `POST /api/v1/admin/officers/{officerID}/publish` — publish verified records after agency publication.
- `GET /api/v1/admin/agencies/publication-queue`, `GET /api/v1/admin/commands/publication-queue`, and `GET /api/v1/admin/officers/publication-queue` — platform administrators and directory managers list verified, source-approved records awaiting publication; commands and officers are eligible only after their parent agency is published.
- `GET /api/v1/admin/dashboard/summary` — role-protected aggregate counts for pending, verified-but-unpublished, and published records.

Directory responses deliberately omit service numbers, internal notes, evidence and other restricted fields. Empty directory results are expected until authoritative sources have been reviewed and records have been explicitly enabled.

## Administrator workspace

The Go API serves the administrator interface at `/admin` from embedded assets on the same origin as the API. It uses the existing administrator session cookies, reads the CSRF cookie only to send the required request header, and never stores passwords or session tokens in browser storage. The dashboard shows aggregate counts, role-aware agency/command/officer review queues, separate publication queues, and submission forms for supporting sources, agencies, commands, and officers. Submission forms are visible only to platform administrators and directory managers. The forms load published agencies and commands for parent selection and verified state/LGA selectors for jurisdiction assignment. Jurisdiction remains optional; selecting only a state assigns the state, while selecting an LGA assigns the more specific LGA. Approve/reject actions are available to verifiers and platform administrators; publish actions are available only to directory managers and platform administrators. Each state-changing action is confirmed in the browser where appropriate and recorded by the existing transactional audit API. It does not provide public administrator registration.

Publication queues include only verified records whose supporting source has been approved. Commands and officers are withheld until their parent agency is already published. Publishing a record is separate from verification, and all publish endpoints re-check eligibility in the database before changing public visibility. Serve the page from the API origin (the included Go server does this at `/admin`) so the strict same-origin cookie policy is preserved.

## Administrator access foundation

Migration `0002_admin_access_foundation.sql` adds administrator accounts, opaque session-token digests, and append-only audit-event storage. It deliberately creates **no default administrator** and exposes no public sign-up route.

The role vocabulary is `platform_admin`, `directory_manager`, `verifier`, `auditor`, `case_manager`, and `privacy_officer`. `case_manager` can review complaint content and move a received case into ID-X review, but cannot read reporter contact details. `privacy_officer` can access confidential contact details only with a recorded reason. `auditor` can inspect complaint access history without reading complaint content. The API now provides administrator login, logout, session lookup, Argon2id password verification, opaque random sessions (only SHA-256 token digests are stored), strict SameSite cookies, Origin checks, CSRF double-submit validation backed by the stored CSRF digest, database-backed failed-login lockout, and a reusable deny-by-default role middleware. Audit inserts are part of the login transaction.

There is no public administrator sign-up. After applying migrations to a dedicated development database, provision the first administrator exactly once from the backend directory:

```powershell
$env:ADMIN_EMAIL="admin@example.org"
$env:ADMIN_PASSWORD="use-a-long-unique-password"
go run ./cmd/admin-bootstrap
go run ./cmd/api
```


Additional scoped administrators are provisioned by an operator from the backend directory. The command requires an existing active platform administrator as the recorded creator:

```powershell
$env:ADMIN_PROVISIONED_BY_EMAIL="admin@example.org"
$env:ADMIN_EMAIL="case.manager@example.org"
$env:ADMIN_PASSWORD="a-long-unique-password"
$env:ADMIN_ROLE="case_manager"
go run ./cmd/admin-provision
Remove-Item Env:ADMIN_PASSWORD
```

`ADMIN_ROLE` may be `directory_manager`, `verifier`, `auditor`, `case_manager`, or `privacy_officer`; the CLI cannot create another `platform_admin`. It records the provisioning action in the admin audit log. This is an operator-only command: access to `DATABASE_URL` is privileged, and credentials must be delivered through an approved secure channel. There is not yet an administrator account-management UI or account-recovery flow.

Set `APP_ORIGIN` to the exact browser origin (for example `https://id-x.example.org`). Secure cookies are enabled by default. For local HTTP-only development, explicitly set `AUTH_COOKIE_SECURE=false`; never do this in production. The bootstrap command refuses to run if any administrator already exists and writes an audit event.

Endpoints: `POST /api/v1/admin/login`, `POST /api/v1/admin/logout`, and `GET /api/v1/admin/me`. Login returns the CSRF header name; state-changing requests must send the readable CSRF cookie value in `X-ID-X-CSRF-Token` and the exact configured Origin. Role-protected agency, command, and officer submission/review/publication endpoints are available under `/api/v1/admin/`. The dashboard summary is available at `GET /api/v1/admin/dashboard/summary`. Complaint administration endpoints are `GET /api/v1/admin/complaints/review-queue`, `GET /api/v1/admin/complaints/{complaintID}`, `POST /api/v1/admin/complaints/{complaintID}/status`, `POST /api/v1/admin/complaints/{complaintID}/contact`, and `GET /api/v1/admin/complaints/{complaintID}/audit`. The `/admin` browser dashboard now includes a role-aware complaint workspace for queue review, case details, contact access, and audit history.

See [the administrator access design](../docs/admin-access-design.md) for the permission model and remaining security requirements.


## Complaint intake foundation

Migration `0004_complaint_intake_foundation.sql` adds private complaint records, separately encrypted confidential reporter contacts, append-only status events, and append-only complaint audit events. Migration `0006_complaint_location_witness_details.sql` adds encrypted road/checkpoint/station details, encrypted witness details, and a database-enforced witness-consent confirmation. Migration `0008_complaint_privacy_retention_foundation.sql` adds the empty retention-policy registry, legal holds, and minimal privacy-request register.

The API exposes:
- `POST /api/v1/complaints` — JSON anonymous/confidential report intake, including reports where officer identification is unavailable or partial.
- `POST /api/v1/complaints/status` — JSON body containing the case reference; returns status and public timeline only. The reference is kept out of the URL and the response is marked no-store.

The intake is **disabled by default**. To enable it for isolated local development, configure:
- `ID_X_COMPLAINT_INTAKE_ENABLED=true`
- `ID_X_COMPLAINT_ENCRYPTION_KEY` — base64-encoded 32-byte AES-256 key material.
- `ID_X_RATE_LIMIT_HMAC_KEY` — a separate base64-encoded 32-byte HMAC key used to pseudonymise direct-peer network addresses for distributed rate-limit buckets. Required whenever complaint intake is enabled; never reuse the encryption key.

Evidence encryption has a separate, opt-in configuration gate:
- `ID_X_EVIDENCE_STORAGE_ENABLED=true` — explicitly enables the encrypted evidence processor. Upload still requires complaint intake to be enabled separately.
- Legacy single-key mode: `ID_X_EVIDENCE_ENCRYPTION_KEY` (base64-encoded 32-byte key) and `ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION` (positive version).
- Rotation/keyring mode: `ID_X_EVIDENCE_ENCRYPTION_KEYS` (JSON object mapping 1–32 distinct positive version strings to base64-encoded 32-byte keys) and `ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION` (must be the highest configured version). Do not set the legacy single-key variables in keyring mode. Every key must differ from the complaint encryption and rate-limit HMAC keys.
- `ID_X_EVIDENCE_STORAGE_BACKEND` — `filesystem` (default) or `s3`. The filesystem backend requires the two private roots below. The S3 backend uses separate buckets and does not require filesystem roots.
- `ID_X_EVIDENCE_QUARANTINE_ROOT` — absolute private directory for encrypted pending/rejected evidence when using the filesystem backend.
- `ID_X_EVIDENCE_CLEAN_ROOT` — separate, non-overlapping absolute private directory for encrypted clean evidence when using the filesystem backend.
- `ID_X_EVIDENCE_S3_ENDPOINT` — HTTPS origin for an S3-compatible service (HTTP is permitted only for loopback development endpoints).
- `ID_X_EVIDENCE_S3_REGION` — signing region.
- `ID_X_EVIDENCE_S3_QUARANTINE_BUCKET` and `ID_X_EVIDENCE_S3_CLEAN_BUCKET` — distinct, pre-created private buckets; startup checks access to both.
- `ID_X_EVIDENCE_S3_ACCESS_KEY` and `ID_X_EVIDENCE_S3_SECRET_KEY` — dedicated credentials with only the bucket/object permissions needed by ID-X.
- `ID_X_EVIDENCE_CLAMAV_ADDRESS` — private/loopback IP and TCP port for clamd; public addresses and DNS names are rejected.
- `ID_X_EVIDENCE_SCANNER_TIMEOUT_SECONDS` — optional scanner timeout from 1 to 120 seconds; defaults to 30 seconds.
- `ID_X_EVIDENCE_CLAMAV_MAX_SIGNATURE_AGE_HOURS` — maximum accepted ClamAV database build age from 1 to 720 hours; defaults to 48 hours.

Before each scan, clamd must answer `SELFCHECK` with a current-database confirmation and `VERSION` with a parseable database build timestamp no older than the configured maximum age. Enable `EnableSelfCheckCommand yes` and `EnableVersionCommand yes` in `clamd.conf`. Stale, malformed, future-dated, unavailable, or disabled freshness responses fail closed and leave evidence pending. Keep clamd on a private network and use FreshClam or another supported updater; ID-X does not fetch signature databases.

The evidence package now includes chunked AES-256-GCM encryption with a random nonce and authenticated data for each chunk, plus an authenticated footer binding the plaintext size, chunk count, and SHA-256 digest. Migration `0011_evidence_encryption_key_version.sql` adds the key-version column. The API can use either separate encrypted filesystem stores or separate encrypted S3-compatible quarantine/clean buckets. The S3 adapter uses path-style addressing, HTTPS endpoints, startup bucket-access checks, and private temporary spooling for bounded uploads. The application encrypts bytes before they reach the object store; no public object URLs are generated. Versioned keyrings retain old keys for decryption while new writes use the highest active version. Evidence promotion copies authenticated ciphertext without re-encrypting it, so the manifest's original key version remains accurate. Downloads and retry scans require the manifest key version to exist with identical key material in both configured stores. API startup checks every live evidence manifest version and fails if any required key is missing. The adapter does not provision a bucket, enforce its public-access policy, configure versioning, or create backups. A self-hosted S3-compatible service can be used without selecting a paid cloud provider. Uploads still require `ID_X_COMPLAINT_INTAKE_ENABLED=true`, complaint encryption, and the separate rate-limit HMAC key. Keep both gates disabled during development unless using synthetic test files. The route is `POST /api/v1/complaints/evidence` with multipart fields in order: `case_reference`, then one `file`. The case reference is in the request body, never the URL. Limits are five files and 100 MiB total per complaint. Clean files receive a manifest status of clean; infected files remain rejected in encrypted quarantine; scanner errors remain pending in encrypted quarantine. A background worker checks up to 25 due pending scans every minute with PostgreSQL advisory locks. Failures use bounded exponential backoff (one minute to one hour), are recorded in the system audit trail, and stop automatic retries after 1,000 attempts for manual review. Migration `0012_evidence_scan_retry_schedule.sql` stores retry count and next-attempt time. Role-restricted evidence retrieval is now implemented in the administrator API: `GET /api/v1/admin/complaints/{complaintID}/evidence` lists metadata and scan state; `GET /api/v1/admin/complaints/{complaintID}/evidence/{evidenceID}` downloads only clean evidence. Both routes are limited to `case_manager` and `platform_admin`; auditor and privacy-officer roles do not receive evidence access. Listing and download attempts are recorded in both complaint and administrator audit trails, and access fails closed if audit persistence fails. Downloads are first decrypted into a private 0600 temporary spool, with the complete authenticated encrypted stream, SHA-256 digest, size, and media type checked against the manifest before any response bytes are sent. Storage keys and raw digests are never returned. A storage adapter is now available for S3-compatible object storage, but no S3 service or bucket has been provisioned or connected. Keyring rotation is supported in code, but no production key rotation has been performed. Production bucket policy (block public access), least-privilege credentials, versioning, backup/restore, key escrow/rotation, signature freshness monitoring, retention and deletion remain outstanding. The filesystem adapter remains a single-host development option.

Example PowerShell key generation for a local test session:

```powershell
$bytes = New-Object byte[] 32
$rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
$rng.GetBytes($bytes)
$env:ID_X_COMPLAINT_ENCRYPTION_KEY = [Convert]::ToBase64String($bytes)
$rng.Dispose()
$env:ID_X_COMPLAINT_INTAKE_ENABLED = "true"
```

Generate `ID_X_RATE_LIMIT_HMAC_KEY` independently using the same 32-byte random-key procedure, but set the result in that separate environment variable. The application rejects reusing the complaint encryption key. Never commit, log, or share either key. If intake is enabled without both valid, distinct keys, API startup fails. The handler uses AES-256-GCM with complaint ID and field name bound as authenticated data. Confidential contact information is encrypted in a separate table. The raw case reference is returned once; only its SHA-256 hash is stored.

The public report form now calls these endpoints when intake is enabled. It loads verified agency and jurisdiction selectors, permits Other/Not sure agency choices, and does not require an officer identifier. The reporter receives a case reference only after a successful response; the case-status form sends that reference in a JSON POST body. Both endpoints require `Content-Type: application/json` and reject unknown request fields. The `/admin` case workspace and role-restricted contact-decryption workflow are implemented. PostgreSQL-backed distributed rate limiting now protects complaint submission (5 per 15 minutes) and status lookup (30 per 15 minutes) across API instances. It stores only short-lived HMAC fingerprints and counters, ignores forwarded headers, and fails closed if the limiter database operation fails. Behind a reverse proxy, all users may share the proxy's bucket until trusted-proxy handling is explicitly configured. The citizen form keeps files local until a report is accepted, then uploads selected files one at a time to the feature-gated evidence endpoint. Upload responses show pending, clean, or rejected scan outcomes; failed uploads remain local for retry. The administrator case detail shows scan state and offers downloads only for clean files to case managers/platform administrators. Abuse review/idempotency, approved retention schedules, actual retention/deletion execution, and agency referral remain outstanding. A platform-admin-only `POST /api/v1/admin/retention/dry-run` preview is available; it records an append-only aggregate review, excludes active legal holds and unresolved privacy requests from candidate counts, and never deletes or changes complaint data. All seven categories remain without an approved policy by default. Append-only audit/status history and evidence-manifest safeguards mean several categories are not purgeable until a separately reviewed archival/tombstone workflow exists. Do not enable the endpoint for public/production use until these controls and qualified Nigerian privacy/legal review are complete. Anonymous reports are not advertised as absolutely untraceable; infrastructure logs may process connection metadata, and this API does not create a hidden identity lookup.

## Current limitations

- Public directory endpoints remain read-only; administrative writes are role-protected and audited.
- Administrator login/session endpoints, first-admin CLI provisioning, audited agency/command/officer submission and independent review, explicit publication gates, and a dashboard summary API are implemented. The browser-based administrator dashboard is available at `/admin`; verified-but-unpublished queue endpoints and publication controls, MFA, account recovery, session management UI, and a complete production security review remain outstanding.
- The complaint API and public report/status forms are implemented but intake is disabled by default. The `/admin` complaint workspace is role-aware and includes restricted evidence status/download controls. Encrypted road/checkpoint/station and consented witness details are supported. Distributed rate limiting, encrypted evidence storage, the opt-in upload endpoint, citizen-side upload/retry integration, ClamAV scanning, the pending-scan retry worker, and role-restricted audited evidence listing/download are implemented. Abuse review/idempotency, privacy/retention safeguards, and agency referral remain outstanding.
- CI uses a disposable PostgreSQL database. No user database has been migrated and no live deployment or live data testing has taken place.
