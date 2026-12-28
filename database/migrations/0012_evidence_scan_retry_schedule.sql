-- Track bounded retry scheduling for pending malware scans without storing raw
-- scanner errors or changing evidence identity/integrity metadata.

ALTER TABLE complaint_evidence_objects
    ADD COLUMN scan_attempt_count INTEGER NOT NULL DEFAULT 0
        CHECK (scan_attempt_count >= 0),
    ADD COLUMN last_scan_attempt_at TIMESTAMPTZ,
    ADD COLUMN next_scan_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN last_scan_error_code TEXT
        CHECK (last_scan_error_code IS NULL OR last_scan_error_code = 'retry_failed');

CREATE INDEX complaint_evidence_pending_scan_idx
    ON complaint_evidence_objects (next_scan_at, created_at)
    WHERE scan_status = 'pending';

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
       OR (OLD.scan_status <> 'pending' AND NEW.scanned_at IS DISTINCT FROM OLD.scanned_at)
       OR NEW.scan_attempt_count < OLD.scan_attempt_count
       OR NEW.scan_attempt_count > OLD.scan_attempt_count + 1
       OR (NEW.scan_attempt_count = OLD.scan_attempt_count AND (
            NEW.last_scan_attempt_at IS DISTINCT FROM OLD.last_scan_attempt_at
            OR NEW.next_scan_at IS DISTINCT FROM OLD.next_scan_at
            OR NEW.last_scan_error_code IS DISTINCT FROM OLD.last_scan_error_code
       ))
       OR (NEW.scan_attempt_count = OLD.scan_attempt_count + 1 AND NEW.last_scan_attempt_at IS NULL) THEN
        RAISE EXCEPTION 'complaint evidence identity or scan retry metadata is invalid';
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
