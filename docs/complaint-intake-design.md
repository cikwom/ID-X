# Secure complaint intake design

**Status:** Encrypted database foundation, feature-gated public intake/status API, role-restricted complaint administration APIs, `/admin` complaint workspace, public report/status screens, PostgreSQL-backed distributed rate limiting, encrypted private evidence stores, ClamAV scanning, and an opt-in multipart evidence upload endpoint are implemented. Evidence upload remains disabled by default. The frontend still previews files locally and does not submit them. A PostgreSQL-backed pending-scan worker now retries with row locking, idempotent recovery, and exponential backoff. Role-restricted audited evidence retrieval, production shared storage, retention/deletion, backup/restore, and agency referral remain outstanding. Migrations `0010_incident_location_evidence_foundation.sql`, `0011_evidence_encryption_key_version.sql`, and `0012_evidence_scan_retry_schedule.sql` define encrypted-coordinate provenance, the private evidence manifest, immutable encryption-key version metadata, and bounded pending-scan retry scheduling.

## 1. Product and trust boundaries

ID-X is a secure documentation and case-routing platform, not an investigative authority, emergency dispatch service, court, or disciplinary body. A submitted report is an allegation, not a finding of guilt. Reports must not be published as public allegations or misconduct rankings.

A person must be able to report an encounter even when the officer's name or service number is unavailable, hidden, refused, unreadable, or only partially known. The location and landmark may still help an authorised reviewer determine the relevant posting or command.

## 2. Anonymous and confidential reporting

### Anonymous

- No reporter name, email, phone number, account, or direct contact field is requested.
- The database trigger rejects any `complaint_reporter_contacts` row attached to an anonymous report.
- Anonymous does **not** mean absolutely untraceable. Hosting, reverse-proxy, network, and security infrastructure may process connection metadata outside the complaint tables. ID-X must explain the actual logging and retention configuration before live use.
- This foundation does not add a hidden identity lookup or store raw IP addresses in complaint records. Any later abuse-prevention fingerprint must be disclosed, purpose-limited, access-controlled, and subject to an approved retention period. A pseudonymous digest can help detect patterns; it does not prove who submitted a report.

### Confidential

- The reporter may provide an email address, phone number, or another approved follow-up method.
- Contact information is encrypted separately in `complaint_reporter_contacts`, not mixed into the complaint record.
- Future case handlers must not automatically receive reporter contact details. Access requires a separately authorised privacy/case role, a recorded reason, and an audit event.
- No agency receives confidential reporter contact details by default.

## 3. Data model

Migration `0004_complaint_intake_foundation.sql` creates:

- **`complaints`** — private case metadata, agency/jurisdiction links, encounter date/time and location type, officer-identification status, encrypted narrative and optional sensitive details, case-reference hash, current status, encrypted road/checkpoint/station details, encrypted witness details, and a persisted witness-consent confirmation. Migration `0006_complaint_location_witness_details.sql` adds the latter fields.
- **`complaint_reporter_contacts`** — one separately encrypted contact payload for confidential reporters only.
- **`complaint_status_events`** — append-only public/internal status timeline. Public messages must contain only safe status information.
- **`complaint_audit_events`** — append-only record of system/admin actions. Metadata must not contain plaintext narrative, contact details, evidence, or other sensitive content.

The schema stores no raw complaint narrative, officer name, service number, landmark, alternate agency label, or reporter contact in plaintext. Application encryption keys must be supplied outside the database and versioned for rotation. The migration does not create encryption keys or enable an endpoint by itself.

### Core intake fields

- Reporter mode: anonymous or confidential.
- Agency: a published verified agency, an explicit “not sure” choice, or a separately encrypted “other/not listed” label.
- Location: verified state/FCT or LGA where known; location type; landmark; encrypted road/checkpoint/station/office detail.
- Encounter date and approximate time, if known.
- Officer identification status: known, partial, unavailable, or unknown.
- Optional officer name, service number, description, and official vehicle/unit details.
- Optional witness details only when the reporter confirms consent; the API and database both enforce this confirmation, and the witness text is encrypted.
- Narrative describing what happened.
- Optional confidential contact details, encrypted separately.

