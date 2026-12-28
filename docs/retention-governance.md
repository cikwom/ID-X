# ID-X retention governance and dry-run review

## Current state

The retention policy registry is intentionally empty. No retention period is assumed or seeded. Durations and legal bases require qualified Nigerian privacy/legal review before a platform administrator records an approved policy.

The administrator workspace provides a platform-admin-only **Run dry-run preview** action backed by:

- `POST /api/v1/admin/retention/dry-run`
- append-only `complaint_retention_review_runs` records
- append-only administrator audit events

The preview reports seven categories: complaint content, reporter contact, status events, complaint audit, rate-limit fingerprints, evidence, and infrastructure logs. It returns policy status, the number of records older than an active approved schedule, and the reason each category is not currently purgeable. Candidate counts are aggregate only; complaint IDs, reporter identity, evidence keys, and raw approval references are not stored in the review record.

## Safeguards

- **Dry-run only:** the endpoint has no deletion or mutation path for complaint data. The response explicitly reports `deletion_performed=false` and `automatic_deletion_enabled=false`.
- **No policy, no candidate:** if a category has no active approved policy, no cutoff is inferred and no candidate query is run.
- **Effective dates:** a policy is not previewed before its effective date.
- **Legal holds:** records under an active complaint legal hold are excluded from candidate counts.
- **Privacy requests:** records with an unresolved access/correction/erasure/restriction/objection workflow are excluded from candidate counts.
- **Append-only history:** complaint audit events and status events are immutable. Complaint deletion is also restricted by retained audit references. No audit history is deleted by this workflow.
- **Evidence lifecycle:** encrypted objects and immutable evidence manifests require a separately reviewed, coordinated purge/tombstone operation. This preview does not delete either.
- **Fail closed:** the review record and administrator audit entry are committed together. If either insert fails, the request fails and the dry-run record is rolled back.
- **Role restriction:** only `platform_admin` may initiate a dry run; CSRF and same-origin validation are required.

## What remains before deletion can be implemented

1. Obtain and record qualified Nigerian legal/privacy approval for each category's duration, legal basis, effective date, and approval reference.
2. Design the archival/tombstone strategy for immutable audit and status history; do not silently delete append-only records.
3. Implement a separately authorised, transactionally audited purge workflow for eligible reporter contacts, complaint content, and evidence manifests/objects, with active legal-hold and privacy-request rechecks inside the deletion transaction.
4. Ensure evidence-object deletion and manifest updates cannot leave orphaned ciphertext or metadata if storage is unavailable.
5. Test interrupted deletion, audit failure, object-store failure, legal-hold races, and restore from backups.
6. Keep automated execution disabled until an explicit, separately reviewed enablement gate is approved.

No retention policy has been approved by this code change. No complaint, contact, status, audit, or evidence data is deleted.
