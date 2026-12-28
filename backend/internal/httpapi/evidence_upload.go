package httpapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/cikwom/id-x/backend/internal/evidence"
)

const (
	maxEvidenceFilesPerComplaint = 5
	evidenceMultipartOverhead     = 1 << 20
)

func (s *Server) uploadComplaintEvidence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !s.complaintIntakeEnabled || s.complaintCipher == nil || s.evidenceProcessor == nil {
		writeError(w, http.StatusServiceUnavailable, "evidence_upload_unavailable")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, "multipart_form_data_required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, evidence.MaxEvidenceBytes+evidenceMultipartOverhead)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_evidence_upload")
		return
	}

	casePart, err := reader.NextPart()
	if err != nil || casePart.FormName() != "case_reference" || casePart.FileName() != "" {
		writeError(w, http.StatusBadRequest, "invalid_evidence_upload")
		return
	}
	caseReferenceBytes, err := io.ReadAll(io.LimitReader(casePart, 65))
	if err != nil || len(caseReferenceBytes) > 64 {
		writeError(w, http.StatusBadRequest, "invalid_evidence_upload")
		return
	}
	if err := casePart.Close(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_evidence_upload")
		return
	}
	caseReference := strings.TrimSpace(string(caseReferenceBytes))
	if !validCaseReference(caseReference) {
		writeError(w, http.StatusNotFound, "case_not_found")
		return
	}

	filePart, err := reader.NextPart()
	if err != nil || filePart.FormName() != "file" {
		writeError(w, http.StatusBadRequest, "invalid_evidence_upload")
		return
	}
	keyVersion, ok := s.evidenceProcessor.KeyVersion()
	if !ok {
		_ = filePart.Close()
		writeError(w, http.StatusServiceUnavailable, "evidence_encryption_unavailable")
		return
	}

	referenceHash := sha256.Sum256([]byte(caseReference))
	var complaintID, complaintStatus string
	err = s.db.QueryRowContext(r.Context(), `SELECT id::text, status
		FROM complaints WHERE case_reference_hash = $1`, referenceHash[:]).Scan(&complaintID, &complaintStatus)
	if errors.Is(err, sql.ErrNoRows) {
		_ = filePart.Close()
		writeError(w, http.StatusNotFound, "case_not_found")
		return
	}
	if err != nil {
		_ = filePart.Close()
		s.logger.Error("evidence upload case lookup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	if !evidenceUploadAllowedForCaseStatus(complaintStatus) {
		_ = filePart.Close()
		writeError(w, http.StatusConflict, "case_not_accepting_evidence")
		return
	}
	var evidenceCount int
	var existingBytes int64
	if err := s.db.QueryRowContext(r.Context(), `SELECT count(*)::integer, COALESCE(sum(byte_size), 0)::bigint
		FROM complaint_evidence_objects WHERE complaint_id = $1::uuid`, complaintID).Scan(&evidenceCount, &existingBytes); err != nil {
		_ = filePart.Close()
		s.logger.Error("evidence manifest capacity check failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	if evidenceCount >= maxEvidenceFilesPerComplaint || existingBytes >= evidence.MaxEvidenceBytes {
		_ = filePart.Close()
		writeError(w, http.StatusConflict, "evidence_limit_reached")
		return
	}

	// Do not hold a database transaction open while a large upload or scanner runs.
	result, processErr := s.evidenceProcessor.Ingest(r.Context(), filePart)
	closeErr := filePart.Close()
	if result.ObjectKey == "" {
		var maxBytesError *http.MaxBytesError
		if errors.Is(processErr, evidence.ErrEvidenceTooLarge) || errors.As(processErr, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "evidence_too_large")
		} else if errors.Is(processErr, evidence.ErrEmptyEvidence) {
			writeError(w, http.StatusBadRequest, "empty_evidence_file")
		} else if errors.Is(processErr, evidence.ErrUnsupportedEvidenceType) {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_evidence_type")
		} else if processErr != nil {
			s.logger.Error("evidence processing failed before quarantine", "error", processErr)
			writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		} else {
			writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		}
		return
	}

	cleanupObject := func() {
		store := s.evidenceProcessor.Quarantine
		if result.Status == evidence.ScanClean {
			store = s.evidenceProcessor.Clean
		}
		if cleanupErr := store.Delete(context.Background(), result.ObjectKey); cleanupErr != nil {
			s.logger.Error("uncommitted evidence object cleanup failed", "error", cleanupErr)
		}
	}
	if closeErr != nil {
		cleanupObject()
		writeError(w, http.StatusBadRequest, "invalid_evidence_upload")
		return
	}
	extraPart, extraErr := reader.NextPart()
	if extraErr != io.EOF {
		if extraPart != nil {
			_ = extraPart.Close()
		}
		cleanupObject()
		var maxBytesError *http.MaxBytesError
		if errors.As(extraErr, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "evidence_too_large")
		} else {
			writeError(w, http.StatusBadRequest, "one_evidence_file_per_request")
		}
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		cleanupObject()
		s.logger.Error("evidence manifest transaction could not start", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	defer tx.Rollback()

	var lockedComplaintID, lockedComplaintStatus string
	err = tx.QueryRowContext(r.Context(), `SELECT id::text, status
		FROM complaints WHERE case_reference_hash = $1 FOR UPDATE`, referenceHash[:]).Scan(&lockedComplaintID, &lockedComplaintStatus)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && lockedComplaintID != complaintID) {
		cleanupObject()
		writeError(w, http.StatusNotFound, "case_not_found")
		return
	}
	if err != nil {
		cleanupObject()
		s.logger.Error("evidence upload case recheck failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	if !evidenceUploadAllowedForCaseStatus(lockedComplaintStatus) {
		cleanupObject()
		writeError(w, http.StatusConflict, "case_not_accepting_evidence")
		return
	}
	if err := tx.QueryRowContext(r.Context(), `SELECT count(*)::integer, COALESCE(sum(byte_size), 0)::bigint
		FROM complaint_evidence_objects WHERE complaint_id = $1::uuid`, complaintID).Scan(&evidenceCount, &existingBytes); err != nil {
		cleanupObject()
		s.logger.Error("evidence manifest capacity recheck failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	if evidenceCount >= maxEvidenceFilesPerComplaint || existingBytes+result.Info.Size > evidence.MaxEvidenceBytes {
		cleanupObject()
		writeError(w, http.StatusConflict, "evidence_limit_reached")
		return
	}

	var duplicate bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(
			SELECT 1 FROM complaint_evidence_objects
			WHERE complaint_id = $1::uuid AND sha256_digest = $2
		)`, complaintID, result.Info.SHA256[:]).Scan(&duplicate); err != nil {
		cleanupObject()
		s.logger.Error("evidence duplicate check failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	if duplicate {
		cleanupObject()
		writeError(w, http.StatusConflict, "duplicate_evidence")
		return
	}

	evidenceID, err := newComplaintUUID()
	if err != nil {
		cleanupObject()
		s.logger.Error("evidence ID generation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	var scanErrorCode any
	if processErr != nil {
		scanErrorCode = "retry_failed"
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO complaint_evidence_objects (
			id, complaint_id, storage_object_key, sha256_digest, media_type,
			byte_size, scan_status, encryption_key_version, scan_attempt_count,
			last_scan_attempt_at, next_scan_at, last_scan_error_code
		) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, 'pending', $7, 1, now(), now(), $8)`,
		evidenceID, complaintID, result.ObjectKey, result.Info.SHA256[:], result.Info.MediaType, result.Info.Size, int64(keyVersion), scanErrorCode)
	if err != nil {
		cleanupObject()
		s.logger.Error("evidence manifest insert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}

	if result.Status == evidence.ScanClean || result.Status == evidence.ScanRejected {
		updated, updateErr := tx.ExecContext(r.Context(), `UPDATE complaint_evidence_objects
			SET scan_status = $2, scanned_at = now()
			WHERE id = $1::uuid AND scan_status = 'pending'`,
			evidenceID, string(result.Status))
		if updateErr != nil {
			cleanupObject()
			s.logger.Error("evidence scan status update failed", "error", updateErr)
			writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
			return
		}
		rowsAffected, rowsErr := updated.RowsAffected()
		if rowsErr != nil || rowsAffected != 1 {
			cleanupObject()
			s.logger.Error("evidence scan status transition was not recorded", "error", rowsErr)
			writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
			return
		}
	}

	auditMetadata, _ := json.Marshal(map[string]any{
		"evidence_id": evidenceID,
		"media_type": result.Info.MediaType,
		"byte_size": result.Info.Size,
		"scan_status": string(result.Status),
		"scan_attempt": 1,
	})
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO complaint_audit_events (complaint_id, actor_type, action, outcome, metadata)
		VALUES ($1::uuid, 'system', 'evidence_received', 'success', $2::jsonb)`,
		complaintID, auditMetadata); err != nil {
		cleanupObject()
		s.logger.Error("evidence receipt audit insert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}

	if err := tx.Commit(); err != nil {
		// A commit error has an uncertain outcome. Retain the object for reconciliation
		// rather than risk deleting bytes referenced by a committed manifest row.
		s.logger.Error("evidence manifest commit outcome uncertain; object retained for reconciliation", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_upload_failed")
		return
	}
	if processErr != nil {
		s.logger.Error("evidence remains pending because scanning or promotion failed", "error", processErr)
	}
	response := map[string]any{
		"evidence_id": evidenceID,
		"scan_status": string(result.Status),
		"message": "Evidence received. It is not publicly accessible.",
	}
	switch result.Status {
	case evidence.ScanClean:
		writeJSON(w, http.StatusCreated, response)
	case evidence.ScanRejected:
		response["message"] = "The file was quarantined and rejected by the malware scanner."
		writeJSON(w, http.StatusUnprocessableEntity, response)
	default:
		response["message"] = "Evidence is securely quarantined and awaiting a successful malware scan."
		writeJSON(w, http.StatusAccepted, response)
	}
}

func evidenceUploadAllowedForCaseStatus(status string) bool {
	return status == "received" || status == "under_review"
}