No officer identity is required. The unidentified-officer path must accept an unavailable/unknown identification status with a narrative and location details.

## 4. Case reference and status access

The submission API generates a cryptographically random, high-entropy case reference. The raw reference is returned once to the reporter; only a SHA-256 hash and a short non-secret hint are stored. Both intake and status endpoints require JSON content type, reject unknown fields, and mark responses `Cache-Control: no-store`. The API is disabled by default and requires `ID_X_COMPLAINT_INTAKE_ENABLED=true` and a base64-encoded 32-byte `ID_X_COMPLAINT_ENCRYPTION_KEY`.

The public status endpoint accepts the reference as a bearer secret in a JSON POST body at `POST /api/v1/complaints/status` (not in the URL, where access logs and referrers may expose it) and returns only:

- Current status.
- Public status events and timestamps.
- A reminder that receipt does not mean the report has been verified or referred.

It must never return narrative, officer details, reporter mode, contact information, internal notes, evidence, source metadata, or staff identities. Anyone who obtains the reference may be able to view this limited status, so the UI must tell users to keep it private.

Initial status is `received`. The initial public message must say that the report has been received by ID-X and has **not** been referred to an agency. No referral is automatic.

### Public browser experience

The report form is connected to `POST /api/v1/complaints` and the case-status form to `POST /api/v1/complaints/status`. The form loads only verified/published agency choices and verified state/LGA selectors. It also permits an encrypted Other agency label or an explicit Not sure choice. State, LGA, landmark, date, and approximate time may be omitted when the reporter does not know them. Officer identification may be known, partial, unavailable, or unknown; a known identification status requires a name or service number.

Confidential reporters must choose a preferred contact method and provide that email or phone. Anonymous mode sends no contact object and clears contact inputs when selected. The UI discloses that anonymous reporting is not absolutely untraceable and that confidential contact is separately encrypted and access-audited. Witness details require a consent checkbox, and the API rejects witness details without the confirmation.

The raw case reference is displayed only after a successful server response and is not placed in a URL or browser storage. The status form sends it in the POST body and displays only status/public messages. The evidence upload API accepts the case reference in a multipart body, never in a URL. The frontend is not yet connected to that endpoint. Complaint intake and evidence uploads remain disabled by default; if the server returns an unavailable response, the UI states that no report was accepted. A network failure after submission cannot always establish whether the server committed the report, so the UI warns against immediate resubmission.

## 5. Precise incident location, time, and evidence provenance

Migration `0010_incident_location_evidence_foundation.sql` adds the storage contract for more precise incident documentation:

- Exact latitude/longitude is stored only as application-encrypted JSON in `incident_location_ciphertext`, using complaint ID plus the `incident_location` field as authenticated additional data. Coordinates must never appear in public case-status responses, directory results, or public pages.
- `location_capture_method` distinguishes device GPS, a manually placed map pin, a manually described location, and unavailable location.
- GPS readings require an accuracy value in metres and a device capture timestamp. Accuracy is a device estimate, not proof that the incident occurred at that point.
- Incident date/time remains separate from report submission time and GPS capture time. The IANA timezone, reporter-declared precision (exact/approximate/unknown), and time source are recorded separately. The default timezone is `Africa/Lagos`; clients must send unambiguous local incident time and must not silently substitute the current device time.
- A user may correct a map pin or enter an approximate time; the UI must preserve whether the value was GPS-derived, manually selected, or reporter-estimated.

The evidence table is a **manifest only**. It records an opaque private object key, SHA-256 digest, allow-listed media type, bounded file size (up to 100 MiB per object), scan status, capture time, and encrypted capture metadata. Identity/integrity fields are immutable; scan status can move only from pending to clean or rejected. Object keys must never be returned to clients.

