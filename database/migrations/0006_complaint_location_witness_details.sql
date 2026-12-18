-- Store additional encounter-location and consented witness details encrypted at rest.
ALTER TABLE complaints
    ADD COLUMN location_details_ciphertext BYTEA,
    ADD COLUMN witness_details_ciphertext BYTEA,
    ADD COLUMN witness_consent_confirmed BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE complaints
    ADD CONSTRAINT complaints_witness_consent_check CHECK (witness_details_ciphertext IS NULL OR witness_consent_confirmed);

COMMENT ON COLUMN complaints.location_details_ciphertext IS
    'AES-256-GCM ciphertext for road, checkpoint, station, office, or other location detail; never returned publicly.';
COMMENT ON COLUMN complaints.witness_details_ciphertext IS
    'AES-256-GCM ciphertext for witness information supplied with the reporter confirmation that the witness consented; never returned publicly.';

COMMENT ON COLUMN complaints.witness_consent_confirmed IS
    'Records that the reporter confirmed consent before submitting encrypted witness details.';
