package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cikwom/id-x/backend/internal/ratelimit"
)

type httpRateLimitStore struct{ count int }

func (s *httpRateLimitStore) Increment(_ context.Context, _ []byte, _ time.Time, _ time.Time, capCount int) (int, error) {
	if s.count < capCount {
		s.count++
	}
	return s.count, nil
}
func (s *httpRateLimitStore) Prune(context.Context, time.Time) error { return nil }

func TestComplaintRateLimitReturns429AndRetryAfter(t *testing.T) {
	limiter, err := ratelimit.NewWithStore(&httpRateLimitStore{}, make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{logger: nil, complaintLimiter: limiter}
	handler := server.rateLimitedComplaintHandler("submit", 1, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/api/v1/complaints", nil))
	if first.Code != http.StatusCreated {
		t.Fatalf("first request should pass, got %d", first.Code)
	}
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodPost, "/api/v1/complaints", nil))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second request should be limited, got %d", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("limited response must include Retry-After")
	}
}

func TestComplaintRateLimitFailsClosedWithoutLimiter(t *testing.T) {
	server := &Server{}
	handler := server.rateLimitedComplaintHandler("submit", 1, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler must not run without limiter")
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/complaints", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected fail-closed 503, got %d", response.Code)
	}
}
