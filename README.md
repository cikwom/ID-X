# ID-X

**Know who is serving. Record what happened. Strengthen accountability.**

ID-X is a citizen-facing officer identification and public accountability platform, starting in Nigeria. It helps people find officially verified public enforcement personnel, document encounters even when an officer's identity is unavailable, submit complaints safely, and track referrals and outcomes.

ID-X is an accountability and case-routing platform. It does **not** replace an agency's statutory complaint process, conduct criminal investigations, determine guilt, or impose disciplinary sanctions.

## Product principles

1. **Identity clarity:** distinguish official, verified records from unverified or citizen-submitted information at every point. An unverified record must never be presented as a confirmed officer.
2. **Safe reporting:** support reports where the officer's name, service number, or visible ID is missing, hidden, refused, or unreadable.
3. **Fair process:** an allegation is not a finding of guilt. Provide appropriate review, response, correction, and appeal processes before publishing any adverse finding.
4. **Privacy by default:** protect complainants, witnesses, and officers' personal information. Never publish home addresses, private phone numbers, family details, or raw evidence.
5. **Traceability:** give each submitted report a reference, preserve an auditable status history, and make referral destinations and confirmed outcomes clear.
6. **Institutional routing:** route cases to the relevant agency command, headquarters, or legally authorised oversight body. ID-X can record referral and follow-up; only the authorised institution can investigate and sanction.
7. **Accessibility:** design for mobile devices, low bandwidth, clear language, and assistive technology.
8. **No invented verification:** verification must be based on documented, authorised sources and a recorded review process.

## Initial jurisdiction and agencies

The first rollout is Nigeria (the 36 states and the Federal Capital Territory), introduced in phases. International expansion is a later goal, not part of the first release.

The agency directory should be configurable and expandable. Initial candidate categories include:

- Nigeria Police Force
- Federal Road Safety Corps (FRSC)
- Vehicle Inspection Officers / relevant state vehicle inspection services (VIO)
- Nigeria Security and Civil Defence Corps (NSCDC)
- Nigeria Customs Service
- Nigeria Immigration Service
- Other legally recognised public enforcement agencies

Agency names, mandates, complaint destinations, and contact routes must be checked against authoritative sources before being presented as official.

## Four programme stages

### Stage 1 — Officer identity and agency directory

- Search by agency, state, command, unit, name, and service number where available.
- Display verified officers and unverified records with unmistakable status labels.
- Record the source, reviewer, date, and scope of each verification.
- Support agency, command, state, LGA, and posting relationships.
- Provide a correction / challenge process for inaccurate records.
- Do not expose sensitive personal data or imply that an unverified match is confirmed.

### Stage 2 — Citizen protection and encounter guidance

- Plain-language know-your-rights and safe-encounter guidance, reviewed for Nigerian legal accuracy.
- A simple encounter log that can be completed after the event.
- A clear route for reporting when an officer's identity or service number is unavailable.
- Emergency guidance that directs people to appropriate emergency services; ID-X is not an emergency dispatch service.
- Safety warnings: do not put yourself at risk to collect evidence or confront an officer.

### Stage 3 — Complaint intake and case tracking

- Guided complaint intake with agency, state, LGA, landmark, location type, date, and approximate time.
- Optional officer name / service number / description, unit or vehicle details, witnesses, and evidence.
- Anonymous and confidential reporting options, subject to a clearly explained distinction and limitations.
- Secure evidence handling, restricted access, retention rules, and an audit trail.
- Referral to the appropriate agency command or authorised oversight body.
- A private case reference and status timeline for the complainant.
- Review for duplicates, abuse, threats, and potentially malicious submissions without treating an allegation as fact.

### Stage 4 — Accountability and transparency

- Role-restricted agency workspaces for authorised case handlers.
- Case assignment, acknowledgement, referral, response, and outcome tracking.
- Publish only lawfully disclosable, officially confirmed outcomes after due process and review.
- Aggregate statistics with privacy protections and safeguards against re-identification.
- Audit logs for access, edits, exports, and status changes.

## Complaint when an officer's ID is unavailable

A citizen must still be able to submit a report. The form should capture the information they can safely provide:

