package evidence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"
)

type pendingEvidence struct {
	ID        string
	ObjectKey string
	Info      ObjectInfo
	Attempts  int
	KeyVersion uint32
}

func (p Processor) RetryQuarantined(ctx context.Context, objectKey string, expected ObjectInfo, expectedKeyVersion uint32) (ScanStatus, error) {
	if p.Quarantine == nil || p.Clean == nil || p.Scanner == nil {
		return ScanPending, errors.New("evidence quarantine, clean storage, and malware scanner are required")
	}
	if !validObjectKey(objectKey) {
		return ScanPending, ErrInvalidObjectKey
	}
	quarantine, quarantineOK := p.Quarantine.(*EncryptedStore)
	clean, cleanOK := p.Clean.(*EncryptedStore)
	if !quarantineOK || !cleanOK {
		return ScanPending, errors.New("evidence stores must use authenticated encryption at rest")
	}
	if expectedKeyVersion == 0 || !p.HasKeyVersion(expectedKeyVersion) {
		return ScanPending, errors.New("pending evidence encryption key version is unavailable")
	}
	if expected.Size <= 0 || expected.Size > MaxEvidenceBytes || expected.MediaType == "" {
		return ScanPending, errors.New("pending evidence manifest metadata is invalid")
	}

	quarantined, err := quarantine.OpenVersion(ctx, objectKey, expectedKeyVersion)
	if errors.Is(err, os.ErrNotExist) {
		cleanReader, cleanErr := clean.OpenVersion(ctx, objectKey, expectedKeyVersion)
		if cleanErr != nil {
			return ScanPending, fmt.Errorf("pending evidence exists in neither quarantine nor clean storage: %w", cleanErr)
		}
		if verifyErr := verifyEvidenceObject(cleanReader, expected); verifyErr != nil {
			_ = cleanReader.Close()
			return ScanPending, fmt.Errorf("verify previously promoted evidence: %w", verifyErr)
		}
		if closeErr := cleanReader.Close(); closeErr != nil {
			return ScanPending, fmt.Errorf("close previously promoted evidence after integrity check: %w", closeErr)
		}
		cleanReader, cleanErr = clean.OpenVersion(ctx, objectKey, expectedKeyVersion)
		if cleanErr != nil {
			return ScanPending, fmt.Errorf("reopen previously promoted evidence for malware scan: %w", cleanErr)
		}
		cleanResult, scanErr := p.Scanner.Scan(ctx, cleanReader)
		closeErr := cleanReader.Close()
		if scanErr != nil {
			return ScanPending, fmt.Errorf("re-scan previously promoted evidence: %w", scanErr)
		}
		if closeErr != nil {
			return ScanPending, fmt.Errorf("close previously promoted evidence after malware scan: %w", closeErr)
		}
		if !cleanResult {
			return ScanRejected, nil
		}
		return ScanClean, nil
	}
	if err != nil {
		return ScanPending, fmt.Errorf("open pending evidence quarantine object: %w", err)
	}

	scanClean, scanErr := p.Scanner.Scan(ctx, quarantined)
	closeErr := quarantined.Close()
	if scanErr != nil {
		return ScanPending, fmt.Errorf("evidence scan unavailable; object remains quarantined: %w", scanErr)
	}
	if closeErr != nil {
		return ScanPending, fmt.Errorf("close quarantined evidence after retry scan: %w", closeErr)
	}
	if !scanClean {
		return ScanRejected, nil
	}

	cleanObject, openCleanErr := clean.OpenVersion(ctx, objectKey, expectedKeyVersion)
	if openCleanErr == nil {
		verifyErr := verifyEvidenceObject(cleanObject, expected)
		closeErr = cleanObject.Close()
		if verifyErr != nil {
			return ScanPending, fmt.Errorf("existing clean evidence failed integrity verification: %w", verifyErr)
		}
		if closeErr != nil {
			return ScanPending, fmt.Errorf("close existing clean evidence: %w", closeErr)
		}
	} else if errors.Is(openCleanErr, os.ErrNotExist) {
		if err := quarantine.CopyEncryptedTo(ctx, clean, objectKey); err != nil {
			return ScanPending, fmt.Errorf("copy pending encrypted evidence to clean storage: %w", err)
		}
		cleanObject, err = clean.OpenVersion(ctx, objectKey, expectedKeyVersion)
		if err != nil {
			_ = p.Clean.Delete(context.Background(), objectKey)
			return ScanPending, fmt.Errorf("open promoted evidence for integrity verification: %w", err)
		}
		verifyErr := verifyEvidenceObject(cleanObject, expected)
		closeErr = cleanObject.Close()
		if verifyErr != nil {
			_ = p.Clean.Delete(context.Background(), objectKey)
			return ScanPending, fmt.Errorf("pending evidence integrity changed during promotion: %w", verifyErr)
		}
		if closeErr != nil {
			_ = p.Clean.Delete(context.Background(), objectKey)
			return ScanPending, fmt.Errorf("close promoted evidence after integrity verification: %w", closeErr)
		}
	} else {
		return ScanPending, fmt.Errorf("open clean evidence store: %w", openCleanErr)
	}

	if err := p.Quarantine.Delete(ctx, objectKey); err != nil {
		return ScanPending, fmt.Errorf("clean evidence is verified but quarantine cleanup failed: %w", err)
	}
	return ScanClean, nil
}

