# ID-X System Architecture

**Status:** Architecture baseline for the current prototype and first backend implementation. This document distinguishes implemented components from planned capabilities; it is not a claim that the platform is production-ready.

## 1. Purpose and system boundaries

ID-X is a citizen-facing officer-identification and public-accountability platform, initially focused on Nigeria. It is intended to help people:

- Find public enforcement personnel and agencies only where records have been verified and explicitly published.
- Record an encounter even when an officer's name, service number, or visible identification is unavailable.
- Submit a complaint through an appropriately protected workflow and receive a private reference.
- Follow referral and officially confirmed outcomes when those workflows are implemented.

ID-X is an information, documentation, and case-routing platform. It is not an emergency dispatch service, investigative authority, criminal court, or disciplinary body. An allegation is not a finding of guilt. Only an authorised institution can investigate and impose sanctions.

## 2. Architecture at a glance

The intended system is divided into the following logical areas:

1. **Public web experience** — landing page, safety information, public agency/officer directory, and citizen-facing encounter/reporting journeys.
2. **HTTP API** — Go service that validates requests, applies access rules, coordinates business workflows, and returns public or authorised data.
3. **PostgreSQL data layer** — authoritative persistence for directory records, jurisdictions, sources, verification history, administrator accounts/sessions, audit events, and (in a later stage) complaint/case metadata.
4. **Administrator workspace** — same-origin dashboard served by the Go API for authorised directory submissions, independent verification, and explicit publication.
5. **Evidence and privacy services (planned)** — restricted evidence storage, metadata minimisation, retention/deletion, access auditing, and incident response.
6. **External institutional routing (planned)** — controlled referral and follow-up with agency commands or legally authorised oversight bodies. No integration should be represented as active until it exists and is verified.

### Current implementation versus target architecture

| Area | Current state |
| --- | --- |
| Go HTTP API | Implemented for health, public directory reads, and administrator workflows. |
| PostgreSQL migrations | Implemented with numbered SQL migrations, checksums, transaction handling, and advisory locking. |
| Public directory | Read-only search and filtering by agency, state, LGA, command, and officer name are implemented; only verified, explicitly published records are returned. Verified state/FCT and LGA reference data is imported. |
| Administrator workspace | Served at `/admin`; directory login, queues, submission/review/publication controls, and a role-aware complaint workspace are implemented. Complaint details, separate contact access, and audit history are exposed according to server-enforced roles. |
| Complaint intake and case tracking | Gated backend intake and status-only lookup are implemented but disabled by default. The public report/status screens and role-aware `/admin` complaint workspace are connected. PostgreSQL-backed distributed rate limits protect both public complaint endpoints. Evidence storage and agency referral are not implemented. An empty, versioned retention-policy registry, protected legal holds, and a minimal privacy-request register are implemented; no retention schedule is active and no automated deletion exists. |
| Evidence upload/storage | Not implemented. Selecting a file in the prototype does not upload it. |
| Agency referral and outcomes | Not implemented as a live integration. |
| Production deployment | Not performed. No live user database has been migrated and no live data testing has taken place. |

## 3. Technology and repository structure

The current backend is written in **Go 1.23+** and uses **PostgreSQL 15+**. The PostgreSQL driver is pgx. Password hashing uses Argon2id through the Go crypto library.

Important repository areas:

- `backend/` — Go API, migration runner, administrator bootstrap command, tests, and backend setup instructions.
- `backend/cmd/api/` — HTTP API entry point.
- `backend/cmd/migrate/` — numbered SQL migration runner.
- `backend/cmd/admin-bootstrap/` — one-time first-administrator provisioning command.
- `database/migrations/` — ordered SQL schema migrations.
- `docs/` — architecture, administrator access design, and other engineering/security documentation.
- Root-level prototype web assets — current static citizen-facing prototype. The exact frontend structure may evolve as the public application is implemented.

The Go service embeds and serves the administrator web assets on the API origin. This keeps cookie-authenticated administrator requests same-origin.

## 4. Main application areas

### 4.1 Public directory

The directory data model is designed around:

