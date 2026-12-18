# Secure complaint intake design

**Status:** Encrypted database foundation, feature-gated public intake/status API, role-restricted complaint administration APIs, and the `/admin` complaint workspace are implemented. The public browser report form, evidence storage, and agency referral are not implemented.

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

- **`complaints`** — private case metadata, agency/jurisdiction links, encounter date/time and location type, officer-identification status, encrypted narrative and optional sensitive details, case-reference hash, and current status.
- **`complaint_reporter_contacts`** — one separately encrypted contact payload for confidential reporters only.
- **`complaint_status_events`** — append-only public/internal status timeline. Public messages must contain only safe status information.
- **`complaint_audit_events`** — append-only record of system/admin actions. Metadata must not contain plaintext narrative, contact details, evidence, or other sensitive content.

The schema stores no raw complaint narrative, officer name, service number, landmark, alternate agency label, or reporter contact in plaintext. Application encryption keys must be supplied outside the database and versioned for rotation. The migration does not create encryption keys or enable an endpoint by itself.

### Core intake fields

- Reporter mode: anonymous or confidential.
- Agency: a published verified agency, an explicit “not sure” choice, or a separately encrypted “other/not listed” label.
- Location: verified state/FCT or LGA where known; location type; landmark.
- Encounter date and approximate time, if known.
- Officer identification status: known, partial, unavailable, or unknown.
- Optional officer name, service number, description, and official vehicle/unit details.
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

## 5. Role-restricted case review and contact access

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

Case views, queue views, status changes, contact access/denials, and audit-trail views are written to the append-only complaint audit log and the administrator audit log. Contact data is never included in case-detail responses. The `/admin` browser dashboard is connected to these APIs. The public report form and reporter case-reference/status screens are still not connected.

Additional scoped administrator accounts are provisioned through the operator-only `go run ./cmd/admin-provision` command. It requires an existing active platform administrator email and privileged database access; there is no account-management UI or account-recovery workflow yet.

## 6. Encryption and key management

- Use authenticated encryption (AES-256-GCM) for complaint fields and confidential contact payloads.
- Use unique random nonces and bind ciphertext to the complaint ID and field name as authenticated additional data.
- Store only ciphertext and a key-version number.
- Keep encryption keys outside source control and outside the database, supplied by deployment secrets.
- Missing or invalid encryption keys must fail closed; never fall back to plaintext storage.
- Do not log request bodies, decrypted fields, case references, contact details, or evidence.
- Key rotation and recovery must be documented and tested before live use. Losing the key can make confidential data permanently unreadable.

## 7. Abuse, anonymity, and fairness

The platform must not claim that anonymous reports are impossible to trace. It must also not create a secret identity backdoor. False-report handling should use human review, documented reasons, rate/duplicate signals, and a fair correction process. A report must not be rejected or publicly labelled false solely because an officer disputes it.

Before live use, the platform needs rate limiting that works across instances, abuse monitoring, a published privacy notice, defined metadata retention, and a lawful disclosure process. Raw network metadata and hosting-provider logs must be reviewed separately from the application database.

## 8. Evidence and referrals are intentionally deferred

This migration does not add file uploads or public evidence URLs. Evidence upload must wait until private object storage, file-type/size validation, malware scanning, encryption, access auditing, retention/deletion, and incident response are implemented.

This migration does not notify or refer cases to agencies. Referral requires verified official destinations, authorised case handlers, secure outbound records, delivery/acknowledgement tracking, and a process to correct misrouted reports. ID-X must not claim that an agency has received a report unless delivery is confirmed.

## 9. Required work before live use

- [x] Implement application encryption and fail-closed key configuration.
- [x] Implement strict request validation and a feature-gated public intake endpoint.
- [x] Implement random case references and a minimal public status lookup using a POST body so the bearer reference is not placed in the URL.
- [ ] Add rate limiting, abuse controls, idempotency, and safe error handling.
- [x] Create role-restricted case review and separately authorised contact access APIs.
- [ ] Connect the case review APIs to the `/admin` browser dashboard.
- [ ] Audit every view, decrypt, export, status change, and referral.
- [ ] Define privacy notice, lawful basis, data-subject rights, retention, deletion, and legally authorised disclosure with qualified Nigerian counsel.
- [ ] Complete an independent security review, backup/restore drill, and incident-response plan.
- [ ] Implement private evidence storage and malware scanning before enabling uploads.
- [ ] Verify official agency referral routes before enabling notifications or referrals.

The public browser form is not yet connected. No real complaint has been accepted, no live database has been migrated, and no agency has been contacted.
