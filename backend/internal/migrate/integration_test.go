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
	if migrationCount != 1 {
		t.Fatalf("expected one applied migration, got %d", migrationCount)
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
}
