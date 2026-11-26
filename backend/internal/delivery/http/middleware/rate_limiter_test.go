package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"prolead-meet/backend/internal/delivery/http/middleware"
)

func TestIPRateLimiter(t *testing.T) {
	// 5 requests per second, burst of 2
	limiter := middleware.NewIPRateLimiter(5, 2)

	handler := limiter.RateLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	// First 2 requests within burst should succeed
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.RemoteAddr = "198.51.100.1:1234"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("request %d expected status 200, got %d", i+1, rec.Code)
		}
	}

	// Immediate 3rd request should exceed burst and get 429 Too Many Requests
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "198.51.100.1:1234"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected status 429 Too Many Requests, got %d", rec.Code)
	}

	// A different IP should have its own separate bucket and succeed
	diffReq := httptest.NewRequest(http.MethodGet, "/test", nil)
	diffReq.RemoteAddr = "198.51.100.2:1234"
	diffRec := httptest.NewRecorder()

	handler.ServeHTTP(diffRec, diffReq)
	if diffRec.Code != http.StatusOK {
		t.Errorf("different IP expected status 200, got %d", diffRec.Code)
	}
}

