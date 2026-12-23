-- Preserve precise incident-location provenance and establish a private evidence manifest.
-- Coordinates and capture metadata are encrypted by the application. This migration
-- does not provision object storage, accept uploads, or enable complaint intake.

ALTER TABLE complaints
    ADD COLUMN incident_location_ciphertext BYTEA,
    ADD COLUMN location_capture_method TEXT NOT NULL DEFAULT 'unavailable'
        CHECK (location_capture_method IN ('device_gps', 'map_pin', 'manually_described', 'unavailable')),
    ADD COLUMN location_accuracy_m NUMERIC(10,2),
    ADD COLUMN location_captured_at TIMESTAMPTZ,
    ADD COLUMN incident_timezone TEXT NOT NULL DEFAULT 'Africa/Lagos',
    ADD COLUMN incident_time_precision TEXT NOT NULL DEFAULT 'unknown'
        CHECK (incident_time_precision IN ('exact', 'approximate', 'unknown')),
    ADD COLUMN incident_time_source TEXT NOT NULL DEFAULT 'reporter'
        CHECK (incident_time_source IN ('reporter', 'device_clock', 'unknown'));

ALTER TABLE complaints
    ADD CONSTRAINT complaints_location_accuracy_valid
        CHECK (location_accuracy_m IS NULL OR (location_accuracy_m >= 0 AND location_accuracy_m <= 100000)),
    ADD CONSTRAINT complaints_gps_location_has_provenance
        CHECK (
            location_capture_method <> 'device_gps'
            OR (incident_location_ciphertext IS NOT NULL AND location_accuracy_m IS NOT NULL AND location_captured_at IS NOT NULL)
        ),
    ADD CONSTRAINT complaints_location_provenance_consistent
        CHECK (
            location_capture_method = 'device_gps'
            OR location_accuracy_m IS NULL
        ),
    ADD CONSTRAINT complaints_incident_timezone_nonempty
        CHECK (length(incident_timezone) BETWEEN 1 AND 80);

COMMENT ON COLUMN complaints.incident_location_ciphertext IS
    'Application-encrypted JSON latitude/longitude bound to complaint ID and incident_location AAD; never public.';
COMMENT ON COLUMN complaints.location_accuracy_m IS
    'Device-reported horizontal accuracy in metres; not a guarantee of incident-location truth.';
COMMENT ON COLUMN complaints.location_captured_at IS
    'Timestamp supplied by the device when GPS coordinates were captured, distinct from incident time and report submission time.';
COMMENT ON COLUMN complaints.incident_timezone IS
    'IANA timezone used to interpret the reporter-supplied local incident date/time; default Nigeria timezone pending explicit UI selection.';
COMMENT ON COLUMN complaints.incident_time_precision IS
    'Reporter declaration of whether the incident time is exact, approximate, or unknown.';
COMMENT ON COLUMN complaints.incident_time_source IS
    'Provenance of the incident-time value; device clock metadata is not proof of the event time.';

CREATE TABLE complaint_evidence_objects (
    id UUID PRIMARY KEY,
    complaint_id UUID NOT NULL REFERENCES complaints(id) ON DELETE RESTRICT,
    storage_object_key TEXT NOT NULL UNIQUE
        CHECK (length(storage_object_key) BETWEEN 20 AND 240),
    sha256_digest BYTEA NOT NULL CHECK (octet_length(sha256_digest) = 32),
    media_type TEXT NOT NULL CHECK (media_type IN (
        'image/jpeg', 'image/png', 'image/webp', 'image/heic',
        'video/mp4', 'video/webm', 'application/pdf'
    )),
    byte_size BIGINT NOT NULL CHECK (byte_size BETWEEN 1 AND 104857600),
    scan_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (scan_status IN ('pending', 'clean', 'rejected')),
    captured_at TIMESTAMPTZ,
    capture_metadata_ciphertext BYTEA,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    scanned_at TIMESTAMPTZ,
    CHECK (
        (scan_status = 'pending' AND scanned_at IS NULL)
        OR (scan_status IN ('clean', 'rejected') AND scanned_at IS NOT NULL)
    )
);

CREATE INDEX complaint_evidence_objects_case_created
    ON complaint_evidence_objects(complaint_id, created_at);

CREATE FUNCTION protect_complaint_evidence_object() RETURNS trigger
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

CREATE TRIGGER complaint_evidence_objects_protected
    BEFORE INSERT OR UPDATE OR DELETE ON complaint_evidence_objects
    FOR EACH ROW EXECUTE FUNCTION protect_complaint_evidence_object();

COMMENT ON TABLE complaint_evidence_objects IS
    'Private evidence manifest only. Object bytes must live in private encrypted object storage; never expose object keys or public URLs. Uploads remain disabled until storage, malware scanning, access audit, and retention controls are implemented.';
