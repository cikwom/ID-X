# ID-X administrator access design

## Scope of this slice

ID-X now implements administrator login, Argon2id password verification, opaque sessions, CSRF/Origin checks, role middleware, directory workflows, and append-only audit events. The first administrator is provisioned through a one-time bootstrap command; additional scoped roles are provisioned through an audited operator-only CLI. Complaint case access is implemented as role-restricted APIs and is now available through a role-aware complaint workspace in the `/admin` browser dashboard.

## Roles and least privilege

The initial role vocabulary is:

| Role | Intended authority |
| --- | --- |
| `platform_admin` | Manage administrator accounts and platform configuration; cannot bypass audit requirements. |
| `directory_manager` | Manage agency, command, jurisdiction, and officer directory drafts; cannot self-approve verification. |
| `verifier` | Review source material and approve, reject, or revoke verification; cannot manage users or publish arbitrary records. |
| `auditor` | Read audit history and approved administrative metadata; no complaint-content access or write permissions. |
| `case_manager` | Read complaint queue/details and move received cases into ID-X review; cannot access reporter contacts. |
| `privacy_officer` | Decrypt confidential reporter contacts only with a recorded reason; cannot read complaint narrative. |

Role names in the schema are not permission enforcement. Every API route must use an explicit server-side permission check and deny by default. A directory manager must not approve their own submitted changes. High-impact actions should require a second authorised reviewer.

## Account and session requirements for the next implementation slice

- No public administrator registration endpoint.
- Provision the first administrator through a one-time, controlled bootstrap operation; do not hard-code credentials or create a default account in migrations.
- Provision additional scoped roles only through the operator-only `admin-provision` CLI, requiring an existing active platform administrator and privileged database access; do not expose public administrator sign-up.
- Store only a modern adaptive password hash (Argon2id preferred; bcrypt acceptable with a reviewed cost).
- Use cryptographically random opaque session tokens; store only SHA-256 token digests in PostgreSQL.
- Use HttpOnly, Secure, SameSite cookies in production; short, bounded session lifetime; rotate session IDs after authentication and privilege changes.
- Bind state-changing cookie-authenticated requests to a CSRF token and validate Origin/Host.
- Rate-limit login attempts, use generic authentication errors, and enforce temporary lockout/backoff without leaking whether an email exists.
- Revoke sessions when an account is disabled, password changes, or role changes.
- Never log passwords, raw session tokens, CSRF tokens, or complaint/evidence content.

## Audit event requirements

- Record authentication successes/failures, account provisioning/disablement, role changes, directory edits, verification decisions, exports, and privileged access.
- For complaints, record queue metadata views, case detail views/decryption failures, status changes, contact access/denials with reason codes, and audit-trail views.
- Store actor, action, resource, outcome, timestamp, and minimal non-sensitive metadata.
- Never place secrets, reporter identities, complaint narratives, or raw evidence in audit metadata.
- Audit records are append-only through ordinary application SQL. The database trigger is a defence against accidental mutation, not protection against a database owner/superuser; restrict database roles and export logs to independently controlled retention.
- Alert on unusual privileged access and review high-impact events.

## Data protection and operational boundaries

The migration creates tables only. It creates no users, sessions, or live agency data. Apply it only to a disposable test database during CI until a real environment, backup/restore procedure, secrets management, privacy retention policy, and qualified Nigerian legal/privacy review are in place.

Before live use, conduct an independent security review of account recovery, MFA policy, session revocation, CSRF/origin validation, rate limiting, audit retention, database privileges, complaint/contact role separation, and incident response. The complaint administration API is connected to the `/admin` browser UI; the public report form and reporter status screens remain separate unfinished work.
