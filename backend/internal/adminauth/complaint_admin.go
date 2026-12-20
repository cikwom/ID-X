package adminauth

import (
	"database/sql"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/cikwom/id-x/backend/internal/complaints"
)

var complaintIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type complaintQueueItem struct {
	ID                          string     `json:"id"`
	CaseReferenceHint           string     `json:"case_reference_hint"`
	Status                      string     `json:"status"`
	ReporterMode                string     `json:"reporter_mode"`
	Agency                      string     `json:"agency"`
	Jurisdiction                string     `json:"jurisdiction"`
	LocationType                string     `json:"location_type"`
	EncounterDate               *string    `json:"encounter_date"`
	ApproximateTime             *string    `json:"approximate_time"`
	OfficerIdentificationStatus string     `json:"officer_identification_status"`
	CreatedAt                   time.Time  `json:"created_at"`
}

func (s *Server) complaintReviewQueue(w http.ResponseWriter, r *http.Request) {
	user, _, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_queue_unavailable")
		return
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(r.Context(), `
		SELECT c.id::text, c.case_reference_hint, c.status, c.reporter_mode,
		       COALESCE(a.name, CASE WHEN c.agency_unknown THEN 'Not sure' ELSE 'Other / not listed' END),
		       COALESCE(j.name, 'Not provided'), c.location_type,
		       c.encounter_date, c.approximate_time,
		       c.officer_identification_status, c.created_at
		FROM complaints c
		LEFT JOIN agencies a ON a.id = c.agency_id
		LEFT JOIN jurisdictions j ON j.id = c.jurisdiction_id
		WHERE c.status NOT IN ('closed', 'rejected', 'duplicate')
		ORDER BY c.created_at ASC
		LIMIT 100
	`)
	if err != nil {
		s.logger.Error("complaint review queue query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_queue_unavailable")
		return
	}
	items := make([]complaintQueueItem, 0)
	for rows.Next() {
		var item complaintQueueItem
		var encounterDate sql.NullTime
		var approximateTime sql.NullString
		if err := rows.Scan(&item.ID, &item.CaseReferenceHint, &item.Status, &item.ReporterMode,
			&item.Agency, &item.Jurisdiction, &item.LocationType, &encounterDate,
			&approximateTime, &item.OfficerIdentificationStatus, &item.CreatedAt); err != nil {
			rows.Close()
			s.logger.Error("complaint review queue scan failed", "error", err)
			writeError(w, http.StatusInternalServerError, "complaint_queue_unavailable")
			return
		}
		if encounterDate.Valid {
			value := encounterDate.Time.Format("2006-01-02")
			item.EncounterDate = &value
		}
		if approximateTime.Valid {
			value := strings.TrimSpace(approximateTime.String)
			if len(value) >= 5 {
				value = value[:5]
			}
			item.ApproximateTime = &value
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		s.logger.Error("complaint review queue rows failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_queue_unavailable")
		return
	}
	rows.Close()

	for _, item := range items {
		if err := recordComplaintAudit(r, tx, item.ID, user.ID, "queue_metadata_viewed", "success", map[string]any{"view": "review_queue"}); err != nil {
			s.logger.Error("complaint queue access audit failed", "error", err)
			writeError(w, http.StatusInternalServerError, "complaint_queue_unavailable")
			return
		}
	}
	if err := s.audit(r, tx, user.ID, "complaint.queue.view", "complaint_queue", "", "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_queue_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_queue_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (s *Server) complaintDetail(w http.ResponseWriter, r *http.Request) {
	if s.complaintCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "complaint_decryption_unavailable")
		return
	}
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
		writeError(w, http.StatusInternalServerError, "complaint_unavailable")
		return
	}
	defer tx.Rollback()

	var hint, status, reporterMode, locationType, officerIDStatus string
	var agencyID, agencyName, jurisdictionID, jurisdictionName sql.NullString
	var agencyUnknown, witnessConsentConfirmed bool
	var keyVersion int16
	var agencyLabelCipher, landmarkCipher, locationDetailsCipher, officerNameCipher, serviceNumberCipher []byte
	var officerDescriptionCipher, unitVehicleCipher, witnessDetailsCipher, narrativeCipher []byte
	var encounterDate sql.NullTime
	var approximateTime sql.NullString
	var createdAt, updatedAt time.Time
	err = tx.QueryRowContext(r.Context(), `
		SELECT c.case_reference_hint, c.status, c.reporter_mode,
		       c.agency_id::text, COALESCE(a.name, ''), c.agency_unknown,
		       c.agency_label_ciphertext, c.jurisdiction_id::text, COALESCE(j.name, ''),
		       c.location_type, c.landmark_ciphertext, c.location_details_ciphertext, c.encounter_date, c.approximate_time,
		       c.officer_identification_status, c.officer_name_ciphertext,
		       c.service_number_ciphertext, c.officer_description_ciphertext,
		       c.unit_vehicle_details_ciphertext, c.witness_details_ciphertext, c.witness_consent_confirmed, c.narrative_ciphertext,
		       c.encryption_key_version, c.created_at, c.updated_at
		FROM complaints c
		LEFT JOIN agencies a ON a.id = c.agency_id
		LEFT JOIN jurisdictions j ON j.id = c.jurisdiction_id
		WHERE c.id::text = $1
	`, complaintID).Scan(&hint, &status, &reporterMode, &agencyID, &agencyName, &agencyUnknown,
		&agencyLabelCipher, &jurisdictionID, &jurisdictionName, &locationType, &landmarkCipher,
		&locationDetailsCipher, &encounterDate, &approximateTime, &officerIDStatus, &officerNameCipher,
		&serviceNumberCipher, &officerDescriptionCipher, &unitVehicleCipher, &witnessDetailsCipher,
		&witnessConsentConfirmed, &narrativeCipher, &keyVersion, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "complaint_not_found")
		return
	}
	if err != nil {
		s.logger.Error("complaint detail query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_unavailable")
		return
	}
	if keyVersion != complaints.KeyVersion {
		if auditErr := s.commitComplaintFailureAudit(r, tx, complaintID, user.ID,
			"case_key_version_unavailable", map[string]any{"key_version": keyVersion},
			"complaint.case.view"); auditErr != nil {
			s.logger.Error("complaint key-version failure audit could not be committed", "error", auditErr)
			writeError(w, http.StatusInternalServerError, "complaint_unavailable")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "complaint_key_version_unavailable")
		return
	}
	failDecryption := func(field string, cause error) {
		s.logger.Error("complaint field decryption failed", "field", field, "error", cause)
		if auditErr := s.commitComplaintFailureAudit(r, tx, complaintID, user.ID,
			"case_decryption_failed", map[string]any{"field": field}, "complaint.case.view"); auditErr != nil {
			s.logger.Error("complaint decryption failure audit could not be committed", "error", auditErr)
			writeError(w, http.StatusInternalServerError, "complaint_unavailable")
			return
		}
		writeError(w, http.StatusInternalServerError, "complaint_decryption_failed")
	}

	decryptOptional := func(field string, ciphertext []byte) (string, error) {
		if len(ciphertext) == 0 {
			return "", nil
		}
		return s.complaintCipher.Decrypt(complaintID, field, ciphertext)
	}
	agency := ""
	switch {
	case agencyID.Valid:
		agency = agencyName.String
	case agencyUnknown:
		agency = "Not sure"
	default:
		agency, err = decryptOptional("agency_label", agencyLabelCipher)
	}
	if err != nil {
		failDecryption("agency_label", err)
		return
	}
	landmark, err := decryptOptional("landmark", landmarkCipher)
	if err != nil {
		failDecryption("landmark", err)
		return
	}
	locationDetails, err := decryptOptional("location_details", locationDetailsCipher)
	if err != nil {
		failDecryption("location_details", err)
		return
	}
	officerName, err := decryptOptional("officer_name", officerNameCipher)
	if err != nil {
		failDecryption("officer_name", err)
		return
	}
	serviceNumber, err := decryptOptional("service_number", serviceNumberCipher)
	if err != nil {
		failDecryption("service_number", err)
		return
	}
	officerDescription, err := decryptOptional("officer_description", officerDescriptionCipher)
	if err != nil {
		failDecryption("officer_description", err)
		return
	}
	unitVehicle, err := decryptOptional("unit_vehicle_details", unitVehicleCipher)
	if err != nil {
		failDecryption("unit_vehicle_details", err)
		return
	}
	witnessDetails, err := decryptOptional("witness_details", witnessDetailsCipher)
	if err != nil {
		failDecryption("witness_details", err)
		return
	}
	narrative, err := s.complaintCipher.Decrypt(complaintID, "narrative", narrativeCipher)
	if err != nil {
		failDecryption("narrative", err)
		return
	}

	var encounterDateValue, approximateTimeValue any
	if encounterDate.Valid {
		encounterDateValue = encounterDate.Time.Format("2006-01-02")
	}
	if approximateTime.Valid {
		value := strings.TrimSpace(approximateTime.String)
		if len(value) >= 5 {
			value = value[:5]
		}
		approximateTimeValue = value
	}
	data := map[string]any{
		"id": complaintID, "case_reference_hint": hint, "status": status,
		"reporter_mode": reporterMode, "agency": agency,
		"jurisdiction": nullableAdminString(jurisdictionName),
		"location_type": locationType, "landmark": landmark, "location_details": locationDetails,
		"encounter_date": encounterDateValue, "approximate_time": approximateTimeValue,
		"officer_identification_status": officerIDStatus, "officer_name": officerName,
		"service_number": serviceNumber, "officer_description": officerDescription,
		"unit_vehicle_details": unitVehicle, "witness_details": witnessDetails, "witness_consent_confirmed": witnessConsentConfirmed, "narrative": narrative,
		"created_at": createdAt, "updated_at": updatedAt,
	}
	if err := recordComplaintAudit(r, tx, complaintID, user.ID, "case_viewed", "success", map[string]any{"view": "case_detail"}); err != nil {
		s.logger.Error("complaint detail audit failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "complaint.case.view", "complaint", complaintID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) updateComplaintStatus(w http.ResponseWriter, r *http.Request) {
	complaintID := strings.ToLower(strings.TrimSpace(r.PathValue("complaintID")))
	if !complaintIDPattern.MatchString(complaintID) {
		writeError(w, http.StatusNotFound, "complaint_not_found")
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if !readComplaintAdminJSON(w, r, &input, 2048) {
		return
	}
	input.Status = strings.TrimSpace(strings.ToLower(input.Status))
	// Referral and outcome states remain unavailable until official delivery and
	// confirmation workflows exist. The first case-review release can only mark
	// a received report as under review by ID-X, using a fixed safe message.
	if input.Status != "under_review" {
		writeError(w, http.StatusBadRequest, "invalid_complaint_status")
		return
	}
	user, _, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_status_update_failed")
		return
	}
	defer tx.Rollback()

	var currentStatus string
	err = tx.QueryRowContext(r.Context(), "SELECT status FROM complaints WHERE id::text = $1 FOR UPDATE", complaintID).Scan(&currentStatus)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "complaint_not_found")
		return
	}
	if err != nil {
		s.logger.Error("complaint status read failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_status_update_failed")
		return
	}
	if currentStatus != "received" {
		writeError(w, http.StatusConflict, "invalid_status_transition")
		return
	}
	if _, err := tx.ExecContext(r.Context(), "UPDATE complaints SET status = 'under_review', updated_at = now() WHERE id::text = $1", complaintID); err != nil {
		s.logger.Error("complaint status update failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_status_update_failed")
		return
	}
	const publicMessage = "Your report is being reviewed by ID-X. It has not been referred to an agency."
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO complaint_status_events (complaint_id, status, visibility, public_message, actor_admin_user_id)
		VALUES ($1::uuid, 'under_review', 'public', $2, $3::uuid)
	`, complaintID, publicMessage, user.ID); err != nil {
		s.logger.Error("complaint status event insert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_status_update_failed")
		return
	}
	if err := recordComplaintAudit(r, tx, complaintID, user.ID, "status_changed", "success", map[string]any{"from": currentStatus, "to": "under_review"}); err != nil {
		s.logger.Error("complaint status audit failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_status_update_failed")
		return
	}
	if err := s.audit(r, tx, user.ID, "complaint.status.change", "complaint", complaintID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_status_update_failed")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_status_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "under_review"})
}

func (s *Server) viewComplaintContact(w http.ResponseWriter, r *http.Request) {
	if s.complaintCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "complaint_decryption_unavailable")
		return
	}
	complaintID := strings.ToLower(strings.TrimSpace(r.PathValue("complaintID")))
	if !complaintIDPattern.MatchString(complaintID) {
		writeError(w, http.StatusNotFound, "complaint_not_found")
		return
	}
	var input struct {
		ReasonCode string `json:"reason_code"`
	}
	if !readComplaintAdminJSON(w, r, &input, 2048) {
		return
	}
	input.ReasonCode = strings.TrimSpace(strings.ToLower(input.ReasonCode))
	if input.ReasonCode != "follow_up_requested" && input.ReasonCode != "data_subject_request" &&
		input.ReasonCode != "legal_request" && input.ReasonCode != "incident_response" {
		writeError(w, http.StatusBadRequest, "contact_access_reason_required")
		return
	}
	user, _, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "contact_access_failed")
		return
	}
	defer tx.Rollback()

	var reporterMode string
	var ciphertext []byte
	var keyVersion int16
	err = tx.QueryRowContext(r.Context(), `
		SELECT c.reporter_mode, rc.contact_ciphertext, COALESCE(rc.encryption_key_version, 0)
		FROM complaints c
		LEFT JOIN complaint_reporter_contacts rc ON rc.complaint_id = c.id
		WHERE c.id::text = $1
	`, complaintID).Scan(&reporterMode, &ciphertext, &keyVersion)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "contact_not_available")
		return
	}
	if err == nil && (reporterMode != "confidential" || len(ciphertext) == 0) {
		if auditErr := s.commitComplaintFailureAudit(r, tx, complaintID, user.ID,
			"contact_access_denied", map[string]any{"reason_code": input.ReasonCode},
			"complaint.contact.view"); auditErr != nil {
			s.logger.Error("complaint contact denial audit could not be committed", "error", auditErr)
			writeError(w, http.StatusInternalServerError, "contact_access_failed")
			return
		}
		writeError(w, http.StatusNotFound, "contact_not_available")
		return
	}
	if err != nil {
		s.logger.Error("complaint contact lookup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "contact_access_failed")
		return
	}
	if keyVersion != complaints.KeyVersion {
		if auditErr := s.commitComplaintFailureAudit(r, tx, complaintID, user.ID,
			"contact_key_version_unavailable", map[string]any{"reason_code": input.ReasonCode, "key_version": keyVersion},
			"complaint.contact.view"); auditErr != nil {
			s.logger.Error("complaint contact key-version audit could not be committed", "error", auditErr)
			writeError(w, http.StatusInternalServerError, "contact_access_failed")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "complaint_key_version_unavailable")
		return
	}
	plaintext, err := s.complaintCipher.Decrypt(complaintID, "reporter_contact", ciphertext)
	if err != nil {
		s.logger.Error("complaint contact decryption failed", "error", err)
		if auditErr := s.commitComplaintFailureAudit(r, tx, complaintID, user.ID,
			"contact_decryption_failed", map[string]any{"reason_code": input.ReasonCode},
			"complaint.contact.view"); auditErr != nil {
			s.logger.Error("complaint contact decryption failure audit could not be committed", "error", auditErr)
			writeError(w, http.StatusInternalServerError, "contact_access_failed")
			return
		}
		writeError(w, http.StatusInternalServerError, "contact_access_failed")
		return
	}
	var contact struct {
		Email            string `json:"email"`
		Phone            string `json:"phone"`
		PreferredContact string `json:"preferred_contact"`
	}
	if err := json.Unmarshal([]byte(plaintext), &contact); err != nil {
		s.logger.Error("complaint contact payload invalid", "error", err)
		if auditErr := s.commitComplaintFailureAudit(r, tx, complaintID, user.ID,
			"contact_payload_invalid", map[string]any{"reason_code": input.ReasonCode},
			"complaint.contact.view"); auditErr != nil {
			s.logger.Error("complaint contact payload failure audit could not be committed", "error", auditErr)
			writeError(w, http.StatusInternalServerError, "contact_access_failed")
			return
		}
		writeError(w, http.StatusInternalServerError, "contact_access_failed")
		return
	}
	if err := recordComplaintAudit(r, tx, complaintID, user.ID, "contact_viewed", "success", map[string]any{"reason_code": input.ReasonCode}); err != nil {
		writeError(w, http.StatusInternalServerError, "contact_access_failed")
		return
	}
	if err := s.audit(r, tx, user.ID, "complaint.contact.view", "complaint", complaintID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "contact_access_failed")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "contact_access_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": contact})
}

func (s *Server) complaintAuditTrail(w http.ResponseWriter, r *http.Request) {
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
		writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
		return
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM complaints WHERE id::text = $1)", complaintID).Scan(&exists); err != nil || !exists {
		if err != nil {
			s.logger.Error("complaint audit existence check failed", "error", err)
			writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
		} else {
			writeError(w, http.StatusNotFound, "complaint_not_found")
		}
		return
	}
	rows, err := tx.QueryContext(r.Context(), `
		SELECT e.actor_type, COALESCE(u.email, 'System'), e.action, e.outcome,
		       e.metadata, e.created_at
		FROM complaint_audit_events e
		LEFT JOIN admin_users u ON u.id = e.actor_admin_user_id
		WHERE e.complaint_id = $1::uuid
		ORDER BY e.created_at ASC, e.id ASC
		LIMIT 500
	`, complaintID)
	if err != nil {
		s.logger.Error("complaint audit trail query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
		return
	}
	type auditItem struct {
		ActorType string          `json:"actor_type"`
		Actor     string          `json:"actor"`
		Action    string          `json:"action"`
		Outcome   string          `json:"outcome"`
		Metadata  json.RawMessage `json:"metadata"`
		CreatedAt time.Time       `json:"created_at"`
	}
	items := make([]auditItem, 0)
	for rows.Next() {
		var item auditItem
		if err := rows.Scan(&item.ActorType, &item.Actor, &item.Action, &item.Outcome, &item.Metadata, &item.CreatedAt); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
		return
	}
	rows.Close()
	if err := recordComplaintAudit(r, tx, complaintID, user.ID, "audit_trail_viewed", "success", map[string]any{"view": "audit_trail"}); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "complaint.audit.view", "complaint", complaintID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "complaint_audit_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func readComplaintAdminJSON(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "application_json_required")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func (s *Server) commitComplaintFailureAudit(r *http.Request, tx *sql.Tx, complaintID, actorID, action string, metadata map[string]any, adminAction string) error {
	if err := recordComplaintAudit(r, tx, complaintID, actorID, action, "failure", metadata); err != nil {
		return err
	}
	if err := s.audit(r, tx, actorID, adminAction, "complaint", complaintID, "failure"); err != nil {
		return err
	}
	return tx.Commit()
}

func recordComplaintAudit(r *http.Request, tx *sql.Tx, complaintID, actorID, action, outcome string, metadata map[string]any) error {
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO complaint_audit_events
			(complaint_id, actor_type, actor_admin_user_id, action, outcome, metadata)
		VALUES ($1::uuid, 'admin', $2::uuid, $3, $4, $5::jsonb)
	`, complaintID, actorID, action, outcome, raw)
	return err
}

func nullableAdminString(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return value.String
}
