package adminauth

import (
	"database/sql"
		"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cikwom/id-x/backend/internal/evidence"
)

type complaintEvidenceItem struct {
	ID        string    `json:"id"`
	MediaType string    `json:"media_type"`
	ByteSize  int64     `json:"byte_size"`
	ScanStatus string   `json:"scan_status"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) listComplaintEvidence(w http.ResponseWriter, r *http.Request) {
	complaintID := strings.ToLower(strings.TrimSpace(r.PathValue("complaintID")))
	if !complaintIDPattern.MatchString(complaintID) {
		writeError(w, http.StatusNotFound, "complaint_not_found")
		return
	}
	user, _, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
		return
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM complaints WHERE id = $1::uuid)`, complaintID).Scan(&exists); err != nil {
		s.logger.Error("evidence complaint existence check failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "complaint_not_found")
		return
	}
	rows, err := tx.QueryContext(r.Context(), `
		SELECT id::text, media_type, byte_size, scan_status, created_at
		FROM complaint_evidence_objects
		WHERE complaint_id = $1::uuid
		ORDER BY created_at ASC, id ASC
		LIMIT 100
	`, complaintID)
	if err != nil {
		s.logger.Error("complaint evidence list query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
		return
	}
	items := make([]complaintEvidenceItem, 0)
	for rows.Next() {
		var item complaintEvidenceItem
		if err := rows.Scan(&item.ID, &item.MediaType, &item.ByteSize, &item.ScanStatus, &item.CreatedAt); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
		return
	}
	rows.Close()

	if err := recordComplaintAudit(r, tx, complaintID, user.ID, "evidence_listed", "success", map[string]any{"item_count": len(items)}); err != nil {
		s.logger.Error("complaint evidence listing audit failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "complaint.evidence.list", "complaint", complaintID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "evidence_list_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (s *Server) downloadComplaintEvidence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	complaintID := strings.ToLower(strings.TrimSpace(r.PathValue("complaintID")))
	evidenceID := strings.ToLower(strings.TrimSpace(r.PathValue("evidenceID")))
	if !complaintIDPattern.MatchString(complaintID) || !complaintIDPattern.MatchString(evidenceID) {
		writeError(w, http.StatusNotFound, "evidence_not_found")
		return
	}
	user, _, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	if s.evidenceProcessor == nil || s.evidenceProcessor.Clean == nil {
		writeError(w, http.StatusServiceUnavailable, "evidence_retrieval_unavailable")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
		return
	}
	defer tx.Rollback()

	var complaintExists bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM complaints WHERE id = $1::uuid)`, complaintID).Scan(&complaintExists); err != nil {
		s.logger.Error("evidence download complaint existence check failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
		return
	}
	if !complaintExists {
		writeError(w, http.StatusNotFound, "complaint_not_found")
		return
	}

	var objectKey, mediaType, scanStatus string
	var byteSize int64
	var digest []byte
	var keyVersion int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT storage_object_key, media_type, byte_size, sha256_digest, encryption_key_version, scan_status
		FROM complaint_evidence_objects
		WHERE id = $1::uuid AND complaint_id = $2::uuid
	`, evidenceID, complaintID).Scan(&objectKey, &mediaType, &byteSize, &digest, &keyVersion, &scanStatus)
	if errors.Is(err, sql.ErrNoRows) {
		if auditErr := recordComplaintAudit(r, tx, complaintID, user.ID, "evidence_download_denied", "failure", map[string]any{"evidence_id": evidenceID, "reason": "not_found"}); auditErr != nil {
			writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
			return
		}
		if auditErr := s.audit(r, tx, user.ID, "complaint.evidence.download", "evidence", evidenceID, "failure"); auditErr != nil || tx.Commit() != nil {
			writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
			return
		}
		writeError(w, http.StatusNotFound, "evidence_not_found")
		return
	}
	if err != nil {
		s.logger.Error("complaint evidence manifest lookup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
		return
	}
	deny := func(reason string, status int, code string) {
		if auditErr := recordComplaintAudit(r, tx, complaintID, user.ID, "evidence_download_denied", "failure", map[string]any{"evidence_id": evidenceID, "reason": reason}); auditErr != nil {
			writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
			return
		}
		if auditErr := s.audit(r, tx, user.ID, "complaint.evidence.download", "evidence", evidenceID, "failure"); auditErr != nil {
			writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
			return
		}
		writeError(w, status, code)
	}
	if scanStatus != string(evidence.ScanClean) {
		deny("scan_not_clean", http.StatusConflict, "evidence_not_downloadable")
		return
	}
	if keyVersion <= 0 || keyVersion > int64(^uint32(0)) || !s.evidenceProcessor.HasKeyVersion(uint32(keyVersion)) {
		deny("encryption_key_version_unavailable", http.StatusServiceUnavailable, "evidence_retrieval_unavailable")
		return
	}
	if len(digest) != 32 || byteSize <= 0 || byteSize > evidence.MaxEvidenceBytes {
		deny("invalid_manifest_integrity_metadata", http.StatusServiceUnavailable, "evidence_integrity_check_failed")
		return
	}
	var expected evidence.ObjectInfo
	expected.Size = byteSize
	expected.MediaType = mediaType
	copy(expected.SHA256[:], digest)
	verifiedFile, verifyErr := evidence.OpenVerifiedTempFile(r.Context(), s.evidenceProcessor.Clean, objectKey, uint32(keyVersion), expected)
	if verifyErr != nil {
		s.logger.Error("complaint evidence integrity verification failed", "evidence_id", evidenceID, "error", verifyErr)
		deny("integrity_verification_failed", http.StatusServiceUnavailable, "evidence_integrity_check_failed")
		return
	}
	defer func() {
		name := verifiedFile.Name()
		_ = verifiedFile.Close()
		_ = os.Remove(name)
	}()

	if err := recordComplaintAudit(r, tx, complaintID, user.ID, "evidence_downloaded", "success", map[string]any{"evidence_id": evidenceID, "media_type": mediaType, "byte_size": byteSize}); err != nil {
		writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "complaint.evidence.download", "evidence", evidenceID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "evidence_download_unavailable")
		return
	}

	extension := map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp",
		"image/heic": ".heic", "video/mp4": ".mp4", "video/webm": ".webm",
		"application/pdf": ".pdf",
	}[mediaType]
	if extension == "" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_evidence_type")
		return
	}
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Disposition", `attachment; filename="evidence`+extension+`"`)
	w.Header().Set("Content-Length", fmtInt64(byteSize))
	if _, err := io.Copy(w, verifiedFile); err != nil {
		s.logger.Error("verified evidence response write failed", "evidence_id", evidenceID, "error", err)
	}
}

func fmtInt64(value int64) string {
	return strconv.FormatInt(value, 10)
}

