-- Record the evidence encryption key version required to decrypt each object.
-- This is metadata only; no evidence objects are created or re-encrypted by this migration.

ALTER TABLE complaint_evidence_objects
    ADD COLUMN encryption_key_version INTEGER NOT NULL DEFAULT 1
        CHECK (encryption_key_version > 0);

COMMENT ON COLUMN complaint_evidence_objects.encryption_key_version IS
    'Version identifier for the external AES-256-GCM evidence encryption key; key material is never stored in PostgreSQL.';
