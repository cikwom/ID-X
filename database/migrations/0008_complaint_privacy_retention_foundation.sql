-- Privacy governance foundation for complaint data.
-- No retention periods are seeded: durations require qualified Nigerian legal/privacy approval.
-- No automated deletion is enabled by this migration.

CREATE TABLE complaint_retention_policies (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    data_category TEXT NOT NULL CHECK (data_category IN (
        'complaint_content', 'reporter_contact', 'status_events',
        'complaint_audit', 'rate_limit_fingerprints', 'evidence',
        'infrastructure_logs'
    )),
    policy_version INTEGER NOT NULL CHECK (policy_version > 0),
    retention_days INTEGER CHECK (retention_days IS NULL OR retention_days > 0),
    legal_basis_code TEXT,
    approval_reference_hash BYTEA CHECK (
        approval_reference_hash IS NULL OR octet_length(approval_reference_hash) = 32
    ),
    approved_by_admin_user_id UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    approved_at TIMESTAMPTZ,
    effective_from TIMESTAMPTZ,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (data_category, policy_version),
    CHECK (
        NOT is_active OR (
            retention_days IS NOT NULL
            AND legal_basis_code IS NOT NULL
            AND length(legal_basis_code) BETWEEN 1 AND 80
            AND approved_by_admin_user_id IS NOT NULL
            AND approved_at IS NOT NULL
            AND effective_from IS NOT NULL
            AND approval_reference_hash IS NOT NULL
        )
    )
);

CREATE UNIQUE INDEX complaint_retention_one_active_policy_per_category
    ON complaint_retention_policies(data_category)
    WHERE is_active = TRUE;

COMMENT ON TABLE complaint_retention_policies IS
    'Versioned, explicitly approved retention schedules. Empty by default; no category is eligible for automated deletion without documented approval.';
COMMENT ON COLUMN complaint_retention_policies.retention_days IS
    'NULL means no approved duration has been set. Do not invent or infer a duration.';
COMMENT ON COLUMN complaint_retention_policies.approval_reference_hash IS
    'SHA-256 digest of an external approval record reference; do not store legal correspondence or personal data here.';

CREATE FUNCTION protect_complaint_retention_policy() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'complaint retention policies cannot be deleted';
    END IF;
    IF (to_jsonb(NEW) - 'is_active') IS DISTINCT FROM (to_jsonb(OLD) - 'is_active') THEN
        RAISE EXCEPTION 'complaint retention policy versions are immutable';
    END IF;
    IF OLD.is_active = FALSE OR NEW.is_active = TRUE THEN
        RAISE EXCEPTION 'retention policy may only be deactivated';
    END IF;
    RETURN NEW;
END;
$function$;

CREATE TRIGGER complaint_retention_policies_immutable
    BEFORE UPDATE OR DELETE ON complaint_retention_policies
    FOR EACH ROW EXECUTE FUNCTION protect_complaint_retention_policy();

CREATE TABLE complaint_legal_holds (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    complaint_id UUID NOT NULL REFERENCES complaints(id) ON DELETE RESTRICT,
    reason_code TEXT NOT NULL CHECK (reason_code IN (
        'legal_request', 'active_investigation', 'preservation_notice',
        'dispute', 'other'
    )),
    reference_hash BYTEA CHECK (reference_hash IS NULL OR octet_length(reference_hash) = 32),
    placed_by_admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE RESTRICT,
    placed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    released_by_admin_user_id UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    released_at TIMESTAMPTZ,
    release_reason_code TEXT CHECK (
        release_reason_code IS NULL OR release_reason_code IN (
            'expired', 'withdrawn', 'authority_confirmed', 'review_completed', 'other'
        )
    ),
    CHECK (
        (released_at IS NULL AND released_by_admin_user_id IS NULL AND release_reason_code IS NULL)
        OR
        (released_at IS NOT NULL AND released_by_admin_user_id IS NOT NULL AND release_reason_code IS NOT NULL)
    )
);

CREATE UNIQUE INDEX complaint_legal_holds_one_active_per_case
    ON complaint_legal_holds(complaint_id)
    WHERE released_at IS NULL;

CREATE INDEX complaint_legal_holds_case_history
    ON complaint_legal_holds(complaint_id, placed_at DESC);

CREATE FUNCTION protect_complaint_legal_hold() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'complaint legal holds cannot be deleted';
    END IF;
    IF (to_jsonb(NEW) - ARRAY['released_by_admin_user_id', 'released_at', 'release_reason_code'])
       IS DISTINCT FROM
       (to_jsonb(OLD) - ARRAY['released_by_admin_user_id', 'released_at', 'release_reason_code']) THEN
        RAISE EXCEPTION 'complaint legal hold details are immutable';
    END IF;
    IF OLD.released_at IS NOT NULL OR NEW.released_at IS NULL THEN
        RAISE EXCEPTION 'an active legal hold may only be released once';
    END IF;
    RETURN NEW;
END;
$function$;

CREATE TRIGGER complaint_legal_holds_protected
    BEFORE UPDATE OR DELETE ON complaint_legal_holds
    FOR EACH ROW EXECUTE FUNCTION protect_complaint_legal_hold();

COMMENT ON TABLE complaint_legal_holds IS
    'Auditable preservation holds. Active holds prevent complaint deletion; hold records cannot be deleted and may only be released once by a recorded administrator.';

CREATE FUNCTION prevent_complaint_delete_under_legal_hold() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    IF EXISTS (
        SELECT 1 FROM complaint_legal_holds
        WHERE complaint_id = OLD.id AND released_at IS NULL
    ) THEN
        RAISE EXCEPTION 'complaint is protected by an active legal hold';
    END IF;
    RETURN OLD;
END;
$function$;

CREATE TRIGGER complaints_respect_legal_holds
    BEFORE DELETE ON complaints
    FOR EACH ROW EXECUTE FUNCTION prevent_complaint_delete_under_legal_hold();

CREATE TABLE complaint_privacy_requests (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    complaint_id UUID NOT NULL REFERENCES complaints(id) ON DELETE RESTRICT,
    request_type TEXT NOT NULL CHECK (request_type IN (
        'access', 'correction', 'erasure', 'restriction', 'objection'
    )),
    status TEXT NOT NULL DEFAULT 'received' CHECK (status IN (
        'received', 'identity_review', 'under_review', 'approved',
        'rejected', 'paused_legal_hold', 'completed'
    )),
    verification_status TEXT NOT NULL DEFAULT 'pending' CHECK (verification_status IN (
        'pending', 'verified', 'not_required', 'unable_to_verify'
    )),
    decision_code TEXT CHECK (decision_code IS NULL OR length(decision_code) BETWEEN 1 AND 80),
    created_by_admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE RESTRICT,
    reviewed_by_admin_user_id UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    CHECK (
        (status IN ('approved', 'rejected', 'completed') AND resolved_at IS NOT NULL AND reviewed_by_admin_user_id IS NOT NULL)
        OR
        (status NOT IN ('approved', 'rejected', 'completed') AND resolved_at IS NULL)
    )
);

CREATE INDEX complaint_privacy_requests_case_history
    ON complaint_privacy_requests(complaint_id, requested_at DESC);

COMMENT ON TABLE complaint_privacy_requests IS
    'Minimal administrative register for data-subject requests. Do not store requester identity, contact details, complaint content, or legal correspondence in this table; use separately protected channels and audited access.';
