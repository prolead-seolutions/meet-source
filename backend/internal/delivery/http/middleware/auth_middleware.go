package middleware

import (
	"context"
	"net/http"
	"strings"

	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/usecase"
)

type contextKey string

const (
	ContextKeyAPIKey  contextKey = "api_key"
	ContextKeyProject contextKey = "project_id"
)

type AuthMiddleware struct {
	keyUsecase usecase.APIKeyUsecase
}

func NewAuthMiddleware(keyUsecase usecase.APIKeyUsecase) *AuthMiddleware {
	return &AuthMiddleware{keyUsecase: keyUsecase}
}

// RequireAPIKey enforces a valid API key header
func (m *AuthMiddleware) RequireAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawKey := extractKey(r)
		if rawKey == "" {
			http.Error(w, `{"error":"missing api key (provide X-API-Key or Authorization header)"}`, http.StatusUnauthorized)
			return
		}

		apiKey, err := m.keyUsecase.ValidateKey(r.Context(), rawKey)
		if err != nil {
			http.Error(w, `{"error":"invalid or revoked api key"}`, http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), ContextKeyAPIKey, apiKey)
		ctx = context.WithValue(ctx, ContextKeyProject, apiKey.ProjectID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// OptionalAPIKey extracts key if present without blocking
func (m *AuthMiddleware) OptionalAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawKey := extractKey(r)
		if rawKey != "" {
			if apiKey, err := m.keyUsecase.ValidateKey(r.Context(), rawKey); err == nil {
				ctx := context.WithValue(r.Context(), ContextKeyAPIKey, apiKey)
				ctx = context.WithValue(ctx, ContextKeyProject, apiKey.ProjectID)
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	}
}

func extractKey(r *http.Request) string {
	if key := r.Header.Get("X-API-Key"); key != "" {
		return key
	}
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}
	return ""
}

func GetAuthenticatedKey(ctx context.Context) (*entity.APIKey, bool) {
	key, ok := ctx.Value(ContextKeyAPIKey).(*entity.APIKey)
	return key, ok
}
