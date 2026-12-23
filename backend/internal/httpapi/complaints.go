package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"mime"
	"math"
	"regexp"
	"strings"
	"time"
)

const complaintBodyLimit = 32 << 10

var phonePattern = regexp.MustCompile(`^\+?[0-9() -]{7,24}$`)

type complaintReporterContact struct {
	Email            string `json:"email"`
	Phone            string `json:"phone"`
	PreferredContact string `json:"preferred_contact"`
}

type incidentLocationInput struct {
	Latitude float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	AccuracyM *float64 `json:"accuracy_m"`
	CapturedAt string `json:"captured_at"`
}

type complaintSubmissionRequest struct {
	IncidentLocation *incidentLocationInput `json:"incident_location"`
	LocationCaptureMethod string `json:"location_capture_method"`
	IncidentTimezone string `json:"incident_timezone"`
	IncidentTimePrecision string `json:"incident_time_precision"`
	IncidentTimeSource string `json:"incident_time_source"`
	ReporterMode                string                   `json:"reporter_mode"`
	AgencyID                    string                   `json:"agency_id"`
	AgencyUnknown               bool                     `json:"agency_unknown"`
	AgencyOther                 string                   `json:"agency_other"`
	JurisdictionID              string                   `json:"jurisdiction_id"`
	LocationType                string                   `json:"location_type"`
	Landmark                    string                   `json:"landmark"`
	LocationDetails             string                   `json:"location_details"`
	EncounterDate               string                   `json:"encounter_date"`
	ApproximateTime             string                   `json:"approximate_time"`
	OfficerIdentificationStatus string                   `json:"officer_identification_status"`
	OfficerName                 string                   `json:"officer_name"`
	ServiceNumber               string                   `json:"service_number"`
	OfficerDescription          string                   `json:"officer_description"`
	UnitVehicleDetails          string                   `json:"unit_vehicle_details"`
	WitnessDetails              string                   `json:"witness_details"`
	WitnessConsent              bool                     `json:"witness_consent"`
	Narrative                   string                   `json:"narrative"`
	ReporterContact             complaintReporterContact `json:"reporter_contact"`
}

