package ratelimit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"
)

var ErrInvalidConfiguration = errors.New("rate limiter requires a 32-byte HMAC key and positive policy")

type Store interface {
	Increment(context.Context, []byte, time.Time, time.Time, int) (int, error)
	Prune(context.Context, time.Time) error
}

type Limiter struct {
	store Store
	key   []byte
	calls atomic.Uint64
}

type PostgresStore struct {
	db *sql.DB
}

func NewPostgres(db *sql.DB, key []byte) (*Limiter, error) {
	if db == nil {
		return nil, ErrInvalidConfiguration
	}
	return NewWithStore(PostgresStore{db: db}, key)
}

func NewWithStore(store Store, key []byte) (*Limiter, error) {
	if store == nil || len(key) != 32 {
		return nil, ErrInvalidConfiguration
	}
	return &Limiter{store: store, key: append([]byte(nil), key...)}, nil
}

// Allow uses the direct TCP peer only. Forwarded headers are deliberately ignored
// until an explicit trusted-proxy configuration is implemented and reviewed.
func (l *Limiter) Allow(ctx context.Context, scope, remoteAddr string, limit int, window time.Duration) (bool, time.Duration, error) {
	if l == nil || l.store == nil || len(l.key) != 32 || strings.TrimSpace(scope) == "" || limit < 1 || window <= 0 {
		return false, 0, ErrInvalidConfiguration
	}
	address, err := normaliseRemoteAddress(remoteAddr)
	if err != nil {
		return false, 0, err
	}

	now := time.Now().UTC()
	windowStart := now.Truncate(window)
	retryAfter := windowStart.Add(window).Sub(now)
	mac := hmac.New(sha256.New, l.key)
	_, _ = mac.Write([]byte(scope))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(address))
	bucketHash := mac.Sum(nil)

	count, err := l.store.Increment(ctx, bucketHash, windowStart, windowStart.Add(2*window), limit+1)
	if err != nil {
		return false, 0, err
	}
	// Opportunistic cleanup keeps abandoned fingerprints short-lived without
	// adding a cleanup query to every request.
	if l.calls.Add(1)%100 == 0 {
		if err := l.store.Prune(ctx, now); err != nil {
			return false, 0, err
		}
	}
	return count <= limit, retryAfter, nil
}

func normaliseRemoteAddress(remoteAddr string) (string, error) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return "", fmt.Errorf("invalid direct peer address")
	}
	address = address.Unmap()
	if address.Is6() {
		prefix := netip.PrefixFrom(address, 64).Masked()
		address = prefix.Addr()
	}
	return address.String(), nil
}

func (s PostgresStore) Increment(ctx context.Context, bucketHash []byte, windowStart, expiresAt time.Time, capCount int) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO complaint_rate_limit_buckets
			(bucket_hash, window_started_at, request_count, expires_at)
		VALUES ($1, $2, 1, $3)
		ON CONFLICT (bucket_hash) DO UPDATE
		SET request_count = CASE
		        WHEN complaint_rate_limit_buckets.window_started_at = EXCLUDED.window_started_at
		            THEN LEAST(complaint_rate_limit_buckets.request_count + 1, $4)
		        ELSE 1
		    END,
		    window_started_at = EXCLUDED.window_started_at,
		    expires_at = EXCLUDED.expires_at
		RETURNING request_count
	`, bucketHash, windowStart, expiresAt, capCount).Scan(&count)
	return count, err
}

func (s PostgresStore) Prune(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM complaint_rate_limit_buckets
		WHERE expires_at <= $1
	`, now)
	return err
}