**Not implemented by this schema migration:** camera capture UI, GPS permission UI, interactive map pin, per-file access audit, download authorisation, retention/deletion integration, or backup/restore tests. Migration 0012 adds bounded scan-attempt metadata and a partial index for pending retries; the worker records only a generic retry-failed code. Separately, the backend now provides an opt-in encrypted upload/quarantine/scan pipeline and transactional manifest/audit writes. Do not enable live complaint intake or collect real evidence until role-restricted retrieval, pending-scan retry, production storage, retention, recovery, and legal review are complete. Evidence capture must never be required to submit a report, and users must not be encouraged to approach an officer or return to a location to gather evidence.

## 6. Role-restricted case review and contact access

Migration `0005_complaint_admin_roles.sql` adds three narrowly scoped roles to the existing administrator role set:

| Role | Permitted complaint access |
| --- | --- |
| `case_manager` | Review queue and decrypted complaint details; may move a `received` case to `under_review`; cannot read reporter contact details. |
| `privacy_officer` | May decrypt confidential reporter contact details only with an approved reason code; cannot read complaint narrative or officer details. |
| `auditor` | May inspect the append-only complaint access audit trail; cannot read complaint content or reporter contact details. |
| `platform_admin` | May perform case-manager and privacy-officer actions; contact access still requires a reason code and is audited. |

Directory managers and verifiers have no complaint access.

Implemented administrator endpoints:
- `GET /api/v1/admin/complaints/review-queue` — metadata-only queue, with per-case queue-view audit events.
- `GET /api/v1/admin/complaints/{complaintID}` — decrypts case content for case managers/platform admins; never returns reporter contact details.
- `POST /api/v1/admin/complaints/{complaintID}/status` — only permits `received` → `under_review`, with a fixed safe public message. Referral, response, and outcome states remain unavailable until the corresponding official workflows exist.
- `POST /api/v1/admin/complaints/{complaintID}/contact` — decrypts confidential contact data for privacy officers/platform admins with a required reason code.
- `GET /api/v1/admin/complaints/{complaintID}/audit` — returns the access/action audit trail to case managers, privacy officers, auditors, and platform admins.

Case views, queue views, status changes, contact access/denials, and audit-trail views are written to the append-only complaint audit log and the administrator audit log. Contact data is never included in case-detail responses. The `/admin` browser dashboard is connected to these APIs. The public report form and reporter case-reference/status screens are also connected to the feature-gated public API; they do not accept reports while intake is disabled.

Additional scoped administrator accounts are provisioned through the operator-only `go run ./cmd/admin-provision` command. It requires an existing active platform administrator email and privileged database access; there is no account-management UI or account-recovery workflow yet.

## 7. Encryption and key management

- Use authenticated encryption (AES-256-GCM) for complaint fields and confidential contact payloads.
- Use unique random nonces and bind ciphertext to the complaint ID and field name as authenticated additional data.
- Store only ciphertext and a key-version number.
- Keep encryption keys outside source control and outside the database, supplied by deployment secrets.
- Missing or invalid encryption keys must fail closed; never fall back to plaintext storage.
- Do not log request bodies, decrypted fields, case references, contact details, or evidence.
- Key rotation and recovery must be documented and tested before live use. Losing the key can make confidential data permanently unreadable.

## 8. Abuse, anonymity, and fairness

The platform must not claim that anonymous reports are impossible to trace. It must also not create a secret identity backdoor. False-report handling should use human review, documented reasons, rate/duplicate signals, and a fair correction process. A report must not be rejected or publicly labelled false solely because an officer disputes it.

Complaint submission and case-status lookup now use PostgreSQL-backed atomic fixed-window counters shared across API instances. Submission is limited to 5 requests per 15 minutes; status lookup is limited to 30 requests per 15 minutes. The client key is an HMAC-SHA-256 fingerprint of the endpoint scope and direct peer network address, using a dedicated 32-byte secret held outside the database. IPv4 addresses are grouped individually; IPv6 addresses are grouped by /64. Only the 32-byte HMAC fingerprint, window start, capped request count, and expiry are stored. Rows expire after 30 minutes and expired rows are pruned during subsequent counter updates. Raw IP addresses are not stored by this limiter.

