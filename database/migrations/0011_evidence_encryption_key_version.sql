-- Record the evidence encryption key version required to decrypt each object.
-- This is metadata only; no evidence objects are created or re-encrypted by this migration.

ALTER TABLE complaint_evidence_objects
    ADD COLUMN encryption_key_version INTEGER NOT NULL DEFAULT 1
        CHECK (encryption_key_version > 0);

COMMENT ON COLUMN complaint_evidence_objects.encryption_key_version IS
    'Version identifier for the external AES-256-GCM evidence encryption key; key material is never stored in PostgreSQL.';


-- The key version is part of the immutable evidence identity. Keep it under the
-- same database guard as the storage key and content digest.
CREATE OR REPLACE FUNCTION protect_complaint_evidence_object() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.scan_status <> 'pending' OR NEW.scanned_at IS NOT NULL THEN
            RAISE EXCEPTION 'new complaint evidence must enter pending scan';
        END IF;
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'complaint evidence metadata cannot be deleted outside an approved retention workflow';
    END IF;
    IF NEW.id IS DISTINCT FROM OLD.id
       OR NEW.complaint_id IS DISTINCT FROM OLD.complaint_id
       OR NEW.storage_object_key IS DISTINCT FROM OLD.storage_object_key
       OR NEW.sha256_digest IS DISTINCT FROM OLD.sha256_digest
       OR NEW.media_type IS DISTINCT FROM OLD.media_type
       OR NEW.byte_size IS DISTINCT FROM OLD.byte_size
       OR NEW.encryption_key_version IS DISTINCT FROM OLD.encryption_key_version
       OR NEW.captured_at IS DISTINCT FROM OLD.captured_at
       OR NEW.capture_metadata_ciphertext IS DISTINCT FROM OLD.capture_metadata_ciphertext
       OR NEW.created_at IS DISTINCT FROM OLD.created_at
       OR (OLD.scan_status <> 'pending' AND NEW.scanned_at IS DISTINCT FROM OLD.scanned_at) THEN
        RAISE EXCEPTION 'complaint evidence identity and integrity metadata are immutable';
    END IF;
    IF NEW.scan_status IS DISTINCT FROM OLD.scan_status AND NOT (
        OLD.scan_status = 'pending' AND NEW.scan_status IN ('clean', 'rejected')
        AND NEW.scanned_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'invalid complaint evidence scan transition';
    END IF;
    RETURN NEW;
END;
$function$;
