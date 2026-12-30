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
- Complaint intake and evidence uploads remain disabled by default. The opt-in multipart evidence API is wired to encrypted quarantine/clean storage, ClamAV scanning, the private evidence manifest, and audit events. The citizen form now uploads selected files only after the complaint API confirms acceptance; it clears a local file only when the server returns a matching evidence ID, HTTP status, and scan state. Clean, pending, and rejected states are surfaced; uncertain receipts keep the local file and ask the user to verify the case before retrying. A scanner outage or stale/unverifiable ClamAV database leaves evidence pending and inaccessible; a PostgreSQL-advisory-locked worker retries due objects with bounded backoff, up to 1,000 attempts before manual review. The administrator workspace lists evidence and permits audited downloads only for clean items and authorised case-manager/platform-admin roles. Evidence uses versioned AES-256-GCM keyrings, validates manifest/header key versions, and preserves the original key version during promotion. ClamAV freshness is checked before each scan (48-hour default maximum database age). S3-compatible storage is supported only when bucket versioning is enabled; no production bucket or live scanner has been provisioned. The retention workspace provides an audited dry-run preview only; it does not delete data. The report form offers optional device-GPS capture after a user click, manual location provenance, device timezone capture, exact/approximate/unknown incident-time metadata, and manual coordinate entry without an external map provider. A geographic basemap/drag-to-place map remains deferred pending privacy review. Production storage provisioning/security review, operational key custody and rotation, legally approved retention/deletion, backup/restore, and agency referral remain outstanding.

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
- [ ] Complete the legally reviewed privacy notice and retention schedule, implement approved deletion/anonymisation workflows, abuse/idempotency controls, audited evidence retrieval, and verified agency referral before live use.
- [x] Add private filesystem storage with opaque keys, restrictive permissions, streaming size limits, content-signature checks, and SHA-256 metadata; the opt-in upload API now writes encrypted evidence to separate quarantine/clean roots and records the manifest transactionally.
- [x] Add a ClamAV daemon scanner adapter and quarantine pipeline; scanner errors remain pending/quarantined and infected files are never promoted to clean storage.
- [x] Add chunked AES-256-GCM evidence storage with per-chunk authentication and an authenticated footer binding size, chunk count, and SHA-256; add dedicated encryption-key configuration and immutable manifest key-version metadata. The API instantiates encrypted quarantine and clean stores only when explicitly configured.
- [x] Add the case-reference-based multipart evidence upload API, ClamAV scan transitions, pending/rejected quarantine handling, duplicate and aggregate-size limits, and transactional manifest/audit writes. Uploads remain disabled by default.
- [x] Add a pending-scan retry worker with PostgreSQL advisory locking, integrity verification, bounded exponential backoff, and transactional audit events.
- [ ] Add production-ready shared storage, role-restricted audited retrieval, retention/deletion, and backup/restore.
- [ ] Complete incident capture UX: secure upload handling, encrypted evidence storage, audited evidence retrieval, geographic map display/drag-to-place after privacy review, and clear provenance labels.
- [x] Add manual coordinate-pin entry/correction without third-party map tiles; pin coordinates remain encrypted by the API.
- [x] Add user-initiated camera/photo/video/file selection with local previews only; no file bytes are uploaded or included in complaint requests.
- [x] Add optional user-initiated GPS capture with accuracy/timestamp, manual-location provenance, device timezone, and exact/approximate/unknown incident-time metadata.
- [x] Add fail-closed database foundations for encrypted incident coordinates, GPS accuracy/capture provenance, incident-time precision/timezone, and private evidence-object manifests (migration 0010); this does not enable uploads.

The anonymous path does not request contact details and does not create a confidential-contact row. It is not promised to be absolutely untraceable because infrastructure may process connection metadata. This implementation does not store raw IP addresses or create a hidden identity lookup. Complaint endpoint abuse protection now uses a dedicated 32-byte HMAC key and PostgreSQL-shared counters; only HMAC fingerprints are stored, with a 30-minute expiry, and direct peer addresses are used (forwarded headers are ignored). Submission is limited to 5 requests per 15-minute window and status lookup to 30 per 15-minute window per pseudonymous network fingerprint. Behind a reverse proxy, clients may share the proxy's limit until trusted-proxy handling is separately designed and configured. See [the complaint intake design](docs/complaint-intake-design.md).

## Next implementation sequence