func verifyEvidenceObject(source io.Reader, expected ObjectInfo) error {
	hash := sha256.New()
	prefix := make([]byte, 0, 512)
	buffer := make([]byte, 32*1024)
	var size int64
	for {
		n, readErr := source.Read(buffer)
		if n > 0 {
			size += int64(n)
			if size > MaxEvidenceBytes {
				return ErrEvidenceTooLarge
			}
			if len(prefix) < 512 {
				remaining := 512 - len(prefix)
				if n < remaining {
					remaining = n
				}
				prefix = append(prefix, buffer[:remaining]...)
			}
			_, _ = hash.Write(buffer[:n])
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read authenticated evidence object: %w", readErr)
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	if size != expected.Size || digest != expected.SHA256 || DetectMediaType(prefix) != expected.MediaType {
		return errors.New("evidence size, digest, or media type does not match the manifest")
	}
	return nil
}

// RunPendingScanRetries periodically retries quarantined evidence. PostgreSQL
// advisory locks prevent two API instances from scanning the same manifest row.
func RunPendingScanRetries(ctx context.Context, db *sql.DB, processor *Processor, logger *slog.Logger, interval time.Duration) {
	if db == nil || processor == nil {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	if interval <= 0 {
		interval = time.Minute
	}
	runPendingScanRetryBatch(ctx, db, processor, logger)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runPendingScanRetryBatch(ctx, db, processor, logger)
		}
	}
}

func runPendingScanRetryBatch(ctx context.Context, db *sql.DB, processor *Processor, logger *slog.Logger) {
	versions := processor.KeyVersions()
	if len(versions) == 0 {
		return
	}
	placeholders := make([]string, len(versions))
	args := make([]any, len(versions))
	for i, version := range versions {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = int64(version)
	}
	query := fmt.Sprintf(`
		SELECT id::text, storage_object_key, sha256_digest, media_type, byte_size, scan_attempt_count, encryption_key_version
		FROM complaint_evidence_objects
		WHERE scan_status = 'pending' AND encryption_key_version IN (%s)
		  AND next_scan_at <= now() AND scan_attempt_count < 1000
		ORDER BY next_scan_at ASC, created_at ASC
		LIMIT 25
	`, strings.Join(placeholders, ","))
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		if ctx.Err() == nil {
			logger.Error("pending evidence retry query failed", "error", err)
		}
		return
	}
	pending := make([]pendingEvidence, 0, 25)
	for rows.Next() {
		var item pendingEvidence
		var digest []byte
		var keyVersion int64
		if err := rows.Scan(&item.ID, &item.ObjectKey, &digest, &item.Info.MediaType, &item.Info.Size, &item.Attempts, &keyVersion); err != nil {
			logger.Error("pending evidence retry row scan failed", "error", err)
			_ = rows.Close()
			return
		}
		if keyVersion <= 0 || keyVersion > int64(maxEvidenceKeyVersion) || len(digest) != len(item.Info.SHA256) {
			logger.Error("pending evidence manifest metadata has invalid key version or digest", "evidence_id", item.ID)
			continue
		}
		item.KeyVersion = uint32(keyVersion)
		copy(item.Info.SHA256[:], digest)
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		logger.Error("pending evidence retry rows failed", "error", err)
		_ = rows.Close()
		return
	}
	_ = rows.Close()

	for _, item := range pending {
		if ctx.Err() != nil {
			return
		}
		retryPendingEvidence(ctx, db, processor, logger, item)
	}
}