- Agency, if known (or "not sure")
- State and LGA
- Nearest landmark, road, checkpoint, station, office, or other location
- Date and approximate time
- Encounter type and what happened
- Officer description, only if remembered and safe to provide
- Unit / vehicle markings or registration, if safely observable
- Witness contact details, only with consent
- Optional photos, video, documents, or other supporting material

The platform should explain that these details may help an authorised agency identify the personnel on duty. Do not require a citizen to approach an officer, photograph them, or obtain an ID to proceed.

## Reporting identity, abuse prevention, and privacy safeguards

The product direction is to support **both anonymous and confidential reporting**.

- **Anonymous:** no account or direct identity details are required in the report. Follow-up may be limited if the reporter cannot be contacted.
- **Confidential:** the reporter can provide contact details for follow-up. Those details must be private, access-restricted, separated from ordinary case review, and never displayed publicly. Any identity verification must be proportionate and clearly explained.
- **Honest limits:** do not promise absolute anonymity if technical/security metadata, retention rules, or lawful process could make re-identification possible. Explain what is collected, why, who can access it, and for how long before submission.
- **No routine identity access:** agency staff and ordinary complaint handlers must not have unrestricted access to reporter identity or security logs. There must be no informal officer lookup or live identity reveal.
- **Exceptional disclosure:** identifying information may be disclosed only when legally authorised, necessary, proportionate, documented, and subject to defined independent privacy/legal review. A request or allegation of a false report alone is not sufficient.
- **Fair abuse controls:** use proportionate rate limits, spam and duplicate review, evidence integrity, and restricted audit logs. A good-faith mistake, incomplete report, or unsubstantiated allegation is not automatically a deliberately false report. Any adverse action requires evidence and fair process.
- **Legal review before launch:** qualified Nigerian privacy/legal review must define lawful basis, metadata, retention, disclosure thresholds, and oversight. Do not claim that police can simply track every anonymous reporter.

### Additional safeguards for reporter identity and abuse prevention

- **Technical metadata transparency:** limited technical/security metadata (for example, abuse-prevention logs) may be processed. Before submission, explain exactly what is collected, why, how long it is retained, who can access it, and the circumstances in which it may be disclosed.
- **No informal disclosure:** do not disclose reporter identity merely because an officer or agency asks informally. Any valid legal demand must be assessed and recorded.
- **Independent review:** where identifying information is held and disclosure is legally authorised, necessary, and proportionate, require a defined independent privacy/legal review and a documented decision.
- **Separation of duties:** ordinary complaint handlers must not casually access reporter identity or security logs. Restrict and log privileged access, and review those access records.
- **Good-faith protection:** mistakes, incomplete reports, and unsubstantiated allegations are not automatically deliberate false reports. Assess suspected fabrication using evidence and fair procedures.
- **Data minimisation:** avoid collecting more identifying data than is necessary for the stated reporting and safety purposes.

These safeguards are product requirements, not implemented controls. The exact metadata, retention periods, lawful disclosure workflow, and independent review authority require qualified Nigerian privacy/legal advice before live reporting launches.

## Trust, privacy, and governance requirements

Before live public launch, define and review:

- Nigerian data-protection and other applicable legal obligations.
- Lawful basis, purpose limitation, data minimisation, retention, deletion, and access rights.
- Security controls for accounts, uploads, encryption, backups, and staff access.
- Evidence integrity, access logs, incident response, and breach handling.
- Moderation, defamation risk, correction requests, malicious reports, and due-process safeguards.
- Agency onboarding and proof that an agency representative is authorised.
- Clear distinction between "submitted", "referred", "under review", and "officially determined" outcomes.

Do not launch public allegation pages or public officer misconduct rankings as part of the MVP.

## Initial build sequence

1. Establish the application architecture and local development instructions.
2. Build a polished, mobile-first public landing page and agency directory experience.
3. Add agency / jurisdiction data structures and verified vs. unverified record states.
4. Build the encounter report flow, including the no-ID path.
5. Add secure complaint references and private status tracking.
6. Add authorised agency case handling only after access controls and audit requirements are designed.
7. Add automated tests, accessibility checks, security review, and deployment readiness checks.