1. Add role-restricted evidence listing and download, with per-file access auditing and full authenticated-stream integrity verification before bytes are sent.
2. Connect the browser's local previews to the upload endpoint and show clean, pending, and rejected states safely.
3. Provision and validate production-ready shared private storage without public URLs or unapproved paid services.
4. Implement approved retention/deletion and legal-hold-aware evidence lifecycle handling, plus backup/restore coverage.
5. Add remaining abuse controls, including idempotency and duplicate/threat review with fair-process safeguards.
6. Verify official agency referral routes and implement secure referral delivery and acknowledgement tracking.
7. Complete qualified Nigerian privacy/legal review, administrator MFA/session safeguards, independent security review, and incident-response readiness before any live use.

See docs/private-evidence-storage-design.md for the current implementation boundary and remaining safeguards.

## Nigeria jurisdiction reference data

The state/FCT and LGA reference hierarchy is seeded by migration `0003_nigeria_jurisdictions.sql`. The import contains 37 state/FCT rows and 774 LGA rows; all state-level LGA counts were cross-checked against INEC's published State Offices & RECs directory. See [the data provenance and validation note](docs/nigeria-jurisdiction-data.md).

## Architecture

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the system architecture, component boundaries, data and security design, current implementation status, and staged roadmap.

## Development and contribution

Implementation decisions should be documented as the project evolves. Keep changes in focused feature branches, run relevant checks, open pull requests, and merge only after reviewing the diff and test results.


## Camera and fake-report priority checkpoint — 2026-12-28

**Priority lock:** Until the camera/incident-capture and fake-report/fair-review work below is complete, do not start unrelated Stage 3 work (including production storage operations, backup/restore, agency referrals, deployment, or launch work). Keep complaint intake and evidence uploads disabled by default. Do not use real complainant data or real evidence in development tests.

### Camera and incident capture — live camera workflow added; real-device verification outstanding

- [x] Add a user-initiated live camera session using the browser MediaDevices API, with a live preview and explicit photo capture.
- [x] Add user-initiated video recording with MediaRecorder, a 60-second automatic stop, and a safe stop-and-keep action.
- [x] Make closing the camera discard an in-progress recording; only the explicit stop-and-keep action saves it to local previews.
- [x] Request camera/microphone access only after the user selects photo or video capture; retry video with camera-only access when microphone permission is denied.
- [x] Explain insecure-context, unsupported-browser, permission-denied, missing-camera, and camera-in-use cases; retain the native device-capture fallback where live camera APIs are unavailable.
- [x] Stop camera tracks on close and page navigation; keep captured media in the existing local preview until the accepted-case upload workflow runs.
- [x] Stop capture and discard an active recording if a camera/microphone track ends unexpectedly (for example, permission revocation or device disconnection).
- [x] Add unit tests for recording format selection and camera permission/device error messages.
- [x] Harden optional GPS capture against synchronous browser errors and invalid coordinate readings; clear stale coordinate fields and retain manual-location fallback.
- [ ] Verify the complete workflow on an actual laptop and phone browser, including permission allow/deny/revoke, photo capture, video start/stop, playback, upload and scan outcomes.
- [ ] Add automated browser-level tests for camera stream lifecycle and UI interactions using mocked media devices and recorder APIs.

The current implementation previously relied only on hidden file inputs with capture hints. That did not guarantee a live camera interface or video recording on laptop browsers. The live camera workflow now exists in code, but it is **not yet verified on physical devices**. Camera access requires a secure context (HTTPS or localhost) and browser/device support. If live camera access is unavailable, the interface falls back to the native capture/file picker. Video requests microphone access; if microphone permission is denied but camera permission remains available, the app retries as a silent video.

Current implementation already includes user-initiated camera/photo/video/file selection, local previews, optional GPS capture after a user action, manual location provenance, device timezone, incident-time precision, and encrypted coordinate/provenance database foundations. The browser uploads selected files only after the complaint API confirms acceptance; evidence receipts are checked before the browser clears local files. Evidence then follows the configured quarantine, malware-scan, and clean/pending/rejected workflow. These are implementation claims, not proof that real laptop and phone camera experiences work.

**Required work and acceptance criteria:**

