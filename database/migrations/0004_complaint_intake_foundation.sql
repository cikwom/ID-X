-- Secure complaint intake foundation.
-- Sensitive narrative, officer details, landmarks, alternate agency labels, and
-- confidential reporter contact details are encrypted by the application.
-- Never add plaintext complaint content or reporter identity to audit metadata.

CREATE TABLE complaints (
    id UUID PRIMARY KEY,
    case_reference_hash BYTEA NOT NULL UNIQUE
        CHECK (octet_length(case_reference_hash) = 32),
    case_reference_hint CHAR(4) NOT NULL
        CHECK (length(case_reference_hint) = 4),
    reporter_mode TEXT NOT NULL
        CHECK (reporter_mode IN ('anonymous', 'confidential')),
    agency_id UUID REFERENCES agencies(id) ON DELETE RESTRICT,
    agency_unknown BOOLEAN NOT NULL DEFAULT FALSE,
    agency_label_ciphertext BYTEA,
    jurisdiction_id UUID REFERENCES jurisdictions(id) ON DELETE RESTRICT,
    location_type TEXT NOT NULL
        CHECK (location_type IN (
            'highway_road', 'checkpoint', 'station_office',
            'other_public_location', 'unknown'
        )),
    landmark_ciphertext BYTEA,
    encounter_date DATE,
    approximate_time TIME,
    officer_identification_status TEXT NOT NULL
        CHECK (officer_identification_status IN ('known', 'partial', 'unavailable', 'unknown')),
    officer_name_ciphertext BYTEA,
    service_number_ciphertext BYTEA,
    officer_description_ciphertext BYTEA,
    unit_vehicle_details_ciphertext BYTEA,
    narrative_ciphertext BYTEA NOT NULL,
    encryption_key_version SMALLINT NOT NULL DEFAULT 1
        CHECK (encryption_key_version > 0),
    status TEXT NOT NULL DEFAULT 'received'
        CHECK (status IN (
            'received', 'under_review', 'referred', 'awaiting_response',
            'resolved', 'closed', 'rejected', 'duplicate'
        )),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (agency_id IS NOT NULL AND agency_unknown = FALSE AND agency_label_ciphertext IS NULL)
        OR
        (agency_id IS NULL AND agency_unknown = TRUE AND agency_label_ciphertext IS NULL)
        OR
        (agency_id IS NULL AND agency_unknown = FALSE AND agency_label_ciphertext IS NOT NULL)
    )
);

CREATE INDEX idx_complaints_status_created
    ON complaints(status, created_at DESC);
CREATE INDEX idx_complaints_agency_status
    ON complaints(agency_id, status, created_at DESC)
    WHERE agency_id IS NOT NULL;
CREATE INDEX idx_complaints_jurisdiction_created
    ON complaints(jurisdiction_id, created_at DESC)
    WHERE jurisdiction_id IS NOT NULL;

-- Confidential contact data is deliberately isolated from complaint content.
-- Only a future, separately authorised privacy/case workflow may decrypt it.
CREATE TABLE complaint_reporter_contacts (
    complaint_id UUID PRIMARY KEY REFERENCES complaints(id) ON DELETE CASCADE,
    contact_ciphertext BYTEA NOT NULL,
    encryption_key_version SMALLINT NOT NULL
        CHECK (encryption_key_version > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE FUNCTION enforce_confidential_contact_only() RETURNS trigger
LANGUAGE plpgsql AS $function$
DECLARE
    mode TEXT;
BEGIN
    SELECT reporter_mode INTO mode
    FROM complaints
    WHERE id = NEW.complaint_id;
    IF mode IS DISTINCT FROM 'confidential' THEN
        RAISE EXCEPTION 'reporter contact details may only be stored for confidential reports';
    END IF;
    RETURN NEW;
END;
$function$;

CREATE TRIGGER complaint_contacts_confidential_only
    BEFORE INSERT OR UPDATE ON complaint_reporter_contacts
    FOR EACH ROW EXECUTE FUNCTION enforce_confidential_contact_only();

CREATE TABLE complaint_status_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    complaint_id UUID NOT NULL REFERENCES complaints(id) ON DELETE CASCADE,
    status TEXT NOT NULL
        CHECK (status IN (
            'received', 'under_review', 'referred', 'awaiting_response',
            'resolved', 'closed', 'rejected', 'duplicate'
        )),
    visibility TEXT NOT NULL
        CHECK (visibility IN ('public', 'internal')),
    public_message TEXT,
    actor_admin_user_id UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (visibility = 'public' AND public_message IS NOT NULL
            AND length(public_message) BETWEEN 1 AND 500)
        OR
        (visibility = 'internal' AND public_message IS NULL)
    )
);

CREATE INDEX idx_complaint_status_events_case_created
    ON complaint_status_events(complaint_id, created_at ASC);

CREATE TABLE complaint_audit_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    complaint_id UUID NOT NULL REFERENCES complaints(id) ON DELETE RESTRICT,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('system', 'admin')),
    actor_admin_user_id UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 120),
    outcome TEXT NOT NULL CHECK (outcome IN ('success', 'denied', 'failure')),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (jsonb_typeof(metadata) = 'object'),
    CHECK (
        (actor_type = 'system' AND actor_admin_user_id IS NULL)
        OR
        (actor_type = 'admin' AND actor_admin_user_id IS NOT NULL)
    )
);

CREATE INDEX idx_complaint_audit_case_created
    ON complaint_audit_events(complaint_id, created_at DESC);

CREATE FUNCTION reject_complaint_audit_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'complaint audit events are append-only';
END;
$$;

CREATE TRIGGER complaint_audit_events_no_update
    BEFORE UPDATE OR DELETE ON complaint_audit_events
    FOR EACH ROW EXECUTE FUNCTION reject_complaint_audit_mutation();

CREATE FUNCTION reject_complaint_status_event_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'complaint status events are append-only';
END;
$$;

CREATE TRIGGER complaint_status_events_no_update
    BEFORE UPDATE OR DELETE ON complaint_status_events
    FOR EACH ROW EXECUTE FUNCTION reject_complaint_status_event_mutation();

COMMENT ON TABLE complaints IS
    'Private complaint records. Sensitive narrative and officer/landmark fields are application-encrypted; never expose through public directory APIs.';
COMMENT ON TABLE complaint_reporter_contacts IS
    'Separately encrypted contact details for confidential reporters; anonymous reports must not create rows here.';
COMMENT ON TABLE complaint_status_events IS
    'Append-only public/internal status timeline; public messages must never contain private complaint details.';
COMMENT ON TABLE complaint_audit_events IS
    'Append-only access/action audit for complaint records; metadata must not contain plaintext complaint or reporter data.';