## Current application prototype

The front end is a static, mobile-responsive experience built with plain HTML, CSS, and JavaScript:

- Landing page and safety guidance, with legal review still required.
- Public officer directory search by published agency, state, LGA, command, and officer name; only verified and explicitly published records are displayed.
- Guided complaint form with known, partial, or unavailable officer identification.
- Verified agency selector plus Other / not listed and Not sure choices.
- Verified state/FCT and LGA selectors, with optional location fallback details.
- Encounter location, landmark, date/time, encrypted road/checkpoint/station details, optional officer/vehicle information, and consent-confirmed encrypted witness details.
- Anonymous or confidential reporting. Confidential contact is stored separately and access is restricted/audited.
- Private case reference displayed only after the API confirms acceptance, plus a status lookup that sends the reference in a JSON POST body.
- Complaint intake and evidence uploads remain disabled by default. The opt-in multipart evidence endpoint is wired to encrypted quarantine/clean storage, ClamAV scanning, the private evidence manifest, and system audit events. The citizen page keeps selected files local until the server accepts the report, then uploads each file individually; it requires a matching HTTP status, evidence ID, and scan state before clearing a local file. Pending, clean, and rejected states are shown, while failed or uncertain receipts remain local for retry. The admin workspace lists evidence scan states and offers downloads only for clean files to authorised case managers and platform administrators; listing and download are audited, and the complete encrypted stream is verified before bytes are served. A background worker retries up to 25 due objects per pass, using PostgreSQL advisory locks, bounded exponential backoff, and audited scan transitions. After 1,000 failed retry attempts, an item remains quarantined for manual review. The filesystem store is single-host only. An S3-compatible adapter is available for shared storage and now refuses buckets without versioning enabled, but no real service or bucket has been provisioned or operationally verified. The report form offers optional device-GPS capture after a user click, manual location provenance, device timezone capture, exact/approximate/unknown incident-time metadata, and manual coordinate entry without an external map provider. A geographic basemap/drag-to-place map remains deferred pending privacy review. Production storage policy verification, key rotation, retention/deletion, backup/restore, and agency referral remain outstanding.

The public officer directory and complaint forms call the Go API through same-origin `/api/v1` requests. Any deployment must route those paths to the API on the same origin (or provide an explicitly reviewed equivalent); no public hosting or live integration has been configured.

**Important:** the complaint API remains disabled by default and requires `ID_X_COMPLAINT_INTAKE_ENABLED=true` plus a valid 32-byte encryption key. While disabled, the form does not create a report or case reference. No live complaint has been submitted, no live database has been migrated, and no production deployment or legal/privacy review has been completed. The interface is not a substitute for emergency services or legal advice; do not enable public intake until the remaining security, operational, and qualified Nigerian legal/privacy reviews are complete.

## Stage 1 implementation progress

- [x] Draft PostgreSQL directory schema for agencies, commands, jurisdictions, officers, source records, official identifiers, and verification history.
- [x] Define fail-closed defaults: new agencies and commands are disabled and unverified; officer records are unverified and not publicly listed.
- [x] Document source review, verification, privacy, and application-layer security requirements.
- [x] Choose Go for the API runtime and scaffold the PostgreSQL-connected HTTP service.
- [x] Add read-only agency, command and officer directory endpoints that require enabled records and approved sources.
- [x] Add transactional numbered migration runner, checksum ledger, advisory locking, and disposable PostgreSQL CI integration tests.
- [x] Add administrator account, session-token digest, and append-only audit-event schema foundation (no default administrator).
- [x] Implement administrator login, Argon2id password verification, opaque sessions, CSRF/Origin checks, lockout, role middleware, and one-time audited first-admin provisioning.
- [x] Import reviewed Nigeria state/LGA reference data and add verified state/LGA selectors.
- [x] Build public officer directory search and filtering by agency, state, LGA, command, and officer name; expose only verified, explicitly published records.
- [x] Add role-protected, audited agency/source submission, independent verifier review, and explicit publication gating (API foundation).
- [x] Add role-protected, audited command and officer submission, independent verifier review, and explicit publication gates (API foundation).
- [x] Add role-protected aggregate dashboard summary API.
- [x] Build and serve the same-origin browser-based administrator dashboard UI with secure login, role-aware review queues, summary counts, and audited approve/reject actions.
- [x] Add separate verified-but-unpublished queues and audited publication controls for agencies, commands, and officers.
- [x] Add same-origin administrator forms for sources, agencies, commands, and officers, with published agency/command selectors.

