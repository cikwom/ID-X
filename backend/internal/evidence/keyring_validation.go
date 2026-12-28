package evidence

import (
	"context"
	"database/sql"
	"fmt"
)

// ValidateManifestKeyVersions prevents an API instance from starting with a
// keyring that cannot decrypt one or more versions referenced by live evidence
// manifests. Backups must be inventoried separately before old keys are retired.
func ValidateManifestKeyVersions(ctx context.Context, db *sql.DB, processor *Processor) error {
	if db == nil || processor == nil {
		return fmt.Errorf("database and evidence processor are required for keyring validation")
	}
	if _, ok := processor.KeyVersion(); !ok {
		return fmt.Errorf("quarantine and clean evidence stores must share the same active key version")
	}
	rows, err := db.QueryContext(ctx, `
		SELECT DISTINCT encryption_key_version
		FROM complaint_evidence_objects
		ORDER BY encryption_key_version
	`)
	if err != nil {
		return fmt.Errorf("read evidence manifest key versions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return fmt.Errorf("read evidence manifest key version: %w", err)
		}
		if version <= 0 || version > int64(maxEvidenceKeyVersion) || !processor.HasKeyVersion(uint32(version)) {
			return fmt.Errorf("evidence manifests reference encryption key version %d missing from configured keyring", version)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate evidence manifest key versions: %w", err)
	}
	return nil
}
