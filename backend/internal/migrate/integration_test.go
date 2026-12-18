package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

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
	if migrationCount != 3 {
		t.Fatalf("expected three applied migrations, got %d", migrationCount)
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
}