The administrator schema is now backed by initial login/session endpoints and a one-time CLI bootstrap path. Agency, command, and officer submission routes are role-protected and audited. Independent verifiers cannot approve their own submissions, and records remain unpublished until a separate explicit publication action. A role-protected dashboard summary API provides pending, verified-but-unpublished, and published counts. The browser-based dashboard is served by the Go API at `/admin`, uses same-origin session cookies and CSRF protection, and supports role-aware agency/command/officer review queues plus separate publication queues. Verifiers can approve or reject; platform administrators and directory managers can publish verified records. Commands and officers enter the publication queue only after their parent agency is published. The reviewed Nigeria state/LGA reference hierarchy is imported: 37 states/FCT and 774 LGAs. Public API selectors expose only verified rows with approved source records. The public landing page now provides searchable officer records by agency, state, LGA, command, and name; it shows only published, verified entries and never exposes service numbers or private fields. See `docs/nigeria-jurisdiction-data.md` for attribution and validation details. See `backend/README.md` and `docs/admin-access-design.md` for setup and security boundaries. No user database has been migrated, and no live deployment or live data testing has been performed.

## Stage 2 implementation progress

- [x] Add a draft citizen safety guide based on the Nigeria Police Act 2020, constitutional rights, official FRSC information, and NHRC complaint information.
- [x] Clearly distinguish Police Act provisions from powers of FRSC, state VIO, and other agencies; do not generalise one agency's powers to another.
- [x] Add a post-event encounter-note download that stays in the browser and sends no data to ID-X.
- [ ] Obtain qualified Nigerian legal review and verify current laws and agency-specific procedures before public/live use.

See [docs/citizen-safety-guidance.md](docs/citizen-safety-guidance.md) for sources, scope limits, and the legal-review checklist. This guide is not lawyer-approved.

## Stage 3 implementation progress