- [ ] Inspect the actual browser capture code, API upload path, evidence state transitions, and existing tests before changing implementation.
- [ ] Verify camera access on supported laptop and phone browsers, including secure-context requirements and unavailable-device fallback.
- [ ] Verify permission granted, denied, dismissed, revoked, and permission-prompt failure states; show clear recovery guidance without trapping the user.
- [ ] Verify still-photo capture and video recording start/stop, supported formats, file-size/duration limits, and cancellation.
- [ ] Verify previews, replacement/removal, orientation, playback, and that local media remains available when upload fails or returns an uncertain receipt.
- [ ] Verify GPS permission granted/denied/unavailable, timeout, accuracy and timestamp handling, manual-location fallback, and that location is never silently captured.
- [ ] Verify incident date/time precision and device timezone metadata, including unknown/approximate time.
- [ ] Verify the complete gated workflow in automated tests: accepted complaint → evidence upload → quarantine → malware scan → clean/pending/rejected result → authorised audited retrieval. Use test fixtures and a test scanner/storage backend only.
- [ ] Add regression tests for retries, duplicate submissions, interrupted uploads, malformed receipts, scanner outage/stale signatures, and browser navigation/reload.
- [ ] Complete a user-operated laptop and phone verification checklist before marking real-device verification complete. Record browser/device, permission outcome, capture result, upload/scan result, and any defects; do not record private media or personal location in the report.

**Camera completion rule:** do not mark this section complete based only on unit tests or code review. Automated checks and real-device verification must be reported separately. If physical-device access is unavailable to the development process, leave that item explicitly outstanding for the user to verify.

### Fake-report prevention, duplicate review, and fair process

Current foundations include private case references, PostgreSQL-backed rate limits using short-lived HMAC fingerprints rather than stored raw IP addresses, evidence integrity metadata, malware-scan states, role-restricted case/evidence access, and append-only audit events. These controls reduce some abuse but do not establish that a report is true or identify the real-world person behind every anonymous submission.

**Required work and acceptance criteria:**

- [ ] Design and implement idempotency for complaint creation and evidence upload so retries do not silently create duplicate cases or evidence objects.
- [ ] Design privacy-preserving duplicate candidate detection using appropriately minimised incident attributes (for example, time window, location, agency, encounter category, and safely normalised text); do not automatically merge or reject reports.
- [ ] Add a human review queue with clear reasons, confidence/limitations, reviewer assignment, and recorded decisions.
- [ ] Distinguish suspected deliberate fabrication, likely duplicate submissions, spam/automation, incomplete reports, and honest but unsubstantiated allegations. Never treat the last category as proof of malicious intent.
- [ ] Add proportionate abuse controls and escalation thresholds; avoid automated penalties, public accusations, or automatic case rejection based only on similarity or rate-limit signals.
- [ ] Add fair-process safeguards: documented evidence basis, reviewer separation where appropriate, opportunity to correct/respond, appeal or reconsideration path, and auditable outcomes.
- [ ] Restrict access to security metadata and reporter contact details; log privileged access and review it. No hidden identity lookup or routine agency access to reporter identity.
- [ ] Document that HMAC rate-limit fingerprints can help correlate limited repeated activity but are not proof of a person's identity. Do not promise that anonymous reporters can always be tracked down.
- [ ] Define any exceptional identity disclosure only after qualified Nigerian legal/privacy review: lawful basis, necessity, proportionality, independent authorisation, strict access control, and immutable audit trail.
- [ ] Add tests for idempotency, duplicate false positives/negatives, abuse thresholds, role permissions, audit events, reviewer conflicts, appeals/corrections, and protection of honest reporters.

### Work order — no unrelated work until both priorities are complete

1. Audit the current camera/incident-capture implementation and tests; write a defect/coverage inventory.
2. Fix camera capture, permissions, previews, GPS/manual fallback, metadata, and interrupted/uncertain upload handling.
3. Add automated end-to-end coverage for the gated evidence upload and malware-scan lifecycle.
4. Prepare and complete user-operated real-device verification on laptop and phone; record unresolved device/browser limitations.
5. Design and implement idempotency and privacy-preserving duplicate candidate detection.
6. Build human review, abuse triage, correction/appeal, and auditable fair-process workflows.
7. Run the full relevant Go, PostgreSQL integration, JavaScript, and browser test suites; fix failures before merging each focused PR.

**Release guardrail:** public complaint intake and evidence uploads remain disabled. No production deployment, real complaint, real evidence, or paid infrastructure is authorised by this checkpoint. Do not proceed to the next roadmap area until both priority workstreams pass their stated acceptance criteria and their status is documented here.


## Visual refresh — purple landing page and theme switcher

- Refreshed the landing hero with a shorter message, clearer primary action, and a simplified accountability-focused panel.
- Introduced a purple / lavender palette with teal and soft-pink accents.
- Added softly animated ambient background gradients, with reduced-motion support.
- Added a Light / Dark mode toggle; the selected preference is saved locally in the browser, with system preference used when no choice has been saved.
- Applied theme-aware colors to the directory, forms, evidence previews, case-status components, notices, and navigation.
- This is a presentation-only change. It does not enable complaint intake, evidence uploads, or live reporting.
