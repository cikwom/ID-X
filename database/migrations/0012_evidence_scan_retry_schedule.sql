-- Add durable retry scheduling for pending malware scans.
-- Retry metadata is mutable only while an evidence object remains pending.

ALTER TABLE complaint_evidence_objects
    ADD COLUMN scan_attempt_count INTEGER NOT NULL DEFAULT 0
        CHECK (scan_attempt_count BETWEEN 0 AND 1000),
    ADD COLUMN next_scan_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX complaint_evidence_pending_scan_schedule
    ON complaint_evidence_objects(next_scan_at, created_at)
    WHERE scan_status = 'pending';

CREATE OR REPLACE FUNCTION protect_complaint_evidence_object() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.scan_status <> 'pending' OR NEW.scanned_at IS NOT NULL
           OR NEW.scan_attempt_count <> 0 THEN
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
    IF NEW.scan_attempt_count IS DISTINCT FROM OLD.scan_attempt_count
       OR NEW.next_scan_at IS DISTINCT FROM OLD.next_scan_at THEN
        IF OLD.scan_status <> 'pending'
           OR NEW.scan_status <> 'pending'
           OR NEW.scan_attempt_count <> OLD.scan_attempt_count + 1
           OR NEW.next_scan_at <= OLD.next_scan_at THEN
            RAISE EXCEPTION 'invalid pending evidence retry schedule transition';
        END IF;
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

COMMENT ON COLUMN complaint_evidence_objects.scan_attempt_count IS
    'Number of deferred retry attempts after scanner or storage failures; capped at 1000 for operational escalation.';
COMMENT ON COLUMN complaint_evidence_objects.next_scan_at IS
    'Earliest time a pending evidence object may be retried; updated with bounded exponential backoff.';