The limiter deliberately ignores `Forwarded` and `X-Forwarded-For` headers because arbitrary clients can spoof them. When the API is behind a reverse proxy, the direct peer may be the proxy, causing clients to share a bucket. Trusted-proxy support must be explicitly configured and reviewed before deployment behind a proxy; do not work around this by trusting arbitrary forwarded headers. If the limiter cannot reach PostgreSQL or cannot parse the direct peer address, the complaint endpoint fails closed with a service-unavailable response. A rate-limit response returns HTTP 429 with `Retry-After`.

Before live use, the platform still needs remaining abuse controls, idempotency, monitoring, a published privacy notice, defined metadata retention, and a lawful disclosure process. Raw network metadata and hosting-provider logs must be reviewed separately from the application database.

## 9. Privacy, retention, data-subject requests, and legal holds

Migration `0008_complaint_privacy_retention_foundation.sql` adds three governance records:

- `complaint_retention_policies` — versioned retention schedules by data category. The registry is deliberately empty after migration. A policy can become active only with a positive duration, legal-basis code, recorded approving administrator, approval timestamp, effective date, and a hash reference to the approval record. Policy versions cannot be edited or deleted; an active version can only be deactivated and superseded.
- `complaint_legal_holds` — one active preservation hold per complaint. Hold details are immutable, a hold cannot be deleted, and release requires a recorded administrator and reason code. A database trigger rejects deletion of a complaint while an active hold exists.
- `complaint_privacy_requests` — a minimal register for access, correction, erasure, restriction, and objection requests. It stores workflow status and reviewer references only; requester identity, contact details, complaint content, and legal correspondence must remain in separately protected channels.

No retention durations are hard-coded or seeded. Categories include complaint content, confidential reporter contacts, status events, complaint audit records, rate-limit fingerprints, evidence, and infrastructure logs. These categories must be assessed separately; application database policies do not automatically govern hosting-provider or reverse-proxy logs, backups, exports, or future evidence storage.

**Important limitations:** this is a database governance foundation, not a completed data-subject rights workflow or deletion service. There is no automated purge, anonymisation, or deletion job. The schema does not itself determine lawful basis, response deadlines, exemptions, or whether a request should be granted. A qualified Nigerian privacy/legal review must approve the lawful basis, notice, data-subject procedures, retention periods, disclosure rules, and backup expiry approach before any policy is activated. Until then, keep complaint intake disabled and preserve records under the existing access controls.

## 10. Evidence bytes, uploads, and referrals remain deferred

This migration does not add file uploads or public evidence URLs. Evidence upload must wait until private object storage, file-type/size validation, malware scanning, encryption, access auditing, retention/deletion, and incident response are implemented.

This migration does not notify or refer cases to agencies. Referral requires verified official destinations, authorised case handlers, secure outbound records, delivery/acknowledgement tracking, and a process to correct misrouted reports. ID-X must not claim that an agency has received a report unless delivery is confirmed.

## 9. Required work before live use

- [x] Implement application encryption and fail-closed key configuration.
- [x] Implement strict request validation and a feature-gated public intake endpoint.
- [x] Implement random case references and a minimal public status lookup using a POST body so the bearer reference is not placed in the URL.
- [x] Add PostgreSQL-backed distributed rate limiting for complaint submissions and case-status lookups, with HMAC-only pseudonymous network fingerprints and fail-closed database errors.
- [ ] Add remaining abuse controls, idempotency, monitoring, and reviewed privacy/retention rules.
- [x] Create role-restricted case review and separately authorised contact access APIs.
- [x] Connect the case review APIs to the `/admin` browser dashboard.
- [ ] Audit every view, decrypt, export, status change, and referral.
- [x] Add an empty, versioned retention-policy registry, legal-hold safeguards, and a minimal data-subject request register; no retention duration or automated deletion is enabled.
- [ ] Define privacy notice, lawful basis, data-subject rights, retention, deletion, and legally authorised disclosure with qualified Nigerian counsel.
- [ ] Complete an independent security review, backup/restore drill, and incident-response plan.
- [ ] Implement private evidence storage and malware scanning before enabling uploads.
- [ ] Verify official agency referral routes before enabling notifications or referrals.

The public browser form and status screen are connected, but intake remains disabled by default. No real complaint has been accepted, no live database has been migrated, and no agency has been contacted.


