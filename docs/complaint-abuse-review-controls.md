# Complaint abuse-prevention and duplicate-review design

**Status:** Design and safeguards only. No duplicate matching, idempotency store, automated rejection, or new personal-data processing is enabled by this document. Complaint intake remains disabled by default.

## 1. Purpose and fairness

Abuse controls exist to protect people submitting reports and the integrity of the review queue. They must not be used to suppress reports merely because several people describe the same event, because a report is anonymous, or because an officer or agency disputes an allegation.

A duplicate indicator is a prompt for an authorised human reviewer to compare reports. It is not evidence that a report is false, coordinated, malicious, or submitted by the same person. Reports must remain separate records unless an authorised reviewer makes and records a reasoned administrative decision to link them.

## 2. Controls already implemented

- PostgreSQL-backed distributed fixed-window rate limits apply to complaint submission and case-reference status lookup.
- Rate-limit client keys are HMAC-SHA-256 fingerprints derived from the endpoint scope and direct peer address; raw IP addresses are not stored in the rate-limit table.
- The limiter fails closed when its database or peer-address requirements are unavailable.
- The public submission UI warns that a network failure may occur after a report was committed and advises against immediate resubmission.
- Case references are high entropy, returned once, stored only as a SHA-256 hash, and never placed in a URL.
- Complaint content and confidential contact information are encrypted separately. Audit metadata must not contain plaintext complaint content, contact details, evidence, or case references.

These controls reduce some abuse and accidental-repeat risks. They do not implement idempotency or duplicate detection.

## 3. Idempotency requirements — deferred

Idempotency may prevent a browser retry from creating a second case after an uncertain network response. It must be designed so that possession of an idempotency token does not expose a case reference to an unrelated person.

Before implementation:

1. Define a dedicated idempotency_keys retention category and obtain documented approval for its retention duration and legal basis.
2. Store only a keyed digest of the client token, scoped to the submission operation; never store the raw token.
3. Bind the record to the submission attempt context available to the server without treating an IP address as proof of identity.
4. Protect any replayable response containing a case reference with authenticated encryption and strict access controls. Never store the raw case reference in an idempotency table or logs.
5. Make the token single-purpose and reject reuse with a materially different request. Do not expose whether another reporter's token exists.
6. Define atomic concurrency behaviour so simultaneous retries create at most one complaint.
7. Ensure expiry and cleanup use the approved policy. Do not invent a default TTL, silently retain records forever, or run an unapproved purge.
8. Test anonymous and confidential modes separately, including concurrent retries, changed payloads, key rotation, database failure, and expired records.

Until these requirements and the retention policy are approved, the endpoint must not claim to provide idempotency. The UI's existing uncertain-network warning remains the safe interim behaviour.

## 4. Duplicate-review requirements — deferred

Any future duplicate-candidate mechanism must be a reviewer aid only.

- Do not compare or index reporter contact details, raw IP addresses, device identifiers, or full narrative text to find duplicates.
- Do not assume that reports about the same agency, officer, location, or date are duplicates; independent witnesses may legitimately report the same encounter.
- Any derived matching metadata must have a documented purpose, data minimisation assessment, separate retention category, approved duration, and restricted access before collection.
- Candidate matches must be explainable to the reviewer using only the minimum necessary case metadata.
- A candidate must never automatically merge, reject, downgrade, hide, or publicly label a report.
- An authorised case manager must compare the records, record a reason code and decision, and preserve each report's original content and status history.
- Linking must be reversible through a separately audited action. The audit trail must record who acted, when, which records were linked/unlinked, and a non-sensitive reason code; it must not copy narrative or contact details.
- Reporters must not be told that a duplicate candidate proves wrongdoing or that a report was rejected.

A duplicate-candidate feature must remain disabled until its data model, access policy, retention schedule, fairness review, and tests are approved.

## 5. Reviewer decision safeguards

If duplicate review is introduced, the interface must distinguish:

- **Possible overlap:** a system-generated prompt for human comparison; no conclusion.
- **Reviewed — separate reports:** reports remain independent.
- **Reviewed — linked for administration:** a reasoned administrative link exists; allegations remain separate and unproven.
- **Unable to determine:** insufficient information; no adverse inference.

Only authorised case managers may make these decisions. Auditors may inspect the action history but must not gain access to complaint content solely because they can inspect the audit trail. Privacy officers retain their separate contact-data permissions.

## 6. Required tests before implementation

- Repeated submissions do not silently disappear or get labelled false.
- Concurrent idempotent retries create no more than one complaint and return the same protected response only to the same valid retry context.
- Reuse of an idempotency token with a changed request is rejected safely.
- Anonymous submissions do not acquire contact details or hidden identity fields.
- Confidential contact details are never used for matching.
- Similar reports from different people remain separate until an authorised human decision.
- A reviewer can link and unlink records only with the required role, reason, and audit event.
- No duplicate signal or idempotency record outlives its approved retention schedule.
- Failure of the database, encryption, or required policy lookup fails closed without logging sensitive request data.

## 7. Release gate

No new persistent idempotency or duplicate-matching metadata may be collected until qualified Nigerian privacy/legal review has approved the purpose, lawful basis, notice, retention duration, access controls, disclosure rules, and deletion/backup treatment. No automated false-report finding or automatic rejection is permitted.

Complaint intake remains disabled by default. This design document does not enable intake, accept real complaints, contact agencies, run a live migration, or authorise a deployment.