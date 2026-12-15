# ID-X administrator access design

## Scope of this slice

This change establishes the PostgreSQL persistence foundation for administrator accounts, opaque sessions, and append-only audit events. It does **not** implement login endpoints, password verification, session cookies, role middleware, administrator provisioning, or directory write operations. Those remain required before any administrator interface or write route is enabled.

## Roles and least privilege

The initial role vocabulary is:

| Role | Intended authority |
| --- | --- |
| `platform_admin` | Manage administrator accounts and platform configuration; cannot bypass audit requirements. |
| `directory_manager` | Manage agency, command, jurisdiction, and officer directory drafts; cannot self-approve verification. |
| `verifier` | Review source material and approve, reject, or revoke verification; cannot manage users or publish arbitrary records. |
| `auditor` | Read audit history and approved administrative metadata; no write permissions. |

Role names in the schema are not permission enforcement. Every API route must use an explicit server-side permission check and deny by default. A directory manager must not approve their own submitted changes. High-impact actions should require a second authorised reviewer.

## Account and session requirements for the next implementation slice

- No public administrator registration endpoint.
- Provision the first administrator through a one-time, controlled bootstrap operation; do not hard-code credentials or create a default account in migrations.
- Store only a modern adaptive password hash (Argon2id preferred; bcrypt acceptable with a reviewed cost).
- Use cryptographically random opaque session tokens; store only SHA-256 token digests in PostgreSQL.
- Use HttpOnly, Secure, SameSite cookies in production; short, bounded session lifetime; rotate session IDs after authentication and privilege changes.
- Bind state-changing cookie-authenticated requests to a CSRF token and validate Origin/Host.
- Rate-limit login attempts, use generic authentication errors, and enforce temporary lockout/backoff without leaking whether an email exists.
- Revoke sessions when an account is disabled, password changes, or role changes.
- Never log passwords, raw session tokens, CSRF tokens, or complaint/evidence content.

## Audit event requirements

- Record authentication successes/failures, account provisioning/disablement, role changes, directory edits, verification decisions, exports, and privileged access.
- Store actor, action, resource, outcome, timestamp, and minimal non-sensitive metadata.
- Never place secrets, reporter identities, complaint narratives, or raw evidence in audit metadata.
- Audit records are append-only through ordinary application SQL. The database trigger is a defence against accidental mutation, not protection against a database owner/superuser; restrict database roles and export logs to independently controlled retention.
- Alert on unusual privileged access and review high-impact events.

## Data protection and operational boundaries

The migration creates tables only. It creates no users, sessions, or live agency data. Apply it only to a disposable test database during CI until a real environment, backup/restore procedure, secrets management, privacy retention policy, and qualified Nigerian legal/privacy review are in place.

Before live use, conduct an independent security review of account recovery, MFA policy, session revocation, CSRF/origin validation, rate limiting, audit retention, database privileges, and incident response.
