package adminui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminAssetsAreServedWithSecurityHeaders(t *testing.T) {
	handler := New()
	cases := []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/admin", "text/html; charset=utf-8", "Administrator dashboard"},
		{"/admin", "text/html; charset=utf-8", "Submit an officer record"},
		{"/admin", "text/html; charset=utf-8", "Confidential reporter contact"},
		{"/admin", "text/html; charset=utf-8", "Complaint cases"},
		{"/admin.css", "text/css; charset=utf-8", ".stats-grid"},
		{"/admin.css", "text/css; charset=utf-8", ".complaint-workspace"},
		{"/admin.js", "text/javascript; charset=utf-8", "/api/v1/admin/dashboard/summary"},
		{"/admin.js", "text/javascript; charset=utf-8", "/api/v1/admin/sources"},
		{"/admin.js", "text/javascript; charset=utf-8", "/api/v1/admin/complaints/review-queue"},
		{"/admin.js", "text/javascript; charset=utf-8", "privacy_officer"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", recorder.Code)
			}
			if got := recorder.Header().Get("Content-Type"); got != tc.contentType {
				t.Fatalf("expected content type %q, got %q", tc.contentType, got)
			}
			if !strings.Contains(recorder.Body.String(), tc.contains) {
				t.Fatalf("response did not contain %q", tc.contains)
			}
			if recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("admin assets must not be cached")
			}
			if !strings.Contains(recorder.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
				t.Fatal("expected restrictive content security policy")
			}
		})
	}
}

func TestAdminUIRejectsUnknownAssetPath(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin/unknown", nil)
	New().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recorder.Code)
	}
}