### Privacy-request workflow safeguards (migration 0009)

Migration `0009_complaint_privacy_request_workflow.sql` strengthens the request register before any requester-facing workflow is exposed:

- Request identity fields (complaint, type, creator, and request timestamp) cannot be rewritten; request rows and event history cannot be deleted.
- Database-enforced status transitions prevent arbitrary state changes. Verification can move from pending to a terminal verification result only once.
- Every registration and update writes append-only event history in the same database transaction. Event metadata is limited to workflow states, verification state, reviewer ID, and a decision code.
- An erasure request cannot be approved while an active legal hold exists; the database records `paused_legal_hold` instead.
- This is workflow governance only. It does not perform erasure, correction, access disclosure, restriction, anonymisation, or automatic retention deletion. No retention durations are seeded, and no policy is activated.
- The current register is administrator-entered; a secure requester-facing intake channel and identity-verification procedure remain future work. Do not put requester identity, contact details, complaint content, or legal correspondence into these administrative tables.

Complaint intake remains disabled pending qualified Nigerian legal/privacy review.


Precise coordinates are sensitive location data. Access must be limited to authorised case reviewers and audited. Do not copy exact coordinates into audit metadata, notifications, URLs, analytics, or logs. A public-facing report must never reveal a reporter's route, home, workplace, or other sensitive location.


## Incident time and location capture interface

The public report form now:
- Requests browser geolocation only after the reporter presses the optional location button; it never prompts automatically.
- Records latitude/longitude, reported accuracy, and the device capture timestamp in the request. The API encrypts the coordinate payload before database persistence.
- Allows location permission to be declined or unavailable; landmark/road text remains an alternative and is marked as manually described.
- Records the browser's IANA timezone, falling back to `Africa/Lagos` when the browser does not expose one.
- Distinguishes exact time, approximate time, and unknown time. Time entered by the reporter is labelled as reporter-supplied, not independently verified.
- Provides a local clear action for a captured GPS point before submission.

The interface does not show coordinates in public status, does not add a map-pin picker, and does not upload photos/videos. Complaint intake remains disabled by default. Browser permission behaviour and end-to-end API encryption/persistence still require automated browser coverage before the interface is considered complete.


## Manual coordinate pin correction

The public report form supports manually entering or correcting latitude and longitude after an optional GPS capture. A manually set point is submitted with `location_capture_method: map_pin`; GPS accuracy and capture-time metadata are not falsely carried over to a manually corrected point. The interface validates latitude (-90 to 90) and longitude (-180 to 180), labels the point as manually supplied rather than GPS-verified, and permits the reporter to clear it.

This deliberately does not embed a third-party basemap or tile service. Exact incident coordinates are sensitive; a hosted map can disclose approximate location through tile requests and browser/network metadata. A visual map and drag-to-place interaction remain deferred until the provider, tile policy, data disclosure, and privacy implications have been reviewed. The coordinate fields remain optional; landmark/road descriptions continue to work without coordinates.


## Local evidence capture preview (no upload)

The report form now offers separate user-initiated photo capture, video capture, and file-picker controls. The browser may open its camera or file chooser only after the corresponding button is pressed. Selected JPEG, PNG, WebP, HEIC, MP4, WebM, and PDF files are validated for a maximum of five items and a combined local-preview size of 100 MiB. Image/video previews use temporary browser object URLs, which are revoked when a file is removed, the form resets, or the page unloads. PDF files are listed by name and size.

**This is not evidence submission yet.** Files remain in browser memory only, are not included in the complaint JSON, are not uploaded, and are not saved by ID-X. The UI explicitly warns reporters of this. The backend upload API is separate and the frontend is not connected to it. Browser MIME checks are convenience validation only and are not a security boundary.

Before real uploads or live intake can be considered, implement role-restricted evidence access with append-only access auditing, frontend upload/status integration, production shared storage, retention/deletion, backup/restore, current ClamAV signature monitoring, and independent security/legal review. Keep complaint intake disabled and do not use real evidence until the complete evidence path has passed readiness review.
