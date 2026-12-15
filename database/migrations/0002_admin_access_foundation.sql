-- ID-X administrator access and audit foundation.
-- No default administrator is created. Accounts must be provisioned through a
-- separately authenticated, audited bootstrap/administration process.

CREATE TABLE admin_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN (
        'platform_admin', 'directory_manager', 'verifier', 'auditor'
    )),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    failed_login_attempts INTEGER NOT NULL DEFAULT 0 CHECK (failed_login_attempts >= 0),
    locked_until TIMESTAMPTZ,
    password_changed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT admin_users_email_normalized CHECK (
        email = lower(trim(email)) AND length(email) BETWEEN 3 AND 254
    ),
    CONSTRAINT admin_users_password_hash_nonempty CHECK (length(password_hash) >= 20)
);

CREATE UNIQUE INDEX idx_admin_users_email_unique ON admin_users(email);
CREATE INDEX idx_admin_users_active_role ON admin_users(role) WHERE is_active = TRUE;

-- Only a SHA-256 digest of a cryptographically random opaque token is stored.
-- The raw bearer token is returned once to the browser in a secure cookie.
CREATE TABLE admin_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    csrf_token_hash BYTEA NOT NULL CHECK (octet_length(csrf_token_hash) = 32),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    CHECK (expires_at > created_at)
);

CREATE INDEX idx_admin_sessions_user_expiry
    ON admin_sessions(admin_user_id, expires_at)
    WHERE revoked_at IS NULL;
CREATE INDEX idx_admin_sessions_expiry
    ON admin_sessions(expires_at);

-- Audit metadata must be deliberately minimised by application code. Do not
-- store passwords, session tokens, reporter identities, complaint narratives,
-- evidence, or other sensitive case content in this table.
CREATE TABLE admin_audit_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_admin_id UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 120),
    resource_type TEXT NOT NULL CHECK (length(resource_type) BETWEEN 1 AND 80),
    resource_id TEXT,
    outcome TEXT NOT NULL CHECK (outcome IN ('success', 'denied', 'failure')),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX idx_admin_audit_actor_date
    ON admin_audit_events(actor_admin_id, created_at DESC);
CREATE INDEX idx_admin_audit_resource_date
    ON admin_audit_events(resource_type, resource_id, created_at DESC);
CREATE INDEX idx_admin_audit_created_at
    ON admin_audit_events(created_at DESC);

-- Prevent accidental mutation through ordinary application SQL. Database
-- owners/superusers can still alter triggers; operational controls are required.
CREATE FUNCTION reject_admin_audit_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'admin audit events are append-only';
END;
$$;

CREATE TRIGGER admin_audit_events_no_update
    BEFORE UPDATE OR DELETE ON admin_audit_events
    FOR EACH ROW EXECUTE FUNCTION reject_admin_audit_mutation();
