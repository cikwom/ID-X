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
9. **Accountability without unrestricted surveillance:** abuse investigations must follow documented rules, necessity, proportionality, access controls, and applicable law. No agency receives unrestricted access to identify anonymous reporters.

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
- A documented process for handling suspected deliberate false reports that does not punish good-faith mistakes or deter legitimate complaints.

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

## Reporting identity and abuse-prevention policy

The product direction is to support **both anonymous and confidential reporting**.

- **Anonymous:** no account or direct identity details are required to submit. Follow-up may be limited if the reporter cannot be contacted.
- **Confidential:** a reporter may provide and verify contact details for follow-up. Those details are private, access-restricted, and never displayed publicly.
- **Do not promise absolute anonymity:** the service may process limited technical and security metadata (for example, abuse-prevention logs). Before submission, explain exactly what is collected, why, how long it is retained, who can access it, and the circumstances in which it may be disclosed.
- **No routine police lookup:** police or another agency must not have a live search tool, automatic identity reveal, or unrestricted access to reporter metadata.
- **Lawful, controlled disclosure only:** if identifying information is held and a credible, serious suspected abuse case requires it, disclosure may be considered only where legally authorised, necessary, proportionate, documented, and approved through a defined independent privacy/legal review process. A valid legal demand must be assessed and recorded. Do not disclose merely because an officer or agency asks informally.
- **Protect good-faith reporters:** an inaccurate, mistaken, incomplete, or unsubstantiated complaint is not automatically a false report. Deliberate fabrication must be assessed using evidence and fair procedures.
- **Abuse controls:** use proportionate rate limits, spam and duplicate detection, evidence integrity controls, and restricted audit logs. Avoid collecting more identifying data than necessary.
- **Separation of duties:** staff who handle complaints should not be able to casually access identity/security logs. Log and review every privileged access.

The precise metadata, retention periods, legal disclosure workflow, and independent review authority must be designed with qualified Nigerian privacy and legal advice before live reporting launches. Technical logging can create re-identification risk; the interface must be honest about this.

## Trust, privacy, and governance requirements

Before live public launch, define and review:

- Nigerian data-protection and other applicable legal obligations.
- Lawful basis, purpose limitation, data minimisation, retention, deletion, and access rights.
- Security controls for accounts, uploads, encryption, backups, and staff access.
- Evidence integrity, access logs, incident response, and breach handling.
- Moderation, defamation risk, correction requests, malicious reports, and due-process safeguards.
- Agency onboarding and proof that an agency representative is authorised.
- Clear distinction between "submitted", "referred", "under review", and "officially determined" outcomes.
- An independent, documented process for any request to disclose reporter-identifying data.

Do not launch public allegation pages or public officer misconduct rankings as part of the MVP.

## Initial build sequence

1. Establish the application architecture and local development instructions.
2. Build a polished, mobile-first public landing page and agency directory experience.
3. Add agency / jurisdiction data structures and verified vs. unverified record states.
4. Build the encounter report flow, including the no-ID path.
5. Add secure complaint references and private status tracking.
6. Add authorised agency case handling only after access controls and audit requirements are designed.
7. Add automated tests, accessibility checks, security review, and deployment readiness checks.

## Current implementation status

The repository was initially created with a minimal README. This document records the agreed product direction and build plan; it does not mean any application features, integrations, legal reviews, or security controls have already been implemented.

- [ ] Confirm anonymous / confidential reporting policy and disclosure safeguards.
- [ ] Inspect and document the existing repository structure and technology stack.
- [ ] Agree MVP architecture and data model.
- [ ] Implement the first user-visible application slice.
- [ ] Add automated checks and document how to run them locally.

## Development and contribution

Implementation decisions should be documented as the project evolves. Keep changes in focused feature branches, run relevant checks, open pull requests, and merge only after reviewing the diff and test results.
