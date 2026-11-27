package middleware

import (
	"net/http"
	"os"
	"strings"
)

// OriginPolicy validates HTTP/WebSocket Origin headers against PROLEAD_ALLOWED_ORIGIN.
type OriginPolicy struct {
	hasWildcard    bool
	allowedOrigins map[string]bool
}

// NewOriginPolicyFromEnv builds an OriginPolicy from PROLEAD_ALLOWED_ORIGIN (defaults to "*").
func NewOriginPolicyFromEnv() *OriginPolicy {
	allowedOriginEnv := os.Getenv("PROLEAD_ALLOWED_ORIGIN")
	if allowedOriginEnv == "" {
		allowedOriginEnv = "*"
	}

	origins := strings.Split(allowedOriginEnv, ",")
	allowedOrigins := make(map[string]bool, len(origins))
	hasWildcard := false
	for _, o := range origins {
		trimmed := strings.TrimSpace(o)
		if trimmed == "*" {
			hasWildcard = true
		} else if trimmed != "" {
			allowedOrigins[trimmed] = true
		}
	}

	return &OriginPolicy{
		hasWildcard:    hasWildcard,
		allowedOrigins: allowedOrigins,
	}
}

// IsAllowed returns true if the given Origin header is permitted.
// Empty origins (e.g., same-origin or non-browser CLI clients) are allowed.
func (p *OriginPolicy) IsAllowed(origin string) bool {
	if p.hasWildcard || origin == "" {
		return true
	}
	return p.allowedOrigins[origin]
}

// EnableCORS handles Cross-Origin Resource Sharing using PROLEAD_ALLOWED_ORIGIN.
func EnableCORS(next http.Handler) http.Handler {
	policy := NewOriginPolicyFromEnv()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if policy.hasWildcard {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else if origin != "" && policy.allowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-ProLead-Key, X-ProLead-API-Key, X-API-Key, X-Requested-With, traceparent, X-Correlation-ID, X-Trace-ID")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length, X-ProLead-Key, X-ProLead-API-Key, X-API-Key, traceparent, X-Correlation-ID, X-Trace-ID")

		// Echo W3C distributed traceparent & correlation IDs for unified cross-service observability
		if tp := r.Header.Get("traceparent"); tp != "" {
			w.Header().Set("traceparent", tp)
		}
		if cid := r.Header.Get("X-Correlation-ID"); cid != "" {
			w.Header().Set("X-Correlation-ID", cid)
			w.Header().Set("X-Trace-ID", cid)
		}

		if r.Method == http.MethodOptions {
			if !policy.hasWildcard && origin != "" && !policy.allowedOrigins[origin] {
				http.Error(w, `{"error":"origin not allowed"}`, http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
