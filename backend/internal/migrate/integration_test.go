package migrate

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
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
	if migrationCount != 2 {
		t.Fatalf("expected two applied migrations, got %d", migrationCount)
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