- Agencies and their commands/units.
- Jurisdictions and their hierarchy (country, state/FCT, and LGA levels as applicable).
- Officer records and official identifiers.
- Supporting source records.
- Verification history and publication state.

Public read endpoints currently include:

- `GET /api/v1/jurisdictions/states` and `GET /api/v1/jurisdictions/states/{stateID}/lgas`
- `GET /api/v1/agencies`
- `GET /api/v1/agencies/{agencyID}/commands`
- `GET /api/v1/officers?agency_id={uuid}&jurisdiction_id={uuid}&command_id={uuid}&q={name}` — public directory search; state filters include officers assigned to child LGAs.

Public responses are deliberately restricted. They return only enabled, verified, publicly listed records backed by approved sources; sensitive identifiers, internal notes, evidence, and restricted fields must not be exposed. The landing-page directory filters by agency, state, LGA, command, and officer name; selecting a state includes officers assigned to its child LGAs. Results are capped at 50 per search. The static public page uses same-origin `/api/v1` requests, so deployment must route those paths to the Go API; this routing and live hosting have not yet been configured.

New submissions fail closed: they are not automatically verified, enabled, or publicly visible.

### 4.2 Administrator workspace and directory governance

The administrator interface is available at `/admin` on the Go API origin. Its current responsibilities are:

- Authenticate existing administrators; there is no public administrator sign-up.
- Apply server-side role checks with deny-by-default behaviour.
- Submit supporting sources, agencies, commands, and officers.
- Place submissions in independent review queues.
- Prevent a submitter from approving their own submission.
- Keep verification separate from publication.
- Allow publication only to authorised roles and only after source/parent eligibility checks.
- Record administrative actions in the audit trail.

The initial role model is:

| Role | Intended responsibility |
| --- | --- |
| `platform_admin` | Platform configuration and high-privilege administration. |
| `directory_manager` | Prepare and submit directory records; cannot self-approve. |
| `verifier` | Independently review source material and submitted records. |
| `auditor` | Review permitted audit and administrative history without write authority or complaint-content access. |
| `case_manager` | Review complaint content and move a received case into ID-X review; cannot access reporter contact details. |
| `privacy_officer` | Access confidential reporter contact details only with a recorded reason; cannot read complaint narrative. |

The server, not the browser, is authoritative for permissions. Hiding a button in the UI is not an access-control mechanism. Complaint endpoints apply separate case-manager, privacy-officer, auditor, and platform-admin permissions. Additional scoped accounts are provisioned through the audited operator-only `go run ./cmd/admin-provision` command; no account-management UI exists yet.

### 4.3 Citizen encounter and complaint journeys

The public page includes a draft citizen safety guide and a local-only encounter-note download. The guide is based on the Police Act 2020 and official constitutional/agency references, clearly limits Police Act claims to police-specific procedures, and remains subject to qualified Nigerian legal review. The encounter-note tool downloads a plain-text file locally; it does not use local storage, transmit content, create a case reference, or contact an agency. See `docs/citizen-safety-guidance.md` for the source register and review checklist.

The public report form is connected to the feature-gated complaint API. It loads verified agency and jurisdiction selectors, supports Other/Not sure agency choices, and allows reports without an officer name or service number. On successful acceptance it displays the private case reference once; the case-status form sends that reference in a JSON POST body and displays only public status events. No report is accepted while the API is disabled. Evidence selection remains disabled.

The backend exposes a feature-gated complaint API:
- `POST /api/v1/complaints` accepts anonymous or confidential reports, including cases where officer identification is unavailable or partial.
- `POST /api/v1/complaints/status` accepts the case reference in a JSON body (not a URL) and returns only the current status and public status events.

The API is disabled by default and requires `ID_X_COMPLAINT_INTAKE_ENABLED=true` plus a base64-encoded 32-byte `ID_X_COMPLAINT_ENCRYPTION_KEY`. It validates selected agencies and jurisdictions against verified/published reference data. Narrative, officer details, landmark, road/checkpoint/station details, consented witness details, alternate agency labels, and confidential contact data are AES-256-GCM encrypted; contact data is stored separately. The database stores whether the reporter confirmed witness consent and rejects witness ciphertext without that confirmation. The raw, high-entropy case reference is returned once; only its SHA-256 hash is stored. Responses are marked no-store.

