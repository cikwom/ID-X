-- Add immutable audit history and database-enforced transitions for privacy requests.
-- This records administrative handling only; it does not execute access, correction,
-- restriction, erasure, anonymisation, or retention actions.

CREATE TABLE complaint_privacy_request_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    privacy_request_id BIGINT NOT NULL REFERENCES complaint_privacy_requests(id) ON DELETE RESTRICT,
    actor_admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE RESTRICT,
    action TEXT NOT NULL CHECK (action IN ('request_registered', 'request_updated')),
    from_status TEXT,
    to_status TEXT NOT NULL,
    verification_status TEXT NOT NULL,
    decision_code TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX complaint_privacy_request_events_history
    ON complaint_privacy_request_events(privacy_request_id, created_at, id);

CREATE FUNCTION protect_complaint_privacy_request() RETURNS trigger
LANGUAGE plpgsql AS $function$
DECLARE
    has_active_hold BOOLEAN;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'privacy requests cannot be deleted';
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF NEW.complaint_id IS DISTINCT FROM OLD.complaint_id
           OR NEW.request_type IS DISTINCT FROM OLD.request_type
           OR NEW.created_by_admin_user_id IS DISTINCT FROM OLD.created_by_admin_user_id
           OR NEW.requested_at IS DISTINCT FROM OLD.requested_at THEN
            RAISE EXCEPTION 'privacy request identity fields are immutable';
        END IF;

        IF NEW.status IS DISTINCT FROM OLD.status AND NOT (
            (OLD.status = 'received' AND NEW.status IN ('identity_review', 'under_review', 'paused_legal_hold')) OR
            (OLD.status = 'identity_review' AND NEW.status IN ('under_review', 'paused_legal_hold')) OR
            (OLD.status = 'under_review' AND NEW.status IN ('approved', 'rejected', 'paused_legal_hold')) OR
            (OLD.status = 'paused_legal_hold' AND NEW.status = 'under_review') OR
            (OLD.status = 'approved' AND NEW.status = 'completed')
        ) THEN
            RAISE EXCEPTION 'invalid privacy request status transition';
        END IF;

        IF NEW.verification_status IS DISTINCT FROM OLD.verification_status
           AND NOT (
             OLD.verification_status = 'pending'
             AND NEW.verification_status IN ('verified', 'not_required', 'unable_to_verify')
           ) THEN
            RAISE EXCEPTION 'invalid privacy request verification transition';
        END IF;
    END IF;

    IF NEW.status IN ('approved', 'rejected', 'completed') THEN
        IF NEW.reviewed_by_admin_user_id IS NULL OR NEW.decision_code IS NULL
           OR NEW.resolved_at IS NULL THEN
            RAISE EXCEPTION 'resolved privacy requests require reviewer, decision, and timestamp';
        END IF;
    END IF;

    -- An erasure request under an active legal hold cannot be approved.
    -- Record the pause instead; no complaint data is deleted by this trigger.
    IF NEW.request_type = 'erasure' AND NEW.status = 'approved' THEN
        SELECT EXISTS (
            SELECT 1 FROM complaint_legal_holds
            WHERE complaint_id = NEW.complaint_id AND released_at IS NULL
        ) INTO has_active_hold;
        IF has_active_hold THEN
            NEW.status := 'paused_legal_hold';
            NEW.resolved_at := NULL;
            NEW.decision_code := 'active_legal_hold';
        END IF;
    END IF;

    RETURN NEW;
END;
$function$;

CREATE TRIGGER complaint_privacy_requests_protected
    BEFORE UPDATE OR DELETE ON complaint_privacy_requests
    FOR EACH ROW EXECUTE FUNCTION protect_complaint_privacy_request();

CREATE FUNCTION audit_complaint_privacy_request() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    INSERT INTO complaint_privacy_request_events (
        privacy_request_id, actor_admin_user_id, action, from_status,
        to_status, verification_status, decision_code
    ) VALUES (
        NEW.id,
        CASE WHEN TG_OP = 'INSERT' THEN NEW.created_by_admin_user_id
             ELSE COALESCE(NEW.reviewed_by_admin_user_id, NEW.created_by_admin_user_id) END,
        CASE WHEN TG_OP = 'INSERT' THEN 'request_registered' ELSE 'request_updated' END,
        CASE WHEN TG_OP = 'INSERT' THEN NULL ELSE OLD.status END,
        NEW.status,
        NEW.verification_status,
        NEW.decision_code
    );
    RETURN NEW;
END;
$function$;

CREATE TRIGGER complaint_privacy_requests_audit_insert
    AFTER INSERT ON complaint_privacy_requests
    FOR EACH ROW EXECUTE FUNCTION audit_complaint_privacy_request();

CREATE TRIGGER complaint_privacy_requests_audit_update
    AFTER UPDATE ON complaint_privacy_requests
    FOR EACH ROW EXECUTE FUNCTION audit_complaint_privacy_request();


CREATE FUNCTION prevent_complaint_privacy_request_event_mutation() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    RAISE EXCEPTION 'privacy request event history is append-only';
END;
$function$;

CREATE TRIGGER complaint_privacy_request_events_immutable
    BEFORE UPDATE OR DELETE ON complaint_privacy_request_events
    FOR EACH ROW EXECUTE FUNCTION prevent_complaint_privacy_request_event_mutation();

COMMENT ON TABLE complaint_privacy_request_events IS
    'Append-only administrative history for privacy-request workflow metadata. Never store requester identity, contact details, complaint content, evidence, or legal correspondence here.';
