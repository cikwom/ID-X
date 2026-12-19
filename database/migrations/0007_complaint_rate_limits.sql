-- Store only short-lived HMAC fingerprints and counters; never store client IP addresses.
CREATE TABLE complaint_rate_limit_buckets (
    bucket_hash BYTEA PRIMARY KEY CHECK (octet_length(bucket_hash) = 32),
    window_started_at TIMESTAMPTZ NOT NULL,
    request_count INTEGER NOT NULL CHECK (request_count > 0),
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX complaint_rate_limit_buckets_expires_at_idx
    ON complaint_rate_limit_buckets (expires_at);

COMMENT ON TABLE complaint_rate_limit_buckets IS
    'Short-lived distributed abuse-prevention counters keyed by HMAC-SHA-256; contains no raw IP addresses or reporter identity.';
COMMENT ON COLUMN complaint_rate_limit_buckets.bucket_hash IS
    'HMAC-SHA-256 of an endpoint scope and normalised client network address; key is held outside the database.';
COMMENT ON COLUMN complaint_rate_limit_buckets.expires_at IS
    'Cleanup deadline for this short-lived rate-limit bucket.';