The anonymous path does not request contact details and does not create a confidential-contact row. Anonymous reporting is not promised to be absolutely untraceable because infrastructure may process connection metadata. The application does not store raw IP addresses or create a hidden identity lookup. Any future abuse fingerprinting must be disclosed and have an approved retention/access policy.

Role-restricted case review and separately audited contact access are now implemented as API endpoints: case managers can read complaint content but not contacts; privacy officers can read contact data only with a reason code; auditors can read the audit trail; platform admins can access both with a reason for contact access. Status can only move from `received` to `under_review` with a fixed public message. Referral and outcome states remain unavailable until official delivery/confirmation workflows exist. The `/admin` complaint workspace and public report/status screens are connected. Remaining work includes privacy/retention and disclosure review, remaining abuse/idempotency controls, MFA/account recovery, secure evidence storage, verified agency referral, independent security testing, and qualified Nigerian legal/privacy review before live use. The API is not ready for public/production use.

### 4.4 Evidence handling (planned)

Evidence upload is not implemented. When designed, it must use private storage and short-lived, authorised access rather than public file URLs. The implementation must address:

- File type and size validation, malware scanning, and safe processing.
- Encryption in transit and at rest.
- Access controls and audit events for view, download, and export.
- Evidence integrity metadata and chain-of-custody procedures appropriate to the product's role.
- Retention, deletion, backup, and incident-response policies.
- Separation of raw evidence from public directory data and public pages.

## 5. Data architecture and integrity

PostgreSQL is the source of truth for implemented backend data. Schema changes are delivered as ordered SQL migration files, including `0004_complaint_intake_foundation.sql` for encrypted complaint records and status/audit history.

The migration runner:

- Applies numbered migrations in order.
- Records migration versions and SHA-256 checksums.
- Uses a PostgreSQL advisory lock to avoid concurrent migration runs.
- Applies each migration and its ledger record transactionally.
- Rejects edits to migrations that have already been applied; changes must be added as a new migration.

Integration tests use a disposable PostgreSQL database. Never point migration tests at a production or valuable database.

The directory's trust model is **source → submission → independent review → explicit publication**. Verification and publication are separate decisions. Parent eligibility is checked again by the API/database when publishing dependent records.

The reviewed Nigeria state/LGA reference hierarchy is imported by migration `0003_nigeria_jurisdictions.sql`: 37 state/FCT rows and 774 LGA rows. Per-state LGA counts were cross-checked against INEC's published State Offices & RECs directory. The public selector endpoints return only verified jurisdictions backed by approved sources. Data attribution, licensing, and validation details are in `docs/nigeria-jurisdiction-data.md`.

## 6. Security architecture

Implemented administrator controls include:

- Argon2id password hashing.
- Cryptographically random opaque session tokens; only token digests are stored.
- SameSite session cookies and Secure cookies by default.
- Strict configured Origin checks and CSRF validation for state-changing requests.
- Database-backed failed-login lockout.
- Server-side role middleware with deny-by-default access.
- Transactional audit events for relevant administrative operations.
- No default administrator and no public administrator registration; initial provisioning is a one-time CLI operation.

Complaint fields are encrypted at application level with AES-256-GCM when the gated intake is enabled; missing keys fail closed. Complaint submission and status lookup use PostgreSQL-backed atomic fixed-window counters shared across API instances. The limiter HMACs a normalised direct-peer address with a dedicated 32-byte secret; it stores no raw IP address, ignores forwarded headers, groups IPv6 clients by /64, and expires bucket rows after 30 minutes. Policies are 5 submissions and 30 status lookups per 15-minute window per pseudonymous network fingerprint. If the limiter database operation fails, the endpoint fails closed. Behind a reverse proxy, all clients may share the proxy peer's bucket until trusted-proxy handling is explicitly designed and configured. These controls are an implementation foundation, not a completed production security review. A database governance foundation now records retention-policy approvals, legal holds, and data-subject requests, but it does not activate retention periods or perform deletion. Outstanding work includes a legally reviewed privacy notice and retention schedule, an authorised deletion/anonymisation workflow, abuse/idempotency controls, MFA, account recovery, session-management/revocation workflows, stronger operational alerting, independent security testing, and reviewed backup/restore and incident-response procedures.

