-- Require a second factor before any administrator session becomes usable.
ALTER TABLE admin_users
    ADD COLUMN mfa_secret_ciphertext BYTEA,
    ADD COLUMN mfa_enabled_at TIMESTAMPTZ,
    ADD COLUMN mfa_last_used_step BIGINT NOT NULL DEFAULT 0 CHECK (mfa_last_used_step >= 0),
    ADD COLUMN failed_mfa_attempts INTEGER NOT NULL DEFAULT 0 CHECK (failed_mfa_attempts >= 0),
    ADD COLUMN mfa_locked_until TIMESTAMPTZ;

ALTER TABLE admin_users
    ADD CONSTRAINT admin_users_mfa_state_check
    CHECK (mfa_enabled_at IS NULL OR mfa_secret_ciphertext IS NOT NULL);

ALTER TABLE admin_sessions
    ADD COLUMN mfa_verified_at TIMESTAMPTZ;

CREATE TABLE admin_mfa_recovery_codes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    code_hash BYTEA NOT NULL CHECK (octet_length(code_hash) = 32),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at TIMESTAMPTZ,
    UNIQUE (admin_user_id, code_hash)
);

CREATE INDEX idx_admin_mfa_recovery_user_unused
    ON admin_mfa_recovery_codes(admin_user_id, created_at)
    WHERE used_at IS NULL;

COMMENT ON COLUMN admin_users.mfa_secret_ciphertext IS
    'AES-GCM encrypted RFC 6238 TOTP secret; encrypted with the dedicated ID_X_ADMIN_MFA_ENCRYPTION_KEY.';
COMMENT ON COLUMN admin_users.mfa_last_used_step IS
    'Last accepted TOTP time step; prevents replay of the same authenticator code.';
COMMENT ON COLUMN admin_sessions.mfa_verified_at IS
    'A session is authorised for administrator APIs only after this second-factor verification timestamp.';
COMMENT ON TABLE admin_mfa_recovery_codes IS
    'One-time recovery-code SHA-256 digests. Raw recovery codes are shown only once and never stored.';
