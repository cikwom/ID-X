package migrate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/cikwom/id-x/backend/internal/adminauth"
	"github.com/cikwom/id-x/backend/internal/evidence"
	"github.com/cikwom/id-x/backend/internal/httpapi"
)

func TestPostgresMigrationsApplyOnceAndCreateFailClosedDirectory(t *testing.T) {
	databaseURL := os.Getenv("ID_X_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set ID_X_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(2)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}

	// CI supplies a fresh, disposable PostgreSQL database for this test.
	migrationDir := filepath.Clean("../../../database/migrations")
	if err := Up(ctx, db, migrationDir); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	if err := Up(ctx, db, migrationDir); err != nil {
		t.Fatalf("second migration run should be idempotent: %v", err)
	}

	var migrationCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations").Scan(&migrationCount); err != nil {
		t.Fatal(err)
	}
	if migrationCount != 13 {
		t.Fatalf("expected thirteen applied migrations, got %d", migrationCount)
	}
	var retentionPolicyCount, activeRetentionPolicyCount int
	if err := db.QueryRowContext(ctx, `
		SELECT count(*), count(*) FILTER (WHERE is_active)
		FROM complaint_retention_policies
	`).Scan(&retentionPolicyCount, &activeRetentionPolicyCount); err != nil {
		t.Fatalf("read retention policy foundation: %v", err)
	}
	if retentionPolicyCount != 0 || activeRetentionPolicyCount != 0 {
		t.Fatalf("retention policy registry must start empty pending legal approval; rows=%d active=%d", retentionPolicyCount, activeRetentionPolicyCount)
	}
	var legalHoldIndexCount, privacyRequestTableCount, privacyEventTableCount, privacyRequestTriggerCount int
	if err := db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = 'complaint_legal_holds_one_active_per_case'),
			(SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'complaint_privacy_requests'),
			(SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'complaint_privacy_request_events'),
			(SELECT count(DISTINCT trigger_name) FROM information_schema.triggers WHERE trigger_schema = current_schema() AND trigger_name IN ('complaint_privacy_requests_protected', 'complaint_privacy_requests_audit_insert', 'complaint_privacy_requests_audit_update', 'complaint_privacy_request_events_immutable'))
	`).Scan(&legalHoldIndexCount, &privacyRequestTableCount, &privacyEventTableCount, &privacyRequestTriggerCount); err != nil {
		t.Fatalf("verify privacy safeguards schema: %v", err)
	}
	if legalHoldIndexCount != 1 || privacyRequestTableCount != 1 || privacyEventTableCount != 1 || privacyRequestTriggerCount != 4 {
		t.Fatalf("expected legal-hold uniqueness, request register, event history, and four workflow triggers; index=%d requests=%d events=%d triggers=%d", legalHoldIndexCount, privacyRequestTableCount, privacyEventTableCount, privacyRequestTriggerCount)
	}

	var incidentLocationColumns, evidenceTableCount, evidenceProtectionTriggerCount int
	if err := db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM information_schema.columns
			 WHERE table_schema = current_schema() AND table_name = 'complaints'
			 AND column_name IN ('incident_location_ciphertext', 'location_capture_method', 'location_accuracy_m', 'location_captured_at', 'incident_timezone', 'incident_time_precision', 'incident_time_source')),
			(SELECT count(*) FROM information_schema.tables
			 WHERE table_schema = current_schema() AND table_name = 'complaint_evidence_objects'),
			(SELECT count(DISTINCT trigger_name) FROM information_schema.triggers
			 WHERE trigger_schema = current_schema() AND trigger_name = 'complaint_evidence_objects_protected')
	`).Scan(&incidentLocationColumns, &evidenceTableCount, &evidenceProtectionTriggerCount); err != nil {
		t.Fatalf("verify incident location and evidence schema: %v", err)
	}
	if incidentLocationColumns != 7 || evidenceTableCount != 1 || evidenceProtectionTriggerCount != 1 {
		t.Fatalf("expected seven location provenance columns, evidence manifest, and protection trigger; columns=%d evidence=%d triggers=%d", incidentLocationColumns, evidenceTableCount, evidenceProtectionTriggerCount)
	}

	var evidenceKeyVersionColumnCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'complaint_evidence_objects' AND column_name = 'encryption_key_version' AND is_nullable = 'NO'").Scan(&evidenceKeyVersionColumnCount); err != nil {
		t.Fatalf("verify evidence encryption key version column: %v", err)
	}
	if evidenceKeyVersionColumnCount != 1 {
		t.Fatalf("expected required evidence encryption key version column, got %d", evidenceKeyVersionColumnCount)
	}
	var evidenceKeyVersionGuard int
	if err := db.QueryRowContext(ctx, "SELECT position('NEW.encryption_key_version' IN pg_get_functiondef('protect_complaint_evidence_object()'::regprocedure))").Scan(&evidenceKeyVersionGuard); err != nil {
		t.Fatalf("verify evidence encryption key version immutability guard: %v", err)
	}
	if evidenceKeyVersionGuard == 0 {
		t.Fatal("evidence encryption key version must be immutable in the database guard")
	}

	var evidenceRetryColumnCount, evidenceRetryIndexCount, evidenceRetryGuard int
	if err := db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM information_schema.columns
			 WHERE table_schema = current_schema() AND table_name = 'complaint_evidence_objects'
			 AND column_name IN ('scan_attempt_count', 'next_scan_at')),
			(SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema()
			 AND indexname = 'complaint_evidence_pending_scan_schedule'),
			position('NEW.scan_attempt_count' IN pg_get_functiondef('protect_complaint_evidence_object()'::regprocedure))
	`).Scan(&evidenceRetryColumnCount, &evidenceRetryIndexCount, &evidenceRetryGuard); err != nil {
		t.Fatalf("verify pending evidence retry schedule: %v", err)
	}
	if evidenceRetryColumnCount != 2 || evidenceRetryIndexCount != 1 || evidenceRetryGuard == 0 {
		t.Fatalf("expected retry columns, partial index, and database retry-transition guard; columns=%d index=%d guard=%d", evidenceRetryColumnCount, evidenceRetryIndexCount, evidenceRetryGuard)
	}


	var agencyCount, enabledCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*), count(*) FILTER (WHERE is_enabled) FROM agencies").Scan(&agencyCount, &enabledCount); err != nil {
		t.Fatal(err)
	}
	if agencyCount != 6 || enabledCount != 0 {
		t.Fatalf("expected 6 seeded, disabled agencies; got total=%d enabled=%d", agencyCount, enabledCount)
	}

	var countryCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM jurisdictions WHERE jurisdiction_type = 'country' AND name = 'Nigeria'").Scan(&countryCount); err != nil {
		t.Fatal(err)
	}
	if countryCount != 1 {
		t.Fatalf("expected Nigeria country seed, got %d rows", countryCount)
	}


	var stateCount, lgaCount, verifiedCount int
	if err := db.QueryRowContext(ctx, `
		SELECT
			count(*) FILTER (WHERE jurisdiction_type = 'state'),
			count(*) FILTER (WHERE jurisdiction_type = 'lga'),
			count(*) FILTER (WHERE verification_status = 'verified')
		FROM jurisdictions
		WHERE country_code = 'NG'
	`).Scan(&stateCount, &lgaCount, &verifiedCount); err != nil {
		t.Fatal(err)
	}
	if stateCount != 37 || lgaCount != 774 || verifiedCount != 812 {
		t.Fatalf("expected 37 verified states and 774 verified LGAs (812 verified rows including Nigeria), got states=%d lgas=%d verified=%d", stateCount, lgaCount, verifiedCount)
	}


	expectedLGAByState := map[string]int{
		"Abia": 17, "Adamawa": 21, "Akwa Ibom": 31, "Anambra": 21,
		"Bauchi": 20, "Bayelsa": 8, "Benue": 23, "Borno": 27,
		"Cross River": 18, "Delta": 25, "Ebonyi": 13, "Edo": 18,
		"Ekiti": 16, "Enugu": 17, "Federal Capital Territory": 6,
		"Gombe": 11, "Imo": 27, "Jigawa": 27, "Kaduna": 23,
		"Kano": 44, "Katsina": 34, "Kebbi": 21, "Kogi": 21,
		"Kwara": 16, "Lagos": 20, "Nasarawa": 13, "Niger": 25,
		"Ogun": 20, "Ondo": 18, "Osun": 30, "Oyo": 33,
		"Plateau": 17, "Rivers": 23, "Sokoto": 23, "Taraba": 16,
		"Yobe": 17, "Zamfara": 14,
	}
	countRows, err := db.QueryContext(ctx, `
		SELECT state.name, count(lga.id)
		FROM jurisdictions AS state
		LEFT JOIN jurisdictions AS lga
		  ON lga.parent_id = state.id AND lga.jurisdiction_type = 'lga'
		WHERE state.jurisdiction_type = 'state' AND state.country_code = 'NG'
		GROUP BY state.id, state.name
	`)
	if err != nil {
		t.Fatal(err)
	}
	seenStateCounts := 0
	for countRows.Next() {
		var name string
		var count int
		if err := countRows.Scan(&name, &count); err != nil {
			countRows.Close()
			t.Fatal(err)
		}
		expected, ok := expectedLGAByState[name]
		if !ok || count != expected {
			countRows.Close()
			t.Fatalf("unexpected LGA count for %s: got %d, expected %d (known=%t)", name, count, expected, ok)
		}
		delete(expectedLGAByState, name)
		seenStateCounts++
	}
	if err := countRows.Err(); err != nil {
		countRows.Close()
		t.Fatal(err)
	}
	countRows.Close()
	if seenStateCounts != 37 || len(expectedLGAByState) != 0 {
		t.Fatalf("expected all 37 INEC state/FCT LGA totals to match; rows=%d missing=%v", seenStateCounts, expectedLGAByState)
	}

	// Exercise the public jurisdiction selectors against the migrated data.
	api := httpapi.New(db, nil)
	stateResponse := httptest.NewRecorder()
	api.ServeHTTP(stateResponse, httptest.NewRequest(http.MethodGet, "/api/v1/jurisdictions/states", nil))
	if stateResponse.Code != http.StatusOK {
		t.Fatalf("state selector endpoint returned %d: %s", stateResponse.Code, stateResponse.Body.String())
	}
	var statesPayload struct {
		Data []struct {
			ID   string `json:"id"`
			Code string `json:"code"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.NewDecoder(stateResponse.Body).Decode(&statesPayload); err != nil {
		t.Fatalf("decode state selector response: %v", err)
	}
	if len(statesPayload.Data) != 37 {
		t.Fatalf("expected 37 states in selector, got %d", len(statesPayload.Data))
	}
	var kanoID string
	for _, state := range statesPayload.Data {
		if state.Name == "Kano" {
			kanoID = state.ID
			break
		}
	}
	if kanoID == "" {
		t.Fatal("Kano missing from verified state selector")
	}

	lgaResponse := httptest.NewRecorder()
	api.ServeHTTP(lgaResponse, httptest.NewRequest(http.MethodGet, "/api/v1/jurisdictions/states/"+kanoID+"/lgas", nil))
	if lgaResponse.Code != http.StatusOK {
		t.Fatalf("Kano LGA selector endpoint returned %d: %s", lgaResponse.Code, lgaResponse.Body.String())
	}
	var lgasPayload struct {
		Data []struct {
			ID   string `json:"id"`
			Code string `json:"code"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.NewDecoder(lgaResponse.Body).Decode(&lgasPayload); err != nil {
		t.Fatalf("decode Kano LGA selector response: %v", err)
	}
	if len(lgasPayload.Data) != 44 {
		t.Fatalf("expected 44 Kano LGAs in selector, got %d", len(lgasPayload.Data))
	}

	// Seed one verified, public test officer to exercise all directory filters.
	var testSourceID, testAgencyID, testCommandID, testLGAID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO directory_sources (source_type, title, source_url, issuing_body, review_status, checked_at)
		VALUES ('official_website', 'Integration directory source', 'https://example.test/id-x-directory', 'Integration Tests', 'approved', now())
		RETURNING id::text
	`).Scan(&testSourceID); err != nil {
		t.Fatalf("create test directory source: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO agencies (code, name, verification_status, source_id, verified_at, is_enabled)
		VALUES ('TEST_DIRECTORY', 'Integration Test Agency', 'verified', $1::uuid, now(), TRUE)
		RETURNING id::text
	`, testSourceID).Scan(&testAgencyID); err != nil {
		t.Fatalf("create test directory agency: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO agency_commands (agency_id, jurisdiction_id, command_type, name, verification_status, source_id, verified_at, is_enabled)
		VALUES ($1::uuid, $2::uuid, 'state', 'Kano Integration Command', 'verified', $3::uuid, now(), TRUE)
		RETURNING id::text
	`, testAgencyID, kanoID, testSourceID).Scan(&testCommandID); err != nil {
		t.Fatalf("create test directory command: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT lga.id::text
		FROM jurisdictions AS lga
		JOIN jurisdictions AS state ON state.id = lga.parent_id
		WHERE state.code = 'NG020' AND lga.name = 'Dala' AND lga.jurisdiction_type = 'lga'
	`).Scan(&testLGAID); err != nil {
		t.Fatalf("find Kano Dala LGA: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO officers (
			agency_id, command_id, jurisdiction_id, full_name, official_rank_or_title,
			public_role_description, verification_status, source_id, verified_at, public_listing_enabled
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'Amina Test Officer', 'Inspector',
		        'Integration test record only', 'verified', $4::uuid, now(), TRUE)
	`, testAgencyID, testCommandID, testLGAID, testSourceID); err != nil {
		t.Fatalf("create test public officer: %v", err)
	}

	checkOfficerSearch := func(query string) {
		t.Helper()
		response := httptest.NewRecorder()
		api.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/officers?"+query, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("officer search %q returned %d: %s", query, response.Code, response.Body.String())
		}
		var payload struct {
			Data []struct {
				Name string `json:"name"`
			} `json:"data"`
		}
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
			t.Fatalf("decode officer search %q: %v", query, err)
		}
		if len(payload.Data) != 1 || payload.Data[0].Name != "Amina Test Officer" {
			t.Fatalf("officer search %q should return the test officer exactly once, got %+v", query, payload.Data)
		}
	}
	checkOfficerSearch("agency_id=" + testAgencyID)
	checkOfficerSearch("jurisdiction_id=" + kanoID) // State filter includes officers assigned to its LGAs.
	checkOfficerSearch("jurisdiction_id=" + testLGAID)
	checkOfficerSearch("command_id=" + testCommandID)
	checkOfficerSearch("q=Amina%20Test%20Officer")

	// Complaint intake is fail-closed unless explicitly enabled with encryption and rate-limit keys.
	testEncryptionKey := []byte("01234567890123456789012345678901")
	testRateLimitKey := []byte("abcdefghijklmnopqrstuvwxyz123456")
	complaintAPI := httpapi.NewWithSecuritySettings(db, nil, testEncryptionKey, testRateLimitKey, true)
	requestCounter := 0
	newJSONRequest := func(method, path string, body []byte) *http.Request {
		requestCounter++
		request := httptest.NewRequest(method, path, bytes.NewReader(body))
		request.RemoteAddr = fmt.Sprintf("198.51.100.%d:1234", requestCounter)
		request.Header.Set("Content-Type", "application/json")
		return request
	}
	anonymousReport := map[string]any{
		"reporter_mode": "anonymous",
		"agency_id": testAgencyID,
		"agency_unknown": false,
		"jurisdiction_id": kanoID,
		"location_type": "checkpoint",
		"landmark": "Near Dala market",
		"location_details": "Northbound checkpoint beside the market entrance",
		"encounter_date": "2026-12-15",
		"approximate_time": "10:30",
		"officer_identification_status": "unavailable",
		"officer_description": "Dark uniform; name tag not visible",
		"unit_vehicle_details": "White vehicle with partial unit marking",
		"witness_details": "One nearby shopkeeper agreed to be identified as a witness",
		"witness_consent": true,
		"narrative": "An officer stopped me at a checkpoint and would not identify himself.",
	}
	anonymousBody, err := json.Marshal(anonymousReport)
	if err != nil {
		t.Fatal(err)
	}
	invalidWitnessReport := make(map[string]any, len(anonymousReport))
	for key, value := range anonymousReport {
		invalidWitnessReport[key] = value
	}
	invalidWitnessReport["witness_consent"] = false
	invalidWitnessBody, _ := json.Marshal(invalidWitnessReport)
	invalidWitnessResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(invalidWitnessResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints", invalidWitnessBody))
	if invalidWitnessResponse.Code != http.StatusBadRequest {
		t.Fatalf("witness details without consent must be rejected, got %d", invalidWitnessResponse.Code)
	}
	invalidKnownReport := make(map[string]any, len(anonymousReport))
	for key, value := range anonymousReport {
		invalidKnownReport[key] = value
	}
	invalidKnownReport["officer_identification_status"] = "known"
	invalidKnownBody, _ := json.Marshal(invalidKnownReport)
	invalidKnownResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(invalidKnownResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints", invalidKnownBody))
	if invalidKnownResponse.Code != http.StatusBadRequest {
		t.Fatalf("known officer identification without a name or service number must be rejected, got %d", invalidKnownResponse.Code)
	}
	wrongContentType := httptest.NewRecorder()
	complaintAPI.ServeHTTP(wrongContentType, httptest.NewRequest(http.MethodPost, "/api/v1/complaints", bytes.NewReader(anonymousBody)))
	if wrongContentType.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("complaint intake must reject non-JSON content types, got %d", wrongContentType.Code)
	}
	anonymousResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(anonymousResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints", anonymousBody))
	if anonymousResponse.Code != http.StatusCreated {
		t.Fatalf("anonymous complaint submission returned %d: %s", anonymousResponse.Code, anonymousResponse.Body.String())
	}
	if anonymousResponse.Header().Get("Cache-Control") != "no-store" || anonymousResponse.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("complaint submission response must not be cached or used as a referrer")
	}
	var anonymousResult struct {
		CaseReference string `json:"case_reference"`
		Status        string `json:"status"`
	}
	if err := json.NewDecoder(anonymousResponse.Body).Decode(&anonymousResult); err != nil {
		t.Fatalf("decode anonymous complaint response: %v", err)
	}
	if len(anonymousResult.CaseReference) != 36 || !strings.HasPrefix(anonymousResult.CaseReference, "IDX-") || anonymousResult.Status != "received" {
		t.Fatalf("unexpected anonymous complaint response: %+v", anonymousResult)
	}

	anonymousHash := sha256.Sum256([]byte(anonymousResult.CaseReference))
	var anonymousID, anonymousMode, anonymousStatus string
	var anonymousUnknown bool
	var narrativeCiphertext, locationDetailsCiphertext, witnessDetailsCiphertext []byte
	var witnessConsentConfirmed bool
	if err := db.QueryRowContext(ctx, `
		SELECT id::text, reporter_mode, status, agency_unknown, narrative_ciphertext,
		       location_details_ciphertext, witness_details_ciphertext, witness_consent_confirmed
		FROM complaints WHERE case_reference_hash = $1
	`, anonymousHash[:]).Scan(&anonymousID, &anonymousMode, &anonymousStatus, &anonymousUnknown, &narrativeCiphertext, &locationDetailsCiphertext, &witnessDetailsCiphertext, &witnessConsentConfirmed); err != nil {
		t.Fatalf("read anonymous complaint row: %v", err)
	}
	if anonymousMode != "anonymous" || anonymousStatus != "received" || anonymousUnknown ||
		len(locationDetailsCiphertext) == 0 || len(witnessDetailsCiphertext) == 0 || !witnessConsentConfirmed ||
		bytes.Contains(narrativeCiphertext, []byte(anonymousReport["narrative"].(string))) ||
		bytes.Contains(locationDetailsCiphertext, []byte(anonymousReport["location_details"].(string))) ||
		bytes.Contains(witnessDetailsCiphertext, []byte(anonymousReport["witness_details"].(string))) {
		t.Fatal("anonymous complaint fields were not stored with the expected privacy protections")
	}
	var anonymousContactCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM complaint_reporter_contacts WHERE complaint_id = $1::uuid", anonymousID).Scan(&anonymousContactCount); err != nil {
		t.Fatal(err)
	}
	if anonymousContactCount != 0 {
		t.Fatalf("anonymous report must not create reporter contact data; got %d rows", anonymousContactCount)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO complaint_reporter_contacts (complaint_id, contact_ciphertext, encryption_key_version)
		VALUES ($1::uuid, $2, 1)
	`, anonymousID, []byte("must-not-be-stored")); err == nil {
		t.Fatal("database must reject contact data attached to an anonymous report")
	}

	// Evidence uploads are streamed into encrypted quarantine, scanned, then
	// promoted to encrypted clean storage before the manifest is committed.
	cleanProcessor, quarantineRaw, cleanRaw := newIntegrationEvidenceProcessor(t, integrationEvidenceScanner{clean: true})
	evidenceAPI := httpapi.NewWithEvidenceSettings(db, nil, testEncryptionKey, testRateLimitKey, true, cleanProcessor)
	uploadEvidence := func(api http.Handler, caseReference, filename string, fileBytes []byte) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("case_reference", caseReference); err != nil { t.Fatal(err) }
		part, err := writer.CreateFormFile("file", filename)
		if err != nil { t.Fatal(err) }
		if _, err := part.Write(fileBytes); err != nil { t.Fatal(err) }
		if err := writer.Close(); err != nil { t.Fatal(err) }
		request := httptest.NewRequest(http.MethodPost, "/api/v1/complaints/evidence", &body)
		requestCounter++
		request.RemoteAddr = fmt.Sprintf("198.51.100.%d:1234", requestCounter)
		request.Header.Set("Content-Type", writer.FormDataContentType())
		recorder := httptest.NewRecorder()
		api.ServeHTTP(recorder, request)
		return recorder
	}
	cleanEvidenceBytes := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("PRIVATE_EVIDENCE_BYTES"), 100)...)
	cleanEvidenceResponse := uploadEvidence(evidenceAPI, anonymousResult.CaseReference, "private-proof.pdf", cleanEvidenceBytes)
	if cleanEvidenceResponse.Code != http.StatusCreated {
		t.Fatalf("clean evidence upload returned %d: %s", cleanEvidenceResponse.Code, cleanEvidenceResponse.Body.String())
	}
	cleanEvidenceResponseBody := cleanEvidenceResponse.Body.String()
	var cleanEvidenceResult struct {
		EvidenceID string `json:"evidence_id"`
		ScanStatus string `json:"scan_status"`
	}
	if err := json.NewDecoder(strings.NewReader(cleanEvidenceResponseBody)).Decode(&cleanEvidenceResult); err != nil { t.Fatal(err) }
	if cleanEvidenceResult.EvidenceID == "" || cleanEvidenceResult.ScanStatus != "clean" {
		t.Fatalf("unexpected clean evidence response: %+v", cleanEvidenceResult)
	}
	var storedComplaintID, storedObjectKey, storedMediaType, storedScanStatus string
	var storedSize int64
	var storedKeyVersion int32
	var storedScannedAt bool
	if err := db.QueryRowContext(ctx, "SELECT complaint_id::text, storage_object_key, media_type, byte_size, scan_status, encryption_key_version, scanned_at IS NOT NULL FROM complaint_evidence_objects WHERE id = $1::uuid", cleanEvidenceResult.EvidenceID).Scan(&storedComplaintID, &storedObjectKey, &storedMediaType, &storedSize, &storedScanStatus, &storedKeyVersion, &storedScannedAt); err != nil {
		t.Fatalf("read clean evidence manifest: %v", err)
	}
	if storedComplaintID != anonymousID || storedMediaType != "application/pdf" || storedSize != int64(len(cleanEvidenceBytes)) ||
		storedScanStatus != "clean" || storedKeyVersion != 3 || !storedScannedAt {
		t.Fatalf("unexpected clean evidence manifest: complaint=%s media=%s size=%d status=%s key_version=%d scanned=%t",
			storedComplaintID, storedMediaType, storedSize, storedScanStatus, storedKeyVersion, storedScannedAt)
	}
	cleanRawObject, err := cleanRaw.OpenRaw(ctx, storedObjectKey)
	if err != nil { t.Fatal(err) }
	cleanCiphertext, err := io.ReadAll(cleanRawObject)
	_ = cleanRawObject.Close()
	if err != nil { t.Fatal(err) }
	if bytes.Contains(cleanCiphertext, []byte("PRIVATE_EVIDENCE_BYTES")) || bytes.HasPrefix(cleanCiphertext, []byte("%PDF-")) {
		t.Fatal("clean evidence bytes were stored without encryption")
	}
	if _, err := quarantineRaw.OpenRaw(ctx, storedObjectKey); !os.IsNotExist(err) {
		t.Fatalf("clean evidence should no longer be in quarantine: %v", err)
	}
	if strings.Contains(cleanEvidenceResponseBody, storedObjectKey) || strings.Contains(cleanEvidenceResponseBody, anonymousResult.CaseReference) {
		t.Fatal("evidence upload response exposed a storage key or case reference")
	}
	var evidenceAuditMetadata string
	if err := db.QueryRowContext(ctx, "SELECT metadata::text FROM complaint_audit_events WHERE complaint_id = $1::uuid AND action = 'evidence_received'", anonymousID).Scan(&evidenceAuditMetadata); err != nil { t.Fatal(err) }
	if strings.Contains(evidenceAuditMetadata, "private-proof.pdf") || strings.Contains(evidenceAuditMetadata, anonymousResult.CaseReference) || strings.Contains(evidenceAuditMetadata, storedObjectKey) {
		t.Fatal("evidence audit metadata must not contain filenames, case references, or storage keys")
	}

	duplicateEvidenceResponse := uploadEvidence(evidenceAPI, anonymousResult.CaseReference, "duplicate.pdf", cleanEvidenceBytes)
	if duplicateEvidenceResponse.Code != http.StatusConflict {
		t.Fatalf("duplicate evidence should be rejected, got %d: %s", duplicateEvidenceResponse.Code, duplicateEvidenceResponse.Body.String())
	}
	var cleanManifestCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM complaint_evidence_objects WHERE complaint_id = $1::uuid", anonymousID).Scan(&cleanManifestCount); err != nil { t.Fatal(err) }
	if cleanManifestCount != 1 { t.Fatalf("duplicate upload changed evidence manifest count: %d", cleanManifestCount) }

	infectedProcessor, infectedQuarantineRaw, _ := newIntegrationEvidenceProcessor(t, integrationEvidenceScanner{clean: false})
	infectedAPI := httpapi.NewWithEvidenceSettings(db, nil, testEncryptionKey, testRateLimitKey, true, infectedProcessor)
	infectedBytes := append([]byte("%PDF-1.7\n"), []byte("INFECTED_TEST_FIXTURE")...)
	infectedResponse := uploadEvidence(infectedAPI, anonymousResult.CaseReference, "infected.pdf", infectedBytes)
	if infectedResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("infected evidence should be rejected, got %d: %s", infectedResponse.Code, infectedResponse.Body.String())
	}
	var rejectedID, rejectedKey, rejectedStatus string
	if err := db.QueryRowContext(ctx, "SELECT id::text, storage_object_key, scan_status FROM complaint_evidence_objects WHERE complaint_id = $1::uuid AND scan_status = 'rejected'", anonymousID).Scan(&rejectedID, &rejectedKey, &rejectedStatus); err != nil { t.Fatal(err) }
	if rejectedStatus != "rejected" { t.Fatalf("expected rejected evidence status, got %s", rejectedStatus) }
	infectedRaw, err := infectedQuarantineRaw.OpenRaw(ctx, rejectedKey)
	if err != nil { t.Fatalf("rejected evidence must remain quarantined: %v", err) }
	infectedCiphertext, err := io.ReadAll(infectedRaw)
	_ = infectedRaw.Close()
	if err != nil { t.Fatal(err) }
	if bytes.Contains(infectedCiphertext, []byte("INFECTED_TEST_FIXTURE")) { t.Fatal("rejected evidence was not encrypted at rest") }

	pendingProcessor, pendingQuarantineRaw, _ := newIntegrationEvidenceProcessor(t, integrationEvidenceScanner{err: errors.New("scanner unavailable")})
	pendingAPI := httpapi.NewWithEvidenceSettings(db, nil, testEncryptionKey, testRateLimitKey, true, pendingProcessor)
	pendingBytes := append([]byte("%PDF-1.7\n"), []byte("PENDING_SCAN_FIXTURE")...)
	pendingResponse := uploadEvidence(pendingAPI, anonymousResult.CaseReference, "pending.pdf", pendingBytes)
	if pendingResponse.Code != http.StatusAccepted {
		t.Fatalf("scanner outage should leave evidence pending, got %d: %s", pendingResponse.Code, pendingResponse.Body.String())
	}
	var pendingKey string
	var pendingScannedAt bool
	if err := db.QueryRowContext(ctx, "SELECT storage_object_key, scanned_at IS NOT NULL FROM complaint_evidence_objects WHERE complaint_id = $1::uuid AND scan_status = 'pending'", anonymousID).Scan(&pendingKey, &pendingScannedAt); err != nil { t.Fatal(err) }
	if pendingScannedAt { t.Fatal("pending evidence must not have a scan completion timestamp") }
	pendingRaw, err := pendingQuarantineRaw.OpenRaw(ctx, pendingKey)
	if err != nil { t.Fatalf("pending evidence must remain quarantined: %v", err) }
	pendingCiphertext, err := io.ReadAll(pendingRaw)
	_ = pendingRaw.Close()
	if err != nil { t.Fatal(err) }
	if bytes.Contains(pendingCiphertext, []byte("PENDING_SCAN_FIXTURE")) { t.Fatal("pending evidence was not encrypted at rest") }

	unsupportedResponse := uploadEvidence(evidenceAPI, anonymousResult.CaseReference, "unsupported.txt", []byte("not an allowed evidence type"))
	if unsupportedResponse.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("unsupported evidence content should be rejected, got %d: %s", unsupportedResponse.Code, unsupportedResponse.Body.String())
	}
	emptyResponse := uploadEvidence(evidenceAPI, anonymousResult.CaseReference, "empty.pdf", nil)
	if emptyResponse.Code != http.StatusBadRequest {
		t.Fatalf("empty evidence file should be rejected, got %d: %s", emptyResponse.Code, emptyResponse.Body.String())
	}

	statusLookupBody, _ := json.Marshal(map[string]string{"case_reference": anonymousResult.CaseReference})
	statusResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(statusResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints/status", statusLookupBody))
	if statusResponse.Code != http.StatusOK {
		t.Fatalf("public case status returned %d: %s", statusResponse.Code, statusResponse.Body.String())
	}
	if statusResponse.Header().Get("Cache-Control") != "no-store" || statusResponse.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("case status response must not be cached or used as a referrer")
	}
	if strings.Contains(statusResponse.Body.String(), anonymousReport["narrative"].(string)) || strings.Contains(statusResponse.Body.String(), "reporter_mode") || strings.Contains(statusResponse.Body.String(), anonymousResult.CaseReference) {
		t.Fatal("public status response leaked private complaint content")
	}
	var publicStatus struct {
		Status string `json:"status"`
		Events []struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"events"`
	}
	if err := json.NewDecoder(statusResponse.Body).Decode(&publicStatus); err != nil {
		t.Fatal(err)
	}
	if publicStatus.Status != "received" || len(publicStatus.Events) != 1 || strings.Contains(strings.ToLower(publicStatus.Events[0].Message), "referred") == false {
		t.Fatalf("unexpected public status timeline: %+v", publicStatus)
	}

	// Confidential contact details are encrypted in a separate table.
	confidentialReport := map[string]any{
		"reporter_mode": "confidential",
		"agency_unknown": true,
		"location_type": "highway_road",
		"location_details": "Eastbound near the bridge entrance",
		"witness_details": "A nearby driver agreed to be identified as a witness",
		"witness_consent": true,
		"officer_identification_status": "partial",
		"narrative": "I need a confidential follow-up about this roadside encounter.",
		"reporter_contact": map[string]string{
			"email": "reporter@example.test",
			"phone": "",
			"preferred_contact": "email",
		},
	}
	confidentialBody, err := json.Marshal(confidentialReport)
	if err != nil {
		t.Fatal(err)
	}
	confidentialResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(confidentialResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints", confidentialBody))
	if confidentialResponse.Code != http.StatusCreated {
		t.Fatalf("confidential complaint submission returned %d: %s", confidentialResponse.Code, confidentialResponse.Body.String())
	}
	var confidentialResult struct {
		CaseReference string `json:"case_reference"`
	}
	if err := json.NewDecoder(confidentialResponse.Body).Decode(&confidentialResult); err != nil {
		t.Fatal(err)
	}
	confidentialHash := sha256.Sum256([]byte(confidentialResult.CaseReference))
	var contactCiphertext []byte
	if err := db.QueryRowContext(ctx, `
		SELECT contact_ciphertext
		FROM complaint_reporter_contacts
		WHERE complaint_id = (SELECT id FROM complaints WHERE case_reference_hash = $1)
	`, confidentialHash[:]).Scan(&contactCiphertext); err != nil {
		t.Fatalf("read confidential contact ciphertext: %v", err)
	}
	if bytes.Contains(contactCiphertext, []byte("reporter@example.test")) {
		t.Fatal("confidential reporter contact must not be stored in plaintext")
	}
	var contactAuditMetadata string
	if err := db.QueryRowContext(ctx, `
		SELECT metadata::text FROM complaint_audit_events
		WHERE complaint_id = (SELECT id FROM complaints WHERE case_reference_hash = $1)
	`, confidentialHash[:]).Scan(&contactAuditMetadata); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(contactAuditMetadata, "reporter@example.test") {
		t.Fatal("complaint audit metadata must not contain reporter contact details")
	}

	var complaintStatusEventID int64
	if err := db.QueryRowContext(ctx, `
		SELECT id FROM complaint_status_events
		WHERE complaint_id = (SELECT id FROM complaints WHERE case_reference_hash = $1)
	`, anonymousHash[:]).Scan(&complaintStatusEventID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE complaint_status_events SET public_message = 'tampered' WHERE id = $1", complaintStatusEventID); err == nil {
		t.Fatal("expected complaint status timeline updates to be rejected")
	}
	var complaintAuditEventID int64
	if err := db.QueryRowContext(ctx, `
		SELECT id FROM complaint_audit_events
		WHERE complaint_id = (SELECT id FROM complaints WHERE case_reference_hash = $1)
	`, anonymousHash[:]).Scan(&complaintAuditEventID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM complaint_audit_events WHERE id = $1", complaintAuditEventID); err == nil {
		t.Fatal("expected complaint audit deletion to be rejected")
	}

	// Reject contact data on anonymous submissions and missing contact on confidential ones.
	invalidAnonymous := map[string]any{
		"reporter_mode": "anonymous", "agency_unknown": true,
		"location_type": "unknown", "officer_identification_status": "unknown",
		"narrative": "This report should be rejected because contact data is included.",
		"reporter_contact": map[string]string{"email": "not-allowed@example.test"},
	}
	invalidBody, _ := json.Marshal(invalidAnonymous)
	invalidResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(invalidResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints", invalidBody))
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("anonymous submission with contact data should return 400, got %d", invalidResponse.Code)
	}

	missingContact := map[string]any{
		"reporter_mode": "confidential", "agency_unknown": true,
		"location_type": "unknown", "officer_identification_status": "unknown",
		"narrative": "This confidential report has no way to contact the reporter.",
	}
	missingBody, _ := json.Marshal(missingContact)
	missingResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(missingResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints", missingBody))
	if missingResponse.Code != http.StatusBadRequest {
		t.Fatalf("confidential submission without contact should return 400, got %d", missingResponse.Code)
	}

	disabledComplaintAPI := httpapi.New(db, nil)
	disabledResponse := httptest.NewRecorder()
	disabledComplaintAPI.ServeHTTP(disabledResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints/status", statusLookupBody))
	if disabledResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("complaint endpoints should be disabled by default, got %d", disabledResponse.Code)
	}

	unknownCaseBody, _ := json.Marshal(map[string]string{"case_reference": "IDX-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"})
	unknownCaseResponse := httptest.NewRecorder()
	complaintAPI.ServeHTTP(unknownCaseResponse, newJSONRequest(http.MethodPost, "/api/v1/complaints/status", unknownCaseBody))
	if unknownCaseResponse.Code != http.StatusNotFound {
		t.Fatalf("unknown case reference should return 404, got %d", unknownCaseResponse.Code)
	}

	var adminCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM admin_users").Scan(&adminCount); err != nil {
		t.Fatal(err)
	}
	if adminCount != 0 {
		t.Fatalf("migration must not create a default administrator; got %d", adminCount)
	}

	var sessionCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM admin_sessions").Scan(&sessionCount); err != nil {
		t.Fatal(err)
	}
	if sessionCount != 0 {
		t.Fatalf("expected no bootstrap sessions, got %d", sessionCount)
	}

	// Scoped complaint roles separate case review from confidential-contact access.
	t.Setenv("APP_ORIGIN", "https://id-x.test")
	createAdminSession := func(role, email string) (string, string) {
		t.Helper()
		var adminID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO admin_users (email, password_hash, role)
			VALUES ($1, $2, $3) RETURNING id::text
		`, email, strings.Repeat("x", 40), role).Scan(&adminID); err != nil {
			t.Fatalf("create %s administrator: %v", role, err)
		}
		sessionToken := "session-" + role
		csrfToken := "csrf-" + role
		sessionHash := sha256.Sum256([]byte(sessionToken))
		csrfHash := sha256.Sum256([]byte(csrfToken))
		if _, err := db.ExecContext(ctx, `
			INSERT INTO admin_sessions (admin_user_id, token_hash, csrf_token_hash, expires_at)
			VALUES ($1::uuid, $2, $3, now() + interval '1 hour')
		`, adminID, sessionHash[:], csrfHash[:]); err != nil {
			t.Fatalf("create %s admin session: %v", role, err)
		}
		return sessionToken, csrfToken
	}
	adminRequest := func(method, path string, body []byte, sessionToken, csrfToken string) *http.Request {
		request := httptest.NewRequest(method, path, bytes.NewReader(body))
		request.AddCookie(&http.Cookie{Name: "id_x_admin_session", Value: sessionToken})
		request.AddCookie(&http.Cookie{Name: "id_x_admin_csrf", Value: csrfToken})
		if method != http.MethodGet && method != http.MethodHead {
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Origin", "https://id-x.test")
			request.Header.Set("X-ID-X-CSRF-Token", csrfToken)
		}
		return request
	}
	caseSession, caseCSRF := createAdminSession("case_manager", "case.manager@example.test")
	privacySession, privacyCSRF := createAdminSession("privacy_officer", "privacy.officer@example.test")
	auditorSession, auditorCSRF := createAdminSession("auditor", "audit.officer@example.test")
	directorySession, directoryCSRF := createAdminSession("directory_manager", "directory.manager@example.test")
	platformSession, platformCSRF := createAdminSession("platform_admin", "platform.admin@example.test")
	adminAPI := adminauth.NewWithComplaintEncryptionKey(db, nil, testEncryptionKey)

	// Retention preview is platform-admin-only, append-only, and strictly dry-run.
	retentionDryRun := httptest.NewRecorder()
	adminAPI.ServeHTTP(retentionDryRun, adminRequest(http.MethodPost, "/api/v1/admin/retention/dry-run", nil, platformSession, platformCSRF))
	if retentionDryRun.Code != http.StatusOK {
		t.Fatalf("platform admin retention dry-run returned %d: %s", retentionDryRun.Code, retentionDryRun.Body.String())
	}
	var retentionPreview struct {
		Data struct {
			DeletionPerformed bool `json:"deletion_performed"`
			AutomaticDeletionEnabled bool `json:"automatic_deletion_enabled"`
			Categories []struct {
				PolicyStatus string `json:"policy_status"`
				CandidateCount int64 `json:"candidate_count"`
				PurgeableCount int64 `json:"purgeable_count"`
			} `json:"categories"`
		} `json:"data"`
	}
	if err := json.Unmarshal(retentionDryRun.Body.Bytes(), &retentionPreview); err != nil {
		t.Fatalf("decode retention preview: %v", err)
	}
	if retentionPreview.Data.DeletionPerformed || retentionPreview.Data.AutomaticDeletionEnabled || len(retentionPreview.Data.Categories) != 7 {
		t.Fatalf("retention preview must be dry-run only with seven categories: %+v", retentionPreview.Data)
	}
	for _, category := range retentionPreview.Data.Categories {
		if category.PolicyStatus != "no_approved_policy" || category.CandidateCount != 0 || category.PurgeableCount != 0 {
			t.Fatalf("empty retention policy registry must produce no candidates: %+v", category)
		}
	}
	caseManagerRetention := httptest.NewRecorder()
	adminAPI.ServeHTTP(caseManagerRetention, adminRequest(http.MethodPost, "/api/v1/admin/retention/dry-run", nil, caseSession, caseCSRF))
	if caseManagerRetention.Code != http.StatusForbidden {
		t.Fatalf("case manager must not access retention governance, got %d", caseManagerRetention.Code)
	}
	var retentionRunCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM complaint_retention_review_runs").Scan(&retentionRunCount); err != nil {
		t.Fatal(err)
	}
	if retentionRunCount != 1 {
		t.Fatalf("expected one append-only dry-run record, got %d", retentionRunCount)
	}
	if _, err := db.ExecContext(ctx, "UPDATE complaint_retention_review_runs SET mode = 'dry_run'"); err == nil {
		t.Fatal("retention review history must reject updates")
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM complaint_retention_review_runs"); err == nil {
		t.Fatal("retention review history must reject deletion")
	}

	// A synthetic approved policy is used only in this disposable test database.
	// Candidate previews exclude cases protected by active legal holds and still
	// report zero purgeable records because no deletion workflow exists.
	var platformAdminID string
	if err := db.QueryRowContext(ctx, "SELECT id::text FROM admin_users WHERE email = 'platform.admin@example.test'").Scan(&platformAdminID); err != nil {
		t.Fatal(err)
	}
	approvalHash := sha256.Sum256([]byte("synthetic-test-only-retention-approval"))
	if _, err := db.ExecContext(ctx, `
		INSERT INTO complaint_retention_policies
			(data_category, policy_version, retention_days, legal_basis_code, approval_reference_hash,
			 approved_by_admin_user_id, approved_at, effective_from, is_active)
		VALUES ('complaint_content', 1, 1, 'test_only', $1, $2::uuid,
		        now(), now() - interval '2 days', TRUE)
	`, approvalHash[:], platformAdminID); err != nil {
		t.Fatalf("insert synthetic test retention policy: %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE complaints SET created_at = now() - interval '10 days' WHERE case_reference_hash = $1", anonymousHash[:]); err != nil {
		t.Fatal(err)
	}
	var heldComplaintID string
	if err := db.QueryRowContext(ctx, "SELECT id::text FROM complaints WHERE case_reference_hash = $1", confidentialHash[:]).Scan(&heldComplaintID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO complaint_legal_holds (complaint_id, reason_code, placed_by_admin_user_id)
		VALUES ($1::uuid, 'active_investigation', $2::uuid)
	`, heldComplaintID, platformAdminID); err != nil {
		t.Fatalf("place synthetic active legal hold: %v", err)
	}
	secondRetentionDryRun := httptest.NewRecorder()
	adminAPI.ServeHTTP(secondRetentionDryRun, adminRequest(http.MethodPost, "/api/v1/admin/retention/dry-run", nil, platformSession, platformCSRF))
	if secondRetentionDryRun.Code != http.StatusOK {
		t.Fatalf("retention dry-run with an approved test policy returned %d: %s", secondRetentionDryRun.Code, secondRetentionDryRun.Body.String())
	}
	var heldPreview struct {
		Data struct {
			ActiveLegalHoldCount int64 `json:"active_legal_hold_count"`
			DeletionPerformed bool `json:"deletion_performed"`
			Categories []struct {
				Category string `json:"category"`
				CandidateCount int64 `json:"candidate_count"`
				PurgeableCount int64 `json:"purgeable_count"`
			} `json:"categories"`
		} `json:"data"`
	}
	if err := json.Unmarshal(secondRetentionDryRun.Body.Bytes(), &heldPreview); err != nil {
		t.Fatal(err)
	}
	var complaintCandidates int64 = -1
	for _, category := range heldPreview.Data.Categories {
		if category.Category == "complaint_content" {
			complaintCandidates = category.CandidateCount
			if category.PurgeableCount != 0 {
				t.Fatalf("dry-run must never mark records purgeable: %+v", category)
			}
		}
	}
	if complaintCandidates != 1 || heldPreview.Data.ActiveLegalHoldCount != 1 || heldPreview.Data.DeletionPerformed {
		t.Fatalf("dry-run must count only the unheld old complaint and never delete it: %+v", heldPreview.Data)
	}
	var retainedComplaintCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM complaints").Scan(&retainedComplaintCount); err != nil {
		t.Fatal(err)
	}
	if retainedComplaintCount < 2 {
		t.Fatalf("dry-run unexpectedly removed complaint records: %d", retainedComplaintCount)
	}

	// If the administrator audit sink fails, the review run itself must roll back.
	if _, err := db.ExecContext(ctx, `
		CREATE FUNCTION test_reject_retention_admin_audit() RETURNS trigger
		LANGUAGE plpgsql AS $function$
		BEGIN
			IF NEW.action = 'complaint.retention.dry_run' THEN
				RAISE EXCEPTION 'test retention audit sink unavailable';
			END IF;
			RETURN NEW;
		END;
		$function$
	`); err != nil { t.Fatal(err) }
	if _, err := db.ExecContext(ctx, `
		CREATE TRIGGER test_reject_retention_admin_audit
		BEFORE INSERT ON admin_audit_events
		FOR EACH ROW EXECUTE FUNCTION test_reject_retention_admin_audit()
	`); err != nil { t.Fatal(err) }
	failedRetentionRun := httptest.NewRecorder()
	adminAPI.ServeHTTP(failedRetentionRun, adminRequest(http.MethodPost, "/api/v1/admin/retention/dry-run", nil, platformSession, platformCSRF))
	if failedRetentionRun.Code != http.StatusInternalServerError {
		t.Fatalf("retention audit failure must fail closed, got %d: %s", failedRetentionRun.Code, failedRetentionRun.Body.String())
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER test_reject_retention_admin_audit ON admin_audit_events"); err != nil { t.Fatal(err) }
	if _, err := db.ExecContext(ctx, "DROP FUNCTION test_reject_retention_admin_audit()"); err != nil { t.Fatal(err) }
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM complaint_retention_review_runs").Scan(&retentionRunCount); err != nil { t.Fatal(err) }
	if retentionRunCount != 2 {
		t.Fatalf("failed audit must roll back retention run; expected two successful runs, got %d", retentionRunCount)
	}

	queueResponse := httptest.NewRecorder()
	adminAPI.ServeHTTP(queueResponse, adminRequest(http.MethodGet, "/api/v1/admin/complaints/review-queue", nil, caseSession, caseCSRF))
	if queueResponse.Code != http.StatusOK {
		t.Fatalf("case manager queue returned %d: %s", queueResponse.Code, queueResponse.Body.String())
	}
	if strings.Contains(queueResponse.Body.String(), anonymousReport["narrative"].(string)) || strings.Contains(queueResponse.Body.String(), "reporter@example.test") {
		t.Fatal("complaint queue must not disclose narrative or reporter contact")
	}
	directoryQueue := httptest.NewRecorder()
	adminAPI.ServeHTTP(directoryQueue, adminRequest(http.MethodGet, "/api/v1/admin/complaints/review-queue", nil, directorySession, directoryCSRF))
	if directoryQueue.Code != http.StatusForbidden {
		t.Fatalf("directory manager must not access complaint queue, got %d", directoryQueue.Code)
	}
	privacyQueue := httptest.NewRecorder()
	adminAPI.ServeHTTP(privacyQueue, adminRequest(http.MethodGet, "/api/v1/admin/complaints/review-queue", nil, privacySession, privacyCSRF))
	if privacyQueue.Code != http.StatusOK {
		t.Fatalf("privacy officer metadata queue returned %d: %s", privacyQueue.Code, privacyQueue.Body.String())
	}
	auditorQueue := httptest.NewRecorder()
	adminAPI.ServeHTTP(auditorQueue, adminRequest(http.MethodGet, "/api/v1/admin/complaints/review-queue", nil, auditorSession, auditorCSRF))
	if auditorQueue.Code != http.StatusOK {
		t.Fatalf("auditor metadata queue returned %d: %s", auditorQueue.Code, auditorQueue.Body.String())
	}

	var confidentialID string
	if err := db.QueryRowContext(ctx, "SELECT id::text FROM complaints WHERE case_reference_hash = $1", confidentialHash[:]).Scan(&confidentialID); err != nil {
		t.Fatal(err)
	}
	caseDetail := httptest.NewRecorder()
	adminAPI.ServeHTTP(caseDetail, adminRequest(http.MethodGet, "/api/v1/admin/complaints/"+confidentialID, nil, caseSession, caseCSRF))
	if caseDetail.Code != http.StatusOK {
		t.Fatalf("case manager detail returned %d: %s", caseDetail.Code, caseDetail.Body.String())
	}
	if !strings.Contains(caseDetail.Body.String(), confidentialReport["narrative"].(string)) ||
		!strings.Contains(caseDetail.Body.String(), confidentialReport["location_details"].(string)) ||
		!strings.Contains(caseDetail.Body.String(), confidentialReport["witness_details"].(string)) ||
		!strings.Contains(caseDetail.Body.String(), `"witness_consent_confirmed":true`) ||
		strings.Contains(caseDetail.Body.String(), "reporter@example.test") {
		t.Fatal("case detail must decrypt complaint content but never return confidential contact")
	}
	privacyDetail := httptest.NewRecorder()
	adminAPI.ServeHTTP(privacyDetail, adminRequest(http.MethodGet, "/api/v1/admin/complaints/"+confidentialID, nil, privacySession, privacyCSRF))
	if privacyDetail.Code != http.StatusForbidden {
		t.Fatalf("privacy officer must not access complaint narrative, got %d", privacyDetail.Code)
	}

	contactBody, _ := json.Marshal(map[string]string{"reason_code": "follow_up_requested"})
	caseContact := httptest.NewRecorder()
	adminAPI.ServeHTTP(caseContact, adminRequest(http.MethodPost, "/api/v1/admin/complaints/"+confidentialID+"/contact", contactBody, caseSession, caseCSRF))
	if caseContact.Code != http.StatusForbidden {
		t.Fatalf("case manager must not access reporter contact, got %d", caseContact.Code)
	}
	privacyContact := httptest.NewRecorder()
	adminAPI.ServeHTTP(privacyContact, adminRequest(http.MethodPost, "/api/v1/admin/complaints/"+confidentialID+"/contact", contactBody, privacySession, privacyCSRF))
	if privacyContact.Code != http.StatusOK || !strings.Contains(privacyContact.Body.String(), "reporter@example.test") || strings.Contains(privacyContact.Body.String(), confidentialReport["narrative"].(string)) {
		t.Fatalf("privacy officer contact access failed or exposed excess data: %d %s", privacyContact.Code, privacyContact.Body.String())
	}
	platformContact := httptest.NewRecorder()
	adminAPI.ServeHTTP(platformContact, adminRequest(http.MethodPost, "/api/v1/admin/complaints/"+confidentialID+"/contact", contactBody, platformSession, platformCSRF))
	if platformContact.Code != http.StatusOK {
		t.Fatalf("platform admin contact access returned %d: %s", platformContact.Code, platformContact.Body.String())
	}

	statusUpdateBody, _ := json.Marshal(map[string]string{"status": "under_review"})
	adminStatus := httptest.NewRecorder()
	adminAPI.ServeHTTP(adminStatus, adminRequest(http.MethodPost, "/api/v1/admin/complaints/"+anonymousID+"/status", statusUpdateBody, caseSession, caseCSRF))
	if adminStatus.Code != http.StatusOK {
		t.Fatalf("case manager status update returned %d: %s", adminStatus.Code, adminStatus.Body.String())
	}
	publicStatusAfterReview := httptest.NewRecorder()
	complaintAPI.ServeHTTP(publicStatusAfterReview, newJSONRequest(http.MethodPost, "/api/v1/complaints/status", statusLookupBody))
	if publicStatusAfterReview.Code != http.StatusOK || !strings.Contains(publicStatusAfterReview.Body.String(), "under_review") {
		t.Fatalf("public case status did not reflect review: %d %s", publicStatusAfterReview.Code, publicStatusAfterReview.Body.String())
	}

	auditResponse := httptest.NewRecorder()
	adminAPI.ServeHTTP(auditResponse, adminRequest(http.MethodGet, "/api/v1/admin/complaints/"+confidentialID+"/audit", nil, auditorSession, auditorCSRF))
	if auditResponse.Code != http.StatusOK || !strings.Contains(auditResponse.Body.String(), "contact_viewed") || !strings.Contains(auditResponse.Body.String(), "case_viewed") {
		t.Fatalf("auditor could not inspect complaint access history: %d %s", auditResponse.Code, auditResponse.Body.String())
	}
	auditorDetail := httptest.NewRecorder()
	adminAPI.ServeHTTP(auditorDetail, adminRequest(http.MethodGet, "/api/v1/admin/complaints/"+confidentialID, nil, auditorSession, auditorCSRF))
	if auditorDetail.Code != http.StatusForbidden {
		t.Fatalf("auditor must not read complaint content, got %d", auditorDetail.Code)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO admin_audit_events (action, resource_type, outcome)
		VALUES ('integration_test', 'test', 'success')
	`); err != nil {
		t.Fatalf("insert audit event: %v", err)
	}
	var eventID int64
	if err := db.QueryRowContext(ctx, "SELECT id FROM admin_audit_events WHERE action = 'integration_test'").Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE admin_audit_events SET action = 'tampered' WHERE id = $1", eventID); err == nil {
		t.Fatal("expected audit event update to be rejected")
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM admin_audit_events WHERE id = $1", eventID); err == nil {
		t.Fatal("expected audit event deletion to be rejected")
	}

	// A failed complaint decryption must be durably audited before the handler
	// returns. If the audit write itself fails, no complaint content is returned.
	var originalNarrativeCiphertext []byte
	if err := db.QueryRowContext(ctx, "SELECT narrative_ciphertext FROM complaints WHERE id = $1::uuid", confidentialID).Scan(&originalNarrativeCiphertext); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE complaints SET narrative_ciphertext = $2 WHERE id = $1::uuid", confidentialID, []byte("corrupt-ciphertext")); err != nil {
		t.Fatal(err)
	}
	decryptionFailure := httptest.NewRecorder()
	adminAPI.ServeHTTP(decryptionFailure, adminRequest(http.MethodGet, "/api/v1/admin/complaints/"+confidentialID, nil, caseSession, caseCSRF))
	if decryptionFailure.Code != http.StatusInternalServerError || strings.Contains(decryptionFailure.Body.String(), confidentialReport["narrative"].(string)) {
		t.Fatalf("corrupt complaint must fail without exposing content: %d %s", decryptionFailure.Code, decryptionFailure.Body.String())
	}
	var failureAuditCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM complaint_audit_events WHERE complaint_id = $1::uuid AND action = 'case_decryption_failed' AND outcome = 'failure'", confidentialID).Scan(&failureAuditCount); err != nil {
		t.Fatal(err)
	}
	if failureAuditCount != 1 {
		t.Fatalf("expected one durable complaint decryption failure audit, got %d", failureAuditCount)
	}
	if _, err := db.ExecContext(ctx, "UPDATE complaints SET narrative_ciphertext = $2 WHERE id = $1::uuid", confidentialID, originalNarrativeCiphertext); err != nil {
		t.Fatal(err)
	}

	// Force the complaint audit insert to fail. The detail handler must still
	// fail closed and must not return decrypted complaint data.
	if _, err := db.ExecContext(ctx, `
		CREATE FUNCTION test_reject_case_decryption_audit() RETURNS trigger
		LANGUAGE plpgsql AS $function$
		BEGIN
			IF NEW.action = 'case_decryption_failed' THEN
				RAISE EXCEPTION 'test audit sink unavailable';
			END IF;
			RETURN NEW;
		END;
		$function$
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		CREATE TRIGGER test_reject_case_decryption_audit
		BEFORE INSERT ON complaint_audit_events
		FOR EACH ROW EXECUTE FUNCTION test_reject_case_decryption_audit()
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE complaints SET narrative_ciphertext = $2 WHERE id = $1::uuid", confidentialID, []byte("corrupt-ciphertext")); err != nil {
		t.Fatal(err)
	}
	auditSinkFailure := httptest.NewRecorder()
	adminAPI.ServeHTTP(auditSinkFailure, adminRequest(http.MethodGet, "/api/v1/admin/complaints/"+confidentialID, nil, caseSession, caseCSRF))
	if auditSinkFailure.Code != http.StatusInternalServerError || strings.Contains(auditSinkFailure.Body.String(), confidentialReport["narrative"].(string)) {
		t.Fatalf("audit sink failure must fail closed without exposing content: %d %s", auditSinkFailure.Code, auditSinkFailure.Body.String())
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER test_reject_case_decryption_audit ON complaint_audit_events"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DROP FUNCTION test_reject_case_decryption_audit()"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE complaints SET narrative_ciphertext = $2 WHERE id = $1::uuid", confidentialID, originalNarrativeCiphertext); err != nil {
		t.Fatal(err)
	}

	// Startup must accept every live manifest version and reject a missing key.
	_, keyringQuarantineRaw, keyringCleanRaw := newIntegrationEvidenceProcessor(t, integrationEvidenceScanner{clean:true})
	keyOne := []byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	keyTwo := []byte("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	oldKey := []byte("0123456789abcdef0123456789ABCDEF")
	newKey := []byte("FEDCBA9876543210fedcba9876543210")
	keyring := map[uint32][]byte{1:keyOne, 2:keyTwo, 3:oldKey, 4:newKey}
	quarantineStore, err := evidence.NewEncryptedStoreWithKeyring(keyringQuarantineRaw, keyring, 4)
	if err != nil { t.Fatal(err) }
	cleanStore, err := evidence.NewEncryptedStoreWithKeyring(keyringCleanRaw, keyring, 4)
	if err != nil { t.Fatal(err) }
	keyringProcessor := &evidence.Processor{Quarantine:quarantineStore, Clean:cleanStore, Scanner:integrationEvidenceScanner{clean:true}}
	if err := evidence.ValidateManifestKeyVersions(ctx, db, keyringProcessor); err != nil {
		t.Fatalf("keyring should cover all existing evidence manifests: %v", err)
	}
	verifiedResult, err := keyringProcessor.Ingest(ctx, bytes.NewReader([]byte("%PDF-1.7\\nrestore verification fixture")))
	if err != nil || verifiedResult.Status != evidence.ScanClean {
		t.Fatalf("create clean object for restore verification: status=%s err=%v", verifiedResult.Status, err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO complaint_evidence_objects
			(id, complaint_id, storage_object_key, sha256_digest, media_type, byte_size, scan_status, encryption_key_version)
		VALUES ('00000000-0000-4000-8000-000000000998', $1::uuid, $2, $3, $4, $5, 'pending', 4)
	`, confidentialID, verifiedResult.ObjectKey, verifiedResult.Info.SHA256[:], verifiedResult.Info.MediaType, verifiedResult.Info.Size); err != nil {
		t.Fatalf("insert restore-verification fixture manifest: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE complaint_evidence_objects
		SET scan_status = 'clean', scanned_at = now()
		WHERE id = '00000000-0000-4000-8000-000000000998'
	`); err != nil {
		t.Fatalf("mark restore-verification fixture clean: %v", err)
	}
	unknownDigest := sha256.Sum256([]byte("synthetic manifest without object bytes"))
	if _, err := db.ExecContext(ctx, `
		INSERT INTO complaint_evidence_objects
			(id, complaint_id, storage_object_key, sha256_digest, media_type, byte_size, scan_status, encryption_key_version)
		VALUES ('00000000-0000-4000-8000-000000000999', $1::uuid, 'missing-key-version-object-0009',
		        $2, 'application/pdf', 10, 'pending', 9)
	`, confidentialID, unknownDigest[:]); err != nil {
		t.Fatalf("insert synthetic unsupported key-version manifest: %v", err)
	}
	verificationSummary, err := evidence.VerifyManifestObjects(ctx, db, quarantineStore, cleanStore)
	if err != nil { t.Fatalf("verify restored evidence manifests: %v", err) }
	if verificationSummary.Verified < 1 || verificationSummary.MissingKey < 1 {
		t.Fatalf("restore verifier should verify the valid object and report the unsupported key version: %+v", verificationSummary)
	}
	if err := evidence.ValidateManifestKeyVersions(ctx, db, keyringProcessor); err == nil {
		t.Fatal("API startup must fail when a live evidence manifest references a missing key version")
	}
}


type integrationEvidenceScanner struct {
	clean bool
	err error
}

func (s integrationEvidenceScanner) Scan(_ context.Context, source io.Reader) (bool, error) {
	if _, err := io.Copy(io.Discard, source); err != nil {
		return false, err
	}
	if s.err != nil {
		return false, s.err
	}
	return s.clean, nil
}

func newIntegrationEvidenceProcessor(t *testing.T, scanner evidence.Scanner) (*evidence.Processor, *evidence.FileStore, *evidence.FileStore) {
	t.Helper()
	root := t.TempDir()
	quarantineRaw, err := evidence.NewFileStore(filepath.Join(root, "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanRaw, err := evidence.NewFileStore(filepath.Join(root, "clean"))
	if err != nil { t.Fatal(err) }
	key := []byte("0123456789abcdef0123456789ABCDEF")
	quarantine, err := evidence.NewEncryptedStore(quarantineRaw, key, 3)
	if err != nil { t.Fatal(err) }
	clean, err := evidence.NewEncryptedStore(cleanRaw, key, 3)
	if err != nil { t.Fatal(err) }
	return &evidence.Processor{Quarantine: quarantine, Clean: clean, Scanner: scanner}, quarantineRaw, cleanRaw
}