Secrets and credentials must be supplied through environment configuration or a secrets manager, never committed to the repository. Use a dedicated disposable development database for local migration and integration testing.

## 7. Privacy, fairness, and governance

Privacy and due process are architectural requirements, not optional UI copy:

- Minimise personal data and separate reporter identity from complaint content.
- Restrict and audit privileged access to identity data, evidence, and security metadata.
- Do not publish home addresses, private phone numbers, family details, reporter identities, witness contact details, or raw evidence.
- Do not publish allegations as findings or create public misconduct rankings.
- Provide correction/challenge routes for inaccurate directory records.
- Publish only lawfully disclosable, officially confirmed outcomes after due process and review.
- Define retention, deletion, lawful basis, access rights, and disclosure processes with qualified Nigerian legal/privacy advice before live reporting.
- Do not ask citizens to confront officers or put themselves at risk to collect evidence.

## 8. API and request-flow principles

All request paths should follow this order:

1. Parse and validate input at the HTTP boundary.
2. Authenticate the caller where required.
3. Authorise the requested action on the server.
4. Apply domain rules and state-transition checks.
5. Read/write through the persistence layer using parameterised database operations and transactions where consistency requires them.
6. Record the required audit event in the same transaction as the protected state change.
7. Return only fields the caller is permitted to see.

Public directory reads are intentionally narrower than administrator operations. Future complaint endpoints must use separate permissions and data-access boundaries; an agency case handler must not automatically gain access to reporter identity or platform security logs.

## 9. Testing and delivery

The backend supports:

```powershell
cd backend
go test ./...
go vet ./...
```

PostgreSQL integration tests run when `ID_X_TEST_DATABASE_URL` points to a disposable database. GitHub Actions provisions a temporary PostgreSQL service for backend/migration CI.

Changes should be delivered in focused branches and pull requests. Review the diff and test results, wait for required checks to pass, then merge. Documentation must be updated when architecture, endpoints, security boundaries, or implementation status changes.

No live database migration, production deployment, or live complaint testing has been performed.

## 10. Roadmap and architectural sequence

1. **Stage 1 directory foundations are implemented:** verified jurisdiction reference data, public search/filtering by agency, state, LGA, command, and officer name, plus administrator verification and publication workflows.
2. **Stage 2 citizen protection:** a draft safety guide and local-only post-event note download are implemented; qualified Nigerian legal review and agency-specific law checks remain mandatory before live use.
3. **Stage 3 complaint management:** encrypted, feature-gated intake, status-only reference lookup, public report/status screens, role-restricted case review/contact access, and PostgreSQL-backed distributed rate limiting are implemented. Next: implement a reviewed privacy-request and deletion workflow on top of the new governance schema, then complete remaining abuse controls, private evidence handling, and controlled referral.
4. **Stage 4 accountability:** add authorised agency workspaces, case status/outcome workflows, and privacy-protected aggregate transparency.
5. **Before live use:** complete MFA, account recovery, privacy/retention and disclosure review, remaining abuse controls, evidence/referral safeguards, operational controls, backup/restore drills, independent security review, and qualified Nigerian legal/privacy review.

Architecture status should be revised as implementation changes. Planned capabilities must remain labelled as planned until code, tests, and operational controls demonstrate they exist.


### Privacy request controls

Migration `0009_complaint_privacy_request_workflow.sql` adds immutable request identity, constrained status/verification transitions, and append-only administrative request-event history. Erasure approval is automatically paused when a complaint has an active legal hold. These controls do not delete or alter complaint data and do not constitute a complete data-subject request service. Requester identity and supporting correspondence remain outside the administrative register in separately protected channels. No retention schedule is active and complaint intake remains disabled.
