package adminauth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAgencyCodeValidation(t *testing.T) {
	for _, code := range []string{"NPF", "FRSC", "STATE_VIO", "NCS_2"} {
		if !agencyCodeRE.MatchString(code) { t.Errorf("expected %q to be accepted", code) }
	}
	for _, code := range []string{"", "npf", "N-P-F", "A", "TOO_LONG_CODE_THAT_EXCEEDS_LIMIT_123"} {
		if agencyCodeRE.MatchString(code) { t.Errorf("expected %q to be rejected", code) }
	}
}

func TestReadDirectoryInputRejectsMalformedAndTrailingJSON(t *testing.T) {
	for _, body := range []string{ `{"name":`, `{"name":"NPF"} {"extra":"value"}`, `null` } {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		if _, ok := readDirectoryInput(recorder, request); ok {
			t.Errorf("expected invalid body %q to be rejected", body)
		}
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for %q, got %d", body, recorder.Code)
		}
	}
}

func TestReadDirectoryInputAcceptsObject(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"source_type":"official_website","title":"Official source"}`))
	input, ok := readDirectoryInput(recorder, request)
	if !ok || input["title"] != "Official source" {
		t.Fatalf("expected valid source input, got %#v (ok=%v)", input, ok)
	}
}

func TestProtectedDirectoryRouteRequiresAuthentication(t *testing.T) {
	handler := New(nil, nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/admin/agencies/review-queue", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthenticated request to be rejected, got %d", recorder.Code)
	}
}
