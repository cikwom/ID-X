package evidence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

type PendingScanWorker struct {
	DB        *sql.DB
	Processor *Processor
	Logger    *slog.Logger
	Interval  time.Duration
	BatchSize int
	RetryBaseDelay time.Duration
	MaxRetryDelay time.Duration
}

type pendingEvidenceRecord struct {
	ID          string
	ComplaintID string
	ObjectKey   string
	Digest      []byte
	MediaType   string
	Size        int64
	KeyVersion  int32
	ScanAttempts int32
}

func (w *PendingScanWorker) Run(ctx context.Context) {
	if w == nil || w.DB == nil || w.Processor == nil {
		return
	}
	interval := w.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	logger := w.logger()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if _, err := w.ProcessBatch(ctx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("pending evidence scan batch failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *PendingScanWorker) ProcessBatch(ctx context.Context) (int, error) {
	if w == nil || w.DB == nil || w.Processor == nil {
		return 0, errors.New("pending evidence worker requires a database and processor")
	}
	keyVersion, ok := w.Processor.KeyVersion()
	if !ok {
		return 0, errors.New("pending evidence worker requires matching encrypted-store key versions")
	}
	batchSize := w.BatchSize
	if batchSize <= 0 || batchSize > 100 {
		batchSize = 10
	}
	logger := w.logger()
	processed := 0

	var unsupportedVersionCount int
	if err := w.DB.QueryRowContext(ctx, `SELECT count(*)::integer
		FROM complaint_evidence_objects
		WHERE scan_status = 'pending' AND encryption_key_version <> $1`,
		int64(keyVersion)).Scan(&unsupportedVersionCount); err != nil {
		return 0, fmt.Errorf("count pending evidence with unavailable key versions: %w", err)
	}
	if unsupportedVersionCount > 0 {
		logger.Warn("pending evidence uses an encryption key version not loaded by this worker", "count", unsupportedVersionCount)
	}

	for processed < batchSize {
		tx, err := w.DB.BeginTx(ctx, nil)
		if err != nil {
			return processed, fmt.Errorf("begin pending evidence scan transaction: %w", err)
		}
		var record pendingEvidenceRecord
		err = tx.QueryRowContext(ctx, `SELECT id::text, complaint_id::text, storage_object_key, sha256_digest,
			       media_type, byte_size, encryption_key_version, scan_attempt_count
			FROM complaint_evidence_objects
			WHERE scan_status = 'pending' AND encryption_key_version = $1 AND next_scan_at <= now()
			ORDER BY next_scan_at, created_at
			LIMIT 1
			FOR UPDATE SKIP LOCKED`, int64(keyVersion)).Scan(
			&record.ID, &record.ComplaintID, &record.ObjectKey, &record.Digest,
			&record.MediaType, &record.Size, &record.KeyVersion, &record.ScanAttempts,
		)
		if errors.Is(err, sql.ErrNoRows) {
			_ = tx.Rollback()
			break
		}
		if err != nil {
			_ = tx.Rollback()
			return processed, fmt.Errorf("lock pending evidence manifest: %w", err)
		}
		if len(record.Digest) != 32 || record.Size <= 0 || record.Size > MaxEvidenceBytes || record.KeyVersion != int32(keyVersion) {
			_ = tx.Rollback()
			logger.Error("pending evidence manifest metadata is invalid", "evidence_id", record.ID)
			break
		}
		var expected ObjectInfo
		expected.Size = record.Size
		expected.MediaType = record.MediaType
		copy(expected.SHA256[:], record.Digest)

		status, scanErr := w.Processor.RescanPending(ctx, record.ObjectKey, expected)
		if ctx.Err() != nil {
			_ = tx.Rollback()
			return processed, ctx.Err()
		}
		if scanErr != nil || status == ScanPending {
			if scanErr == nil {
				scanErr = errors.New("pending evidence scan did not reach a terminal result")
			}
			delay := w.retryDelay(record.ScanAttempts + 1)
			if delay < time.Millisecond { delay = time.Millisecond }
			updated, updateErr := tx.ExecContext(ctx, `UPDATE complaint_evidence_objects
				SET scan_attempt_count = scan_attempt_count + 1,
				    last_scan_attempt_at = now(),
				    next_scan_at = now() + ($2 * interval '1 millisecond'),
				    last_scan_error_code = 'retry_failed'
				WHERE id = $1::uuid AND scan_status = 'pending'`,
				record.ID, delay.Milliseconds())
			if updateErr != nil {
				_ = tx.Rollback()
				return processed, fmt.Errorf("schedule pending evidence retry: %w", updateErr)
			}
			rowsAffected, rowsErr := updated.RowsAffected()
			if rowsErr != nil || rowsAffected != 1 {
				_ = tx.Rollback()
				if rowsErr != nil {
					return processed, fmt.Errorf("verify pending evidence retry schedule: %w", rowsErr)
				}
				return processed, errors.New("pending evidence retry schedule affected an unexpected number of rows")
			}
			retryAudit, _ := json.Marshal(map[string]any{
				"evidence_id": record.ID,
				"scan_attempt": record.ScanAttempts + 1,
				"retry_after_ms": delay.Milliseconds(),
				"error_code": "retry_failed",
			})
			if _, err := tx.ExecContext(ctx, `INSERT INTO complaint_audit_events (complaint_id, actor_type, action, outcome, metadata)
				VALUES ($1::uuid, 'system', 'evidence_scan_retry_scheduled', 'success', $2::jsonb)`,
				record.ComplaintID, retryAudit); err != nil {
				_ = tx.Rollback()
				return processed, fmt.Errorf("audit pending evidence retry schedule: %w", err)
			}
			if err := tx.Commit(); err != nil {
				return processed, fmt.Errorf("commit pending evidence retry schedule: %w", err)
			}
			processed++
			logger.Warn("pending evidence remains quarantined; retry scheduled", "evidence_id", record.ID, "attempt", record.ScanAttempts+1, "retry_after", delay, "error", scanErr)
			continue
		}
		updated, err := tx.ExecContext(ctx, `UPDATE complaint_evidence_objects
			SET scan_status = $2, scanned_at = now(),
			    scan_attempt_count = scan_attempt_count + 1,
			    last_scan_attempt_at = now(), next_scan_at = now(),
			    last_scan_error_code = NULL
			WHERE id = $1::uuid AND scan_status = 'pending'`,
			record.ID, string(status))
		if err != nil {
			_ = tx.Rollback()
			return processed, fmt.Errorf("record retried evidence scan status: %w", err)
		}
		rowsAffected, err := updated.RowsAffected()
		if err != nil || rowsAffected != 1 {
			_ = tx.Rollback()
			if err != nil {
				return processed, fmt.Errorf("verify retried evidence scan transition: %w", err)
			}
			return processed, errors.New("pending evidence scan transition affected an unexpected number of rows")
		}
		auditMetadata, _ := json.Marshal(map[string]any{
			"evidence_id": record.ID,
			"scan_status": string(status),
			"media_type": record.MediaType,
			"byte_size": record.Size,
			"key_version": keyVersion,
			"scan_attempt": record.ScanAttempts + 1,
		})
		if _, err := tx.ExecContext(ctx, `INSERT INTO complaint_audit_events (complaint_id, actor_type, action, outcome, metadata)
			VALUES ($1::uuid, 'system', 'evidence_scan_completed', 'success', $2::jsonb)`,
			record.ComplaintID, auditMetadata); err != nil {
			_ = tx.Rollback()
			return processed, fmt.Errorf("audit retried evidence scan: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return processed, fmt.Errorf("commit retried evidence scan: %w", err)
		}
		processed++
	}
	return processed, nil
}

func (w *PendingScanWorker) logger() *slog.Logger {
	if w.Logger != nil {
		return w.Logger
	}
	return slog.Default()
}

func (w *PendingScanWorker) retryDelay(attempt int32) time.Duration {
	base := w.RetryBaseDelay
	if base <= 0 { base = 30 * time.Second }
	maximum := w.MaxRetryDelay
	if maximum <= 0 { maximum = time.Hour }
	exponent := attempt - 2
	if exponent < 0 { exponent = 0 }
	if exponent > 10 { exponent = 10 }
	if base > maximum { return maximum }
	delay := base
	for i := int32(0); i < exponent; i++ {
		if delay > maximum/2 { return maximum }
		delay *= 2
	}
	if delay > maximum { return maximum }
	return delay
}
