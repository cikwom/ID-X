package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	handler := New(nil, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d", http.StatusOK, recorder.Code)
	}
	if recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security header was not set")
	}
}

func TestOfficerSearchRejectsLongNameQuery(t *testing.T) {
	handler := New(nil, nil)
	recorder := httptest.NewRecorder()
	query := strings.Repeat("a", 101)
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/officers?q="+query, nil))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected %d for an overlong search, got %d", http.StatusBadRequest, recorder.Code)
	}
}

func TestComplaintIntakeIsDisabledByDefault(t *testing.T) {
	handler := New(nil, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/complaints", strings.NewReader("{}")))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected complaint intake to be disabled by default, got %d", recorder.Code)
	}
}


func TestEvidenceUploadIsUnavailableWithoutConfiguredStorage(t *testing.T) {
	handler := NewWithSecuritySettings(nil, nil, []byte("01234567890123456789012345678901"), nil, true)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/complaints/evidence", strings.NewReader("not-multipart"))
	request.Header.Set("Content-Type", "multipart/form-data")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("evidence upload must fail closed without a configured processor, got %d", recorder.Code)
	}
}
