package evidence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
)

type ManifestVerificationSummary struct {
	Total       int64 `json:"total"`
	Verified    int64 `json:"verified"`
	Missing     int64 `json:"missing"`
	Corrupt     int64 `json:"corrupt"`
	MissingKey  int64 `json:"missing_key"`
	Unavailable int64 `json:"unavailable"`
	Clean       int64 `json:"clean"`
	Pending     int64 `json:"pending"`
	Rejected    int64 `json:"rejected"`
}

// VerifyManifestObjects checks that every manifest row can be opened with the
// recorded encryption-key version and that its complete authenticated stream
// matches the recorded size, SHA-256 digest, and media type. It is read-only;
// it does not scan for malware, promote, delete, or repair any object.
func VerifyManifestObjects(ctx context.Context, db *sql.DB, quarantineStore, cleanStore ObjectStore) (ManifestVerificationSummary, error) {
	var summary ManifestVerificationSummary
	quarantine, quarantineOK := quarantineStore.(*EncryptedStore)
	clean, cleanOK := cleanStore.(*EncryptedStore)
	if db == nil || !quarantineOK || !cleanOK {
		return summary, errors.New("database and encrypted quarantine/clean stores are required")
	}
	lastID := "00000000-0000-0000-0000-000000000000"
	for {
		rows, err := db.QueryContext(ctx, `
			SELECT id::text, storage_object_key, sha256_digest, media_type, byte_size, scan_status, encryption_key_version
			FROM complaint_evidence_objects
			WHERE id > $1::uuid
			ORDER BY id ASC
			LIMIT 100
		`, lastID)
		if err != nil {
			return summary, fmt.Errorf("query evidence manifests for restore verification: %w", err)
		}
		page := make([]manifestVerificationItem, 0, 100)
		for rows.Next() {
			var item manifestVerificationItem
			var digest []byte
			var keyVersion int64
			if err := rows.Scan(&item.ID, &item.ObjectKey, &digest, &item.Info.MediaType, &item.Info.Size, &item.Status, &keyVersion); err != nil {
				_ = rows.Close()
				return summary, fmt.Errorf("read evidence manifest for restore verification: %w", err)
			}
			if len(digest) == len(item.Info.SHA256) {
				copy(item.Info.SHA256[:], digest)
			} else {
				item.InvalidDigest = true
			}
			item.KeyVersion = keyVersion
			page = append(page, item)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return summary, fmt.Errorf("iterate evidence manifests for restore verification: %w", err)
		}
		_ = rows.Close()
		if len(page) == 0 {
			break
		}
		lastID = page[len(page)-1].ID
		for _, item := range page {
			if err := ctx.Err(); err != nil {
				return summary, err
			}
			summary.Total++
			switch item.Status {
			case string(ScanClean):
				summary.Clean++
			case string(ScanPending):
				summary.Pending++
			case string(ScanRejected):
				summary.Rejected++
			default:
				summary.Corrupt++
				continue
			}
			if item.InvalidDigest || item.Info.Size <= 0 || item.Info.Size > MaxEvidenceBytes ||
				item.KeyVersion <= 0 || item.KeyVersion > int64(maxEvidenceKeyVersion) {
				if item.KeyVersion <= 0 || item.KeyVersion > int64(maxEvidenceKeyVersion) {
					summary.MissingKey++
				} else {
					summary.Corrupt++
				}
				continue
			}
			version := uint32(item.KeyVersion)
			var reader io.ReadCloser
			var openErr error
			switch item.Status {
			case string(ScanClean):
				reader, openErr = clean.OpenVersion(ctx, item.ObjectKey, version)
			case string(ScanRejected):
				reader, openErr = quarantine.OpenVersion(ctx, item.ObjectKey, version)
			case string(ScanPending):
				reader, openErr = quarantine.OpenVersion(ctx, item.ObjectKey, version)
				if errors.Is(openErr, os.ErrNotExist) {
					reader, openErr = clean.OpenVersion(ctx, item.ObjectKey, version)
				}
			}
			if openErr != nil {
				switch {
				case errors.Is(openErr, ErrEvidenceKeyVersionUnavailable):
					summary.MissingKey++
				case errors.Is(openErr, os.ErrNotExist):
					summary.Missing++
				case errors.Is(openErr, ErrEvidenceKeyVersionMismatch):
					summary.Corrupt++
				default:
					summary.Unavailable++
				}
				continue
			}
			verifyErr := verifyEvidenceObject(reader, item.Info)
			closeErr := reader.Close()
			if verifyErr != nil || closeErr != nil {
				summary.Corrupt++
				continue
			}
			summary.Verified++
		}
	}
	return summary, nil
}

type manifestVerificationItem struct {
	ID            string
	ObjectKey     string
	Info          ObjectInfo
	Status        string
	KeyVersion    int64
	InvalidDigest bool
}
