package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEnableCORS_AllowedAndDisallowedOrigins(t *testing.T) {
	t.Setenv("PROLEAD_ALLOWED_ORIGIN", "https://app.prolead.io,https://admin.prolead.io")

	handler := EnableCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Allowed origin
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	req.Header.Set("Origin", "https://app.prolead.io")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.prolead.io" {
		t.Fatalf("expected Access-Control-Allow-Origin https://app.prolead.io, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected Access-Control-Allow-Credentials true, got %q", got)
	}

	// Disallowed origin must not receive Access-Control-Allow-Origin
	reqBad := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	reqBad.Header.Set("Origin", "https://evil.example.com")
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)

	if got := recBad.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty Access-Control-Allow-Origin for disallowed origin, got %q", got)
	}

	// Disallowed preflight OPTIONS must return 403
	reqOpt := httptest.NewRequest(http.MethodOptions, "/api/v1/projects", nil)
	reqOpt.Header.Set("Origin", "https://evil.example.com")
	recOpt := httptest.NewRecorder()
	handler.ServeHTTP(recOpt, reqOpt)

	if recOpt.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed preflight, got %d", recOpt.Code)
	}
}
