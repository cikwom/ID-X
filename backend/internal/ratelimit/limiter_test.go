package ratelimit

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type memoryEntry struct {
	window time.Time
	count  int
}

type memoryStore struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
}

func (s *memoryStore) Increment(_ context.Context, hash []byte, window, _ time.Time, capCount int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[string]memoryEntry)
	}
	key := string(hash)
	entry := s.entries[key]
	if !entry.window.Equal(window) {
		entry = memoryEntry{window: window, count: 1}
	} else if entry.count < capCount {
		entry.count++
	}
	s.entries[key] = entry
	return entry.count, nil
}

func (s *memoryStore) Prune(context.Context, time.Time) error { return nil }

func TestInstancesShareCountersAndScopesAreSeparated(t *testing.T) {
	store := &memoryStore{}
	key := make([]byte, 32)
	first, err := NewWithStore(store, key)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewWithStore(store, key)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		allowed, _, err := first.Allow(ctx, "complaint-submit", "192.0.2.10:1000", 2, time.Minute)
		if err != nil || !allowed {
			t.Fatalf("first request %d: allowed=%t err=%v", i+1, allowed, err)
		}
	}
	allowed, _, err := second.Allow(ctx, "complaint-submit", "192.0.2.10:2000", 2, time.Minute)
	if err != nil || allowed {
		t.Fatalf("second instance must observe shared limit: allowed=%t err=%v", allowed, err)
	}
	allowed, _, err = second.Allow(ctx, "case-status", "192.0.2.10:2000", 2, time.Minute)
	if err != nil || !allowed {
		t.Fatalf("separate endpoint scope should have its own bucket: allowed=%t err=%v", allowed, err)
	}
}

func TestIPv6AddressesAreGroupedByNetworkPrefix(t *testing.T) {
	store := &memoryStore{}
	key := make([]byte, 32)
	limiter, err := NewWithStore(store, key)
	if err != nil {
		t.Fatal(err)
	}
	for _, remote := range []string{"2001:db8:abcd:12::1:443", "[2001:db8:abcd:12::2]:8443"} {
		allowed, _, err := limiter.Allow(context.Background(), "status", remote, 1, time.Minute)
		if err != nil || !allowed {
			t.Fatalf("first IPv6 network request should pass: allowed=%t err=%v", allowed, err)
		}
		break
	}
	allowed, _, err := limiter.Allow(context.Background(), "status", "[2001:db8:abcd:12::2]:8443", 1, time.Minute)
	if err != nil || allowed {
		t.Fatalf("same IPv6 /64 should share a bucket: allowed=%t err=%v", allowed, err)
	}
}

func TestInvalidPeerAddressFailsClosed(t *testing.T) {
	limiter, err := NewWithStore(&memoryStore{}, make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := limiter.Allow(context.Background(), "status", "not-an-ip", 1, time.Minute); err == nil {
		t.Fatal("expected invalid peer address to fail closed")
	}
}

func TestNewWithStoreRequiresDedicatedKey(t *testing.T) {
	if _, err := NewWithStore(&memoryStore{}, []byte("too short")); err == nil {
		t.Fatal("expected short HMAC key to be rejected")
	}
}

// This test uses a temporary PostgreSQL table so two independently constructed
// limiters exercise the same atomic SQL counter without touching project data.
func TestPostgresCountersAreSharedAcrossInstances(t *testing.T) {
	databaseURL := os.Getenv("ID_X_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set ID_X_TEST_DATABASE_URL to run PostgreSQL rate-limit integration test")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		CREATE TEMP TABLE complaint_rate_limit_buckets (
			bucket_hash BYTEA PRIMARY KEY,
			window_started_at TIMESTAMPTZ NOT NULL,
			request_count INTEGER NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL
		)
	`); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(context.Background(), "DROP TABLE IF EXISTS complaint_rate_limit_buckets")

	key := make([]byte, 32)
	first, err := NewPostgres(db, key)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewPostgres(db, key)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		allowed, _, err := first.Allow(ctx, "submit", "198.51.100.5:1111", 2, time.Minute)
		if err != nil || !allowed {
			t.Fatalf("request %d: allowed=%t err=%v", i+1, allowed, err)
		}
	}
	allowed, _, err := second.Allow(ctx, "submit", "198.51.100.5:2222", 2, time.Minute)
	if err != nil || allowed {
		t.Fatalf("second limiter must share PostgreSQL counter: allowed=%t err=%v", allowed, err)
	}
	var stored int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM complaint_rate_limit_buckets").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 1 {
		t.Fatalf("expected one pseudonymous counter row, got %d", stored)
	}
}