type complaintStatusEventResponse struct {
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) submitComplaint(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !s.complaintIntakeEnabled || s.complaintCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "complaint_intake_unavailable")
		return
	}
	if !requireJSONRequest(w, r) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, complaintBodyLimit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input complaintSubmissionRequest
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_complaint")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_complaint")
		return
	}

	input.normalise()
	encounterDate, approximateTime, ok := input.validate()
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_complaint")
		return
	}

	if input.AgencyID != "" {
		valid, err := s.isPublishedAgency(r, input.AgencyID)
		if err != nil {
			s.logger.Error("complaint agency validation unavailable", "error", err)
			writeError(w, http.StatusServiceUnavailable, "directory_validation_unavailable")
			return
		}
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid_agency")
			return
		}
	}
	if input.JurisdictionID != "" {
		valid, err := s.isVerifiedJurisdiction(r, input.JurisdictionID)
		if err != nil {
			s.logger.Error("complaint jurisdiction validation unavailable", "error", err)
			writeError(w, http.StatusServiceUnavailable, "directory_validation_unavailable")
			return
		}
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid_jurisdiction")
			return
		}
	}

	complaintID, err := newComplaintUUID()
	if err != nil {
		s.logger.Error("complaint ID generation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	caseReference, err := newCaseReference()
	if err != nil {
		s.logger.Error("complaint reference generation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	referenceHash := sha256.Sum256([]byte(caseReference))
	referenceHint := caseReference[len(caseReference)-4:]

	encryptOptional := func(field, value string) ([]byte, error) {
		if value == "" {
			return nil, nil
		}
		return s.complaintCipher.Encrypt(complaintID, field, value)
	}
	var incidentLocationCiphertext []byte
	var locationAccuracy any
	var locationCapturedAt any
	if input.IncidentLocation != nil {
		locationJSON, marshalErr := json.Marshal(input.IncidentLocation)
		if marshalErr != nil {
			writeError(w, http.StatusBadRequest, "invalid_complaint")
			return
		}
		incidentLocationCiphertext, err = s.complaintCipher.Encrypt(complaintID, "incident_location", string(locationJSON))
		if err != nil {
			s.logger.Error("incident location encryption failed", "error", err)
			writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
			return
		}
		if input.LocationCaptureMethod == "device_gps" {
			locationAccuracy = *input.IncidentLocation.AccuracyM
			captured, parseErr := time.Parse(time.RFC3339, input.IncidentLocation.CapturedAt)
			if parseErr != nil {
				writeError(w, http.StatusBadRequest, "invalid_complaint")
				return
			}
			locationCapturedAt = captured
		}
	}
	agencyLabelCiphertext, err := encryptOptional("agency_label", input.AgencyOther)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "agency_label", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	landmarkCiphertext, err := encryptOptional("landmark", input.Landmark)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "landmark", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	locationDetailsCiphertext, err := encryptOptional("location_details", input.LocationDetails)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "location_details", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	officerNameCiphertext, err := encryptOptional("officer_name", input.OfficerName)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "officer_name", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	serviceNumberCiphertext, err := encryptOptional("service_number", input.ServiceNumber)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "service_number", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	officerDescriptionCiphertext, err := encryptOptional("officer_description", input.OfficerDescription)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "officer_description", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	unitVehicleCiphertext, err := encryptOptional("unit_vehicle_details", input.UnitVehicleDetails)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "unit_vehicle_details", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	witnessDetailsCiphertext, err := encryptOptional("witness_details", input.WitnessDetails)
	if err != nil {
		s.logger.Error("complaint field encryption failed", "field", "witness_details", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	narrativeCiphertext, err := s.complaintCipher.Encrypt(complaintID, "narrative", input.Narrative)
	if err != nil {
		s.logger.Error("complaint narrative encryption failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}

	var agencyID any
	if input.AgencyID != "" {
		agencyID = input.AgencyID
	}
	var jurisdictionID any
	if input.JurisdictionID != "" {
		jurisdictionID = input.JurisdictionID
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.logger.Error("complaint transaction could not start", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO complaints (
			id, case_reference_hash, case_reference_hint, reporter_mode,
			agency_id, agency_unknown, agency_label_ciphertext, jurisdiction_id,
			location_type, landmark_ciphertext, location_details_ciphertext, encounter_date, approximate_time,
			incident_location_ciphertext, location_capture_method, location_accuracy_m, location_captured_at, incident_timezone, incident_time_precision, incident_time_source,
			officer_identification_status, officer_name_ciphertext,
			service_number_ciphertext, officer_description_ciphertext,
			unit_vehicle_details_ciphertext, witness_details_ciphertext, witness_consent_confirmed, narrative_ciphertext, encryption_key_version
		) VALUES (
			$1::uuid, $2, $3, $4, $5::uuid, $6, $7, $8::uuid, $9, $10, $11,
			$12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22,
			$23, $24, $25, $26, $27, $28, $29
		)
	`, complaintID, referenceHash[:], referenceHint, input.ReporterMode,
		agencyID, input.AgencyUnknown, agencyLabelCiphertext, jurisdictionID,
		input.LocationType, landmarkCiphertext, locationDetailsCiphertext, encounterDate, approximateTime,
		incidentLocationCiphertext, input.LocationCaptureMethod, locationAccuracy, locationCapturedAt, input.IncidentTimezone, input.IncidentTimePrecision, input.IncidentTimeSource,
		input.OfficerIdentificationStatus, officerNameCiphertext,
		serviceNumberCiphertext, officerDescriptionCiphertext,
		unitVehicleCiphertext, witnessDetailsCiphertext, input.WitnessDetails != "" && input.WitnessConsent, narrativeCiphertext, 1)
	if err != nil {
		s.logger.Error("complaint record insert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}

	if input.ReporterMode == "confidential" {
		contactJSON, err := json.Marshal(input.ReporterContact)
		if err != nil {
			s.logger.Error("complaint contact encoding failed", "error", err)
			writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
			return
		}
		contactCiphertext, err := s.complaintCipher.Encrypt(complaintID, "reporter_contact", string(contactJSON))
		if err != nil {
			s.logger.Error("complaint contact encryption failed", "error", err)
			writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO complaint_reporter_contacts (complaint_id, contact_ciphertext, encryption_key_version)
			VALUES ($1::uuid, $2, $3)
		`, complaintID, contactCiphertext, 1); err != nil {
			s.logger.Error("complaint contact insert failed", "error", err)
			writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
			return
		}
	}

	const receivedMessage = "ID-X received your report. It has not been referred to an agency."
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO complaint_status_events (complaint_id, status, visibility, public_message)
		VALUES ($1::uuid, 'received', 'public', $2)
	`, complaintID, receivedMessage); err != nil {
		s.logger.Error("complaint status event insert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO complaint_audit_events (complaint_id, actor_type, action, outcome, metadata)
		VALUES ($1::uuid, 'system', 'submitted', 'success', '{"submission_channel":"public_web"}'::jsonb)
	`, complaintID); err != nil {
		s.logger.Error("complaint audit event insert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("complaint transaction commit failed", "error", err)
		writeError(w, http.StatusInternalServerError, "complaint_submission_failed")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"case_reference": caseReference,
		"status":         "received",
		"message":        "Keep this reference private. " + receivedMessage,
	})
}

func (s *Server) getComplaintStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !s.complaintIntakeEnabled || s.complaintCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "complaint_intake_unavailable")
		return
	}
	if !requireJSONRequest(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request struct {
		CaseReference string `json:"case_reference"`
	}
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_case_reference")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_case_reference")
		return
	}
	caseReference := strings.TrimSpace(request.CaseReference)
	if !validCaseReference(caseReference) {
		writeError(w, http.StatusNotFound, "case_not_found")
		return
	}
	referenceHash := sha256.Sum256([]byte(caseReference))

	var complaintID, status, hint string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT id::text, status, case_reference_hint
		FROM complaints
		WHERE case_reference_hash = $1
	`, referenceHash[:]).Scan(&complaintID, &status, &hint)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "case_not_found")
		return
	}
	if err != nil {
		s.logger.Error("complaint status lookup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "case_status_unavailable")
		return
	}

	rows, err := s.db.QueryContext(r.Context(), `
		SELECT status, public_message, created_at
		FROM complaint_status_events
		WHERE complaint_id = $1::uuid AND visibility = 'public'
		ORDER BY created_at ASC, id ASC
	`, complaintID)
	if err != nil {
		s.logger.Error("complaint public status timeline query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "case_status_unavailable")
		return
	}
	defer rows.Close()

	events := make([]complaintStatusEventResponse, 0)
	for rows.Next() {
		var event complaintStatusEventResponse
		if err := rows.Scan(&event.Status, &event.Message, &event.CreatedAt); err != nil {
			s.logger.Error("complaint status event scan failed", "error", err)
			writeError(w, http.StatusInternalServerError, "case_status_unavailable")
			return
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("complaint status event rows failed", "error", err)
		writeError(w, http.StatusInternalServerError, "case_status_unavailable")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"case_reference_hint": hint,
		"status":               status,
		"events":               events,
	})
}

func (input *complaintSubmissionRequest) normalise() {
	input.ReporterMode = strings.TrimSpace(strings.ToLower(input.ReporterMode))
	input.AgencyID = strings.TrimSpace(input.AgencyID)
	input.AgencyOther = strings.TrimSpace(input.AgencyOther)
	input.JurisdictionID = strings.TrimSpace(input.JurisdictionID)
	input.LocationType = strings.TrimSpace(strings.ToLower(input.LocationType))
	input.LocationCaptureMethod = strings.TrimSpace(strings.ToLower(input.LocationCaptureMethod))
	input.IncidentTimezone = strings.TrimSpace(input.IncidentTimezone)
	input.IncidentTimePrecision = strings.TrimSpace(strings.ToLower(input.IncidentTimePrecision))
	input.IncidentTimeSource = strings.TrimSpace(strings.ToLower(input.IncidentTimeSource))
	input.Landmark = strings.TrimSpace(input.Landmark)
	input.LocationDetails = strings.TrimSpace(input.LocationDetails)
	input.EncounterDate = strings.TrimSpace(input.EncounterDate)
	if input.IncidentTimezone == "" { input.IncidentTimezone = "Africa/Lagos" }
	if input.LocationCaptureMethod == "" { input.LocationCaptureMethod = "unavailable" }
	if input.IncidentTimePrecision == "" {
		if input.EncounterDate != "" || input.ApproximateTime != "" { input.IncidentTimePrecision = "approximate" } else { input.IncidentTimePrecision = "unknown" }
	}
	if input.IncidentTimeSource == "" { input.IncidentTimeSource = "reporter" }
	input.ApproximateTime = strings.TrimSpace(input.ApproximateTime)
	input.OfficerIdentificationStatus = strings.TrimSpace(strings.ToLower(input.OfficerIdentificationStatus))
	input.OfficerName = strings.TrimSpace(input.OfficerName)
	input.ServiceNumber = strings.TrimSpace(input.ServiceNumber)
	input.OfficerDescription = strings.TrimSpace(input.OfficerDescription)
	input.UnitVehicleDetails = strings.TrimSpace(input.UnitVehicleDetails)
	input.WitnessDetails = strings.TrimSpace(input.WitnessDetails)
	input.Narrative = strings.TrimSpace(input.Narrative)
	input.ReporterContact.Email = strings.TrimSpace(input.ReporterContact.Email)
	input.ReporterContact.Phone = strings.TrimSpace(input.ReporterContact.Phone)
	input.ReporterContact.PreferredContact = strings.TrimSpace(strings.ToLower(input.ReporterContact.PreferredContact))
}

func (input complaintSubmissionRequest) validate() (*time.Time, *time.Time, bool) {
	if input.LocationCaptureMethod != "device_gps" && input.LocationCaptureMethod != "map_pin" && input.LocationCaptureMethod != "manually_described" && input.LocationCaptureMethod != "unavailable" {
		return nil, nil, false
	}
	if input.IncidentTimePrecision != "exact" && input.IncidentTimePrecision != "approximate" && input.IncidentTimePrecision != "unknown" {
		return nil, nil, false
	}
	if input.IncidentTimeSource != "reporter" && input.IncidentTimeSource != "device_clock" && input.IncidentTimeSource != "unknown" {
		return nil, nil, false
	}
	if len(input.IncidentTimezone) > 80 { return nil, nil, false }
	if _, err := time.LoadLocation(input.IncidentTimezone); err != nil { return nil, nil, false }
	if input.IncidentLocation == nil {
		if input.LocationCaptureMethod == "device_gps" || input.LocationCaptureMethod == "map_pin" { return nil, nil, false }
	} else {
		loc := input.IncidentLocation
		if input.LocationCaptureMethod != "device_gps" && input.LocationCaptureMethod != "map_pin" { return nil, nil, false }
		if math.IsNaN(loc.Latitude) || math.IsInf(loc.Latitude, 0) || loc.Latitude < -90 || loc.Latitude > 90 ||
			math.IsNaN(loc.Longitude) || math.IsInf(loc.Longitude, 0) || loc.Longitude < -180 || loc.Longitude > 180 { return nil, nil, false }
		if input.LocationCaptureMethod == "device_gps" {
			if loc.AccuracyM == nil || *loc.AccuracyM < 0 || *loc.AccuracyM > 100000 || math.IsNaN(*loc.AccuracyM) || math.IsInf(*loc.AccuracyM, 0) { return nil, nil, false }
			if _, err := time.Parse(time.RFC3339, loc.CapturedAt); err != nil { return nil, nil, false }
		} else if loc.AccuracyM != nil || loc.CapturedAt != "" { return nil, nil, false }
	}
	if input.ReporterMode != "anonymous" && input.ReporterMode != "confidential" {
		return nil, nil, false
	}
	if input.LocationType != "highway_road" && input.LocationType != "checkpoint" &&
		input.LocationType != "station_office" && input.LocationType != "other_public_location" &&
		input.LocationType != "unknown" {
		return nil, nil, false
	}
	if input.OfficerIdentificationStatus != "known" && input.OfficerIdentificationStatus != "partial" &&
		input.OfficerIdentificationStatus != "unavailable" && input.OfficerIdentificationStatus != "unknown" {
		return nil, nil, false
	}
	if input.OfficerIdentificationStatus == "known" && input.OfficerName == "" && input.ServiceNumber == "" {
		return nil, nil, false
	}
	if runeLength(input.AgencyOther) > 120 || runeLength(input.Landmark) > 160 ||
		runeLength(input.LocationDetails) > 240 || runeLength(input.WitnessDetails) > 500 ||
		(input.WitnessDetails != "" && !input.WitnessConsent) ||
		runeLength(input.OfficerName) > 120 || runeLength(input.ServiceNumber) > 80 ||
		runeLength(input.OfficerDescription) > 1000 || runeLength(input.UnitVehicleDetails) > 500 ||
		runeLength(input.Narrative) < 20 || runeLength(input.Narrative) > 5000 {
		return nil, nil, false
	}
	if input.AgencyID != "" && (input.AgencyUnknown || input.AgencyOther != "") {
		return nil, nil, false
	}
	if input.AgencyID == "" && !input.AgencyUnknown && input.AgencyOther == "" {
		return nil, nil, false
	}
	if input.AgencyID == "" && input.AgencyUnknown && input.AgencyOther != "" {
		return nil, nil, false
	}

	if input.ReporterMode == "anonymous" {
		if input.ReporterContact.Email != "" || input.ReporterContact.Phone != "" || input.ReporterContact.PreferredContact != "" {
			return nil, nil, false
		}
	} else {
		if input.ReporterContact.PreferredContact != "email" && input.ReporterContact.PreferredContact != "phone" {
			return nil, nil, false
		}
		if input.ReporterContact.Email == "" && input.ReporterContact.Phone == "" {
			return nil, nil, false
		}
		if input.ReporterContact.Email != "" {
			if len(input.ReporterContact.Email) > 254 {
				return nil, nil, false
			}
			address, err := mail.ParseAddress(input.ReporterContact.Email)
			if err != nil || address.Address != input.ReporterContact.Email {
				return nil, nil, false
			}
		}
		if input.ReporterContact.Phone != "" && !phonePattern.MatchString(input.ReporterContact.Phone) {
			return nil, nil, false
		}
		if input.ReporterContact.PreferredContact == "email" && input.ReporterContact.Email == "" {
			return nil, nil, false
		}
		if input.ReporterContact.PreferredContact == "phone" && input.ReporterContact.Phone == "" {
			return nil, nil, false
		}
	}

	if input.IncidentTimePrecision == "unknown" && (input.EncounterDate != "" || input.ApproximateTime != "") { return nil, nil, false }
	if input.IncidentTimePrecision != "unknown" && input.EncounterDate == "" { return nil, nil, false }
	if input.IncidentTimePrecision == "exact" && input.ApproximateTime == "" { return nil, nil, false }
	var encounterDate *time.Time
	if input.EncounterDate != "" {
		parsed, err := time.Parse("2006-01-02", input.EncounterDate)
		if err != nil {
			return nil, nil, false
		}
		encounterDate = &parsed
	}
	var approximateTime *time.Time
	if input.ApproximateTime != "" {
		parsed, err := time.Parse("15:04", input.ApproximateTime)
		if err != nil {
			return nil, nil, false
		}
		approximateTime = &parsed
	}
	return encounterDate, approximateTime, true
}

func (s *Server) isPublishedAgency(r *http.Request, agencyID string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(r.Context(), `
		SELECT EXISTS (
			SELECT 1 FROM agencies a
			JOIN directory_sources src ON src.id = a.source_id AND src.review_status = 'approved'
			WHERE a.id::text = $1
			  AND a.verification_status = 'verified'
			  AND a.is_enabled = TRUE
		)
	`, agencyID).Scan(&exists)
	return exists, err
}

func (s *Server) isVerifiedJurisdiction(r *http.Request, jurisdictionID string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(r.Context(), `
		SELECT EXISTS (
			SELECT 1 FROM jurisdictions j
			JOIN directory_sources src ON src.id = j.source_id AND src.review_status = 'approved'
			WHERE j.id::text = $1
			  AND j.country_code = 'NG'
			  AND j.jurisdiction_type IN ('state', 'lga')
			  AND j.verification_status = 'verified'
		)
	`, jurisdictionID).Scan(&exists)
	return exists, err
}

func runeLength(value string) int {
	return len([]rune(value))
}

func newCaseReference() (string, error) {
	random := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, random); err != nil {
		return "", err
	}
	return "IDX-" + base64.RawURLEncoding.EncodeToString(random), nil
}

func validCaseReference(reference string) bool {
	if len(reference) != 36 || !strings.HasPrefix(reference, "IDX-") {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(reference, "IDX-"))
	return err == nil && len(decoded) == 24
}

func newComplaintUUID() (string, error) {
	random := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, random); err != nil {
		return "", err
	}
	random[6] = (random[6] & 0x0f) | 0x40
	random[8] = (random[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", random[:4], random[4:6], random[6:8], random[8:10], random[10:]), nil
}

func requireJSONRequest(w http.ResponseWriter, r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "application_json_required")
		return false
	}
	return true
}
