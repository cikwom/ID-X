-- Append-only record of retention previews.
-- This is a dry-run audit register only: it never authorises or performs deletion.
CREATE TABLE complaint_retention_review_runs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requested_by_admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE RESTRICT,
    mode TEXT NOT NULL DEFAULT 'dry_run' CHECK (mode = 'dry_run'),
    policy_snapshot JSONB NOT NULL CHECK (jsonb_typeof(policy_snapshot) = 'array'),
    category_results JSONB NOT NULL CHECK (jsonb_typeof(category_results) = 'array'),
    active_legal_hold_count BIGINT NOT NULL CHECK (active_legal_hold_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX complaint_retention_review_runs_created
    ON complaint_retention_review_runs(created_at DESC, id DESC);

CREATE FUNCTION prevent_complaint_retention_review_mutation() RETURNS trigger
LANGUAGE plpgsql AS $function$
BEGIN
    RAISE EXCEPTION 'retention review history is append-only';
END;
$function$;

CREATE TRIGGER complaint_retention_review_runs_immutable
    BEFORE UPDATE OR DELETE ON complaint_retention_review_runs
    FOR EACH ROW EXECUTE FUNCTION prevent_complaint_retention_review_mutation();

COMMENT ON TABLE complaint_retention_review_runs IS
    'Append-only dry-run retention previews. Contains aggregate counts and policy snapshots only; no complaint IDs, personal data, or deletion actions.';
