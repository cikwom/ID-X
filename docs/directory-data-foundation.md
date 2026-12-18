# Stage 1 directory data foundation

## Scope

This first Stage 1 batch establishes a PostgreSQL schema for the ID-X agency and officer directory. It is a data foundation, not a running backend or public directory.

The migration is intended for PostgreSQL 15 or later and is stored at `database/migrations/0001_directory_foundation.sql`.

## Data relationships

- **Directory sources** hold the evidence used to substantiate directory records. A source is not trusted merely because a URL exists; it must pass review.
- **Jurisdictions** model Nigeria, states/FCT and LGAs as a parent-child hierarchy. The migration seeds only Nigeria. State and LGA rows must be imported from a reviewed authoritative dataset.
- **Agencies** represent participating enforcement institutions. Initial agency names are seeded as unverified and disabled.
- **Agency commands** represent headquarters, state, area, sector and unit structures. No command or contact route is enabled until independently checked.
- **Officers** belong to an agency and may be associated with a command and jurisdiction. New records are unverified and hidden from public listing.
- **Officer identifiers** store encrypted official identifiers separately from ordinary officer profile fields. The application must encrypt values before writing them and use a keyed HMAC for exact-match lookup. Keys must not be stored in PostgreSQL, source control or logs.
- **Verification reviews** preserve who reviewed a record, the evidence source, decision and timestamp. A correction or later dispute must not erase the history.

## Verification and publication rules

1. New agencies, commands, jurisdictions and officers start unverified.
2. Agency/command activation is blocked unless the record is verified.
3. An officer cannot be publicly listed unless the officer is verified and has a reviewed source and verification timestamp.
4. A public directory must expose only approved public fields. Reporter information, internal notes, evidence and security metadata do not belong in directory responses.
5. An allegation or complaint must never automatically change an officer's directory verification status or be displayed as a finding.
6. Verification must be based on an authoritative source and a recorded human review. A website link alone is not verification.
7. Public contact details may be added only after confirming they are official, current and intended for public use.

## Security requirements for the application layer

- Enforce role-based access for creating, editing, verifying and publishing directory records.
- Keep verification and privileged-access audit events append-only in the application design.
- Encrypt officer identifiers before database storage. Keep encryption and HMAC keys in a secrets manager, separate from the database.
- Do not log raw service numbers, confidential contact details, evidence contents or secrets.
- Apply strict field allow-lists to public directory API responses.
- Require review and a recorded reason for corrections, disputes, removals and publication changes.
- Back up the database and define retention/deletion procedures before any real personal data is entered.

## Deliberate omissions

This batch does not add real officer records, official command contact details, authentication, complaint submission, evidence storage, referrals or an agency portal. The state/FCT and LGA reference hierarchy is now imported separately; see `docs/nigeria-jurisdiction-data.md`. Those require separate implementation and authoritative data review.

The schema includes no reporter identity or complaint tables yet. Complaint data needs a separate privacy and access-control design so that reporter identity is not casually exposed to ordinary case handlers.

## Next implementation batch

1. Choose and scaffold the backend runtime and migration runner.
2. Add authentication and role permissions for directory administrators and verifiers.
3. Implement agency, command, jurisdiction and officer read/write APIs with safe public projections.
4. Build the public directory search UI and administrative verification workflow.