- [x] Add a complaint schema with encrypted narrative/officer/landmark fields, a separate confidential-contact table, case status events, and append-only complaint audit events.
- [x] Add a gated complaint intake API for anonymous and confidential reports, including reports where officer identification is unavailable or partial.
- [x] Generate a high-entropy case reference, store only its hash, and provide a status-only lookup that does not reveal complaint content.
- [x] Keep complaint intake disabled by default; enabling it requires a separate environment flag and a 32-byte encryption key.
- [x] Connect the public report form to the feature-gated API and add the reporter's private case-reference/status experience.
- [x] Encrypt road/checkpoint/station details and consented witness information; persist the witness-consent confirmation.
- [x] Add role-restricted case review, separately audited confidential-contact access, and append-only case access history.
- [x] Add a role-aware complaint workspace to the `/admin` dashboard for case managers, privacy officers, auditors, and platform admins.
- [x] Add PostgreSQL-backed distributed rate limits for complaint submissions and case-status lookups, using short-lived HMAC fingerprints rather than raw IP addresses.
- [x] Add the empty retention-policy registry, legal-hold protection, and data-subject request register without activating retention durations or automated deletion.
- [ ] Complete the legally reviewed privacy notice and retention schedule, implement approved deletion/anonymisation workflows, abuse/idempotency controls, and verified agency referral before live use.
- [x] Connect the citizen's local evidence previews to the gated multipart upload API; retain uncertain/failed files locally and validate the server's evidence ID, HTTP status, and scan state before clearing a file.
- [x] Add role-restricted evidence listing and download in the administrator workspace; show pending/clean/rejected states and expose downloads only for clean evidence to case managers and platform administrators.
- [x] Audit evidence listing and download, and verify the complete authenticated encrypted stream, manifest size, SHA-256 and media type before sending any bytes.
- [ ] Validate and operate shared private storage across API instances; the S3-compatible adapter requires versioned buckets but still needs provider-specific public-access policy checks, backups, and restore testing.
- [x] Add private filesystem storage with opaque keys, restrictive permissions, streaming size limits, content-signature checks, and SHA-256 metadata; the opt-in upload API now writes encrypted evidence to separate quarantine/clean roots and records the manifest transactionally.
- [x] Add a ClamAV daemon scanner adapter and quarantine pipeline; scanner errors remain pending/quarantined and infected files are never promoted to clean storage.
- [x] Add chunked AES-256-GCM evidence storage with per-chunk authentication and an authenticated footer binding size, chunk count, and SHA-256; add dedicated encryption-key configuration and immutable manifest key-version metadata. The API instantiates encrypted quarantine and clean stores only when explicitly configured.
- [x] Add the case-reference-based multipart evidence upload API, ClamAV scan transitions, pending/rejected quarantine handling, duplicate and aggregate-size limits, and transactional manifest/audit writes. Uploads remain disabled by default.
- [x] Add a pending-scan retry worker with PostgreSQL advisory locking, integrity verification, bounded exponential backoff, and transactional audit events.
- [ ] Complete production-ready shared storage policy verification, key rotation/keyring support, retention/deletion, and backup/restore.
- [x] Connect the citizen evidence selection flow to encrypted upload and the administrator evidence panel to audited, role-restricted retrieval with scan-state labels.
- [ ] Complete incident capture UX: geographic map display/drag-to-place after privacy review, and any remaining provenance labels.
- [x] Add manual coordinate-pin entry/correction without third-party map tiles; pin coordinates remain encrypted by the API.
- [x] Add user-initiated camera/photo/video/file selection with local previews only; no file bytes are uploaded or included in complaint requests.
- [x] Add optional user-initiated GPS capture with accuracy/timestamp, manual-location provenance, device timezone, and exact/approximate/unknown incident-time metadata.
- [x] Add fail-closed database foundations for encrypted incident coordinates, GPS accuracy/capture provenance, incident-time precision/timezone, and private evidence-object manifests (migration 0010); this does not enable uploads.

The anonymous path does not request contact details and does not create a confidential-contact row. It is not promised to be absolutely untraceable because infrastructure may process connection metadata. This implementation does not store raw IP addresses or create a hidden identity lookup. Complaint endpoint abuse protection now uses a dedicated 32-byte HMAC key and PostgreSQL-shared counters; only HMAC fingerprints are stored, with a 30-minute expiry, and direct peer addresses are used (forwarded headers are ignored). Submission is limited to 5 requests per 15-minute window and status lookup to 30 per 15-minute window per pseudonymous network fingerprint. Behind a reverse proxy, clients may share the proxy's limit until trusted-proxy handling is separately designed and configured. See [the complaint intake design](docs/complaint-intake-design.md).

## Next implementation sequence

1. Validate and operate shared private storage across multiple API instances, including private bucket policy, versioning, least-privilege credentials, backups, and a restore drill; do not provision a provider without approval.
2. Implement evidence key rotation/keyring support and a recoverable key-custody process before real evidence is stored.
3. Implement approved retention/deletion and legal-hold-aware evidence lifecycle handling, plus backup/restore coverage.
4. Add remaining abuse controls, including idempotency and duplicate/threat review with fair-process safeguards.
5. Verify official agency referral routes and implement secure referral delivery and acknowledgement tracking.
6. Complete qualified Nigerian privacy/legal review, administrator MFA/session safeguards, independent security review, and incident-response readiness before any live use.

See docs/private-evidence-storage-design.md for the current implementation boundary and remaining safeguards.

## Nigeria jurisdiction reference data

The state/FCT and LGA reference hierarchy is seeded by migration `0003_nigeria_jurisdictions.sql`. The import contains 37 state/FCT rows and 774 LGA rows; all state-level LGA counts were cross-checked against INEC's published State Offices & RECs directory. See [the data provenance and validation note](docs/nigeria-jurisdiction-data.md).

## Architecture

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the system architecture, component boundaries, data and security design, current implementation status, and staged roadmap.

## Development and contribution

Implementation decisions should be documented as the project evolves. Keep changes in focused feature branches, run relevant checks, open pull requests, and merge only after reviewing the diff and test results.