func retryPendingEvidence(ctx context.Context, db *sql.DB, processor *Processor, logger *slog.Logger, item pendingEvidence) {
	conn, err := db.Conn(ctx)
	if err != nil {
		logger.Error("pending evidence retry connection failed", "evidence_id", item.ID, "error", err)
		return
	}
	defer conn.Close()

	var locked bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, item.ID).Scan(&locked); err != nil {
		logger.Error("pending evidence retry lock failed", "evidence_id", item.ID, "error", err)
		return
	}
	if !locked {
		return
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, item.ID); err != nil {
			logger.Error("pending evidence retry unlock failed", "evidence_id", item.ID, "error", err)
		}
	}()

	status, processErr := processor.RetryQuarantined(ctx, item.ObjectKey, item.Info, item.KeyVersion)
	if processErr != nil {
		if ctx.Err() == nil {
			logger.Warn("pending evidence remains quarantined after retry", "evidence_id", item.ID, "error", processErr)
			deferPendingEvidenceRetry(ctx, db, logger, item)
		}
		return
	}
	if status == ScanPending {
		return
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		logger.Error("pending evidence status transaction failed", "evidence_id", item.ID, "error", err)
		return
	}
	defer tx.Rollback()
	updated, err := tx.ExecContext(ctx, `
		UPDATE complaint_evidence_objects
		SET scan_status = $2, scanned_at = now()
		WHERE id = $1::uuid AND scan_status = 'pending'
	`, item.ID, string(status))
	if err != nil {
		logger.Error("pending evidence status update failed", "evidence_id", item.ID, "error", err)
		return
	}
	affected, err := updated.RowsAffected()
	if err != nil || affected == 0 {
		if err != nil {
			logger.Error("pending evidence update result unavailable", "evidence_id", item.ID, "error", err)
		}
		return
	}
	metadata := fmt.Sprintf("{\"evidence_id\":%q,\"scan_status\":%q,\"media_type\":%q,\"byte_size\":%d}",
		item.ID, string(status), item.Info.MediaType, item.Info.Size)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO complaint_audit_events (complaint_id, actor_type, action, outcome, metadata)
		SELECT complaint_id, 'system', 'evidence_scan_retried', 'success', $2::jsonb
		FROM complaint_evidence_objects WHERE id = $1::uuid
	`, item.ID, metadata); err != nil {
		logger.Error("pending evidence retry audit failed", "evidence_id", item.ID, "error", err)
		return
	}
	if err := tx.Commit(); err != nil {
		logger.Error("pending evidence retry commit failed", "evidence_id", item.ID, "error", err)
		return
	}
	logger.Info("pending evidence scan retry completed", "evidence_id", item.ID, "scan_status", status)
}


func retryBackoff(attempt int) time.Duration {
	seconds := 60
	for i := 0; i < attempt && seconds < 3600; i++ {
		seconds *= 2
	}
	if seconds > 3600 {
		seconds = 3600
	}
	return time.Duration(seconds) * time.Second
}

func deferPendingEvidenceRetry(ctx context.Context, db *sql.DB, logger *slog.Logger, item pendingEvidence) {
	delay := retryBackoff(item.Attempts)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		logger.Error("pending evidence retry scheduling transaction failed", "evidence_id", item.ID, "error", err)
		return
	}
	defer tx.Rollback()
	updated, err := tx.ExecContext(ctx, `
		UPDATE complaint_evidence_objects
		SET scan_attempt_count = scan_attempt_count + 1,
		    next_scan_at = now() + make_interval(secs => $2::double precision)
		WHERE id = $1::uuid AND scan_status = 'pending'
		  AND scan_attempt_count = $3 AND scan_attempt_count < 1000
	`, item.ID, int64(delay.Seconds()), item.Attempts)
	if err != nil {
		logger.Error("pending evidence retry schedule update failed", "evidence_id", item.ID, "error", err)
		return
	}
	affected, err := updated.RowsAffected()
	if err != nil || affected == 0 {
		if err != nil {
			logger.Error("pending evidence retry schedule result unavailable", "evidence_id", item.ID, "error", err)
		}
		return
	}
	attempt := item.Attempts + 1
	metadata := fmt.Sprintf("{\"evidence_id\":%q,\"attempt_count\":%d,\"retry_after_seconds\":%d}",
		item.ID, attempt, int64(delay.Seconds()))
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO complaint_audit_events (complaint_id, actor_type, action, outcome, metadata)
		SELECT complaint_id, 'system', 'evidence_scan_retry_deferred', 'failure', $2::jsonb
		FROM complaint_evidence_objects WHERE id = $1::uuid
	`, item.ID, metadata); err != nil {
		logger.Error("pending evidence retry scheduling audit failed", "evidence_id", item.ID, "error", err)
		return
	}
	if err := tx.Commit(); err != nil {
		logger.Error("pending evidence retry scheduling commit failed", "evidence_id", item.ID, "error", err)
		return
	}
	if attempt == 1000 {
		logger.Error("pending evidence reached the retry limit and requires manual review", "evidence_id", item.ID)
	}
}
