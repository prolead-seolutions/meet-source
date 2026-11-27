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
	ContextKeyAPIKey   contextKey = "api_key"
	ContextKeyProject  contextKey = "project_id"
	ContextKeyUserID   contextKey = "user_id"
	ContextKeyUserRole contextKey = "user_role"
)

type AuthMiddleware struct {
	keyUsecase  usecase.APIKeyUsecase
	authUsecase usecase.AuthUsecase
}

func NewAuthMiddleware(keyUsecase usecase.APIKeyUsecase, authUsecase ...usecase.AuthUsecase) *AuthMiddleware {
	var auc usecase.AuthUsecase
	if len(authUsecase) > 0 {
		auc = authUsecase[0]
	}
	return &AuthMiddleware{keyUsecase: keyUsecase, authUsecase: auc}
}

// RequireAPIKey enforces either a valid API key or a valid logged-in user session token.
func (m *AuthMiddleware) RequireAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if rawKey := extractKey(r); rawKey != "" {
			apiKey, err := m.keyUsecase.ValidateKey(r.Context(), rawKey)
			if err != nil {
				http.Error(w, `{"error":"invalid or revoked api key"}`, http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), ContextKeyAPIKey, apiKey)
			ctx = context.WithValue(ctx, ContextKeyProject, apiKey.ProjectID)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		if sessionToken := extractBearerToken(r); sessionToken != "" && m.authUsecase != nil {
			claims, err := m.authUsecase.ValidateSessionToken(r.Context(), sessionToken)
			if err != nil {
				http.Error(w, `{"error":"invalid or expired session token"}`, http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), ContextKeyUserID, claims.UserID)
			ctx = context.WithValue(ctx, ContextKeyUserRole, claims.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		http.Error(w, `{"error":"authentication required (provide X-API-Key or Bearer token)"}`, http.StatusUnauthorized)
	}
}

// RequireUserSession enforces a logged-in user session token (for /auth/me).
func (m *AuthMiddleware) RequireUserSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionToken := extractBearerToken(r)
		if sessionToken == "" || m.authUsecase == nil {
			http.Error(w, `{"error":"missing session token"}`, http.StatusUnauthorized)
			return
		}
		claims, err := m.authUsecase.ValidateSessionToken(r.Context(), sessionToken)
		if err != nil {
			http.Error(w, `{"error":"invalid or expired session token"}`, http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), ContextKeyUserID, claims.UserID)
		ctx = context.WithValue(ctx, ContextKeyUserRole, claims.Role)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// OptionalAPIKey extracts API key if present without blocking.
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
	if key := r.Header.Get("X-ProLead-Key"); key != "" {
		return key
	}
	if key := r.Header.Get("X-ProLead-API-Key"); key != "" {
		return key
	}
	if key := r.Header.Get("X-API-Key"); key != "" {
		return key
	}
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer plk_") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}
	return ""
}

func extractBearerToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	}
	return ""
}

func GetAuthenticatedKey(ctx context.Context) (*entity.APIKey, bool) {
	key, ok := ctx.Value(ContextKeyAPIKey).(*entity.APIKey)
	return key, ok
}

func GetAuthenticatedProjectID(ctx context.Context) string {
	if pid, ok := ctx.Value(ContextKeyProject).(string); ok {
		return pid
	}
	return ""
}

func GetAuthenticatedUserID(ctx context.Context) string {
	if uid, ok := ctx.Value(ContextKeyUserID).(string); ok {
		return uid
	}
	return ""
}

func GetAuthenticatedUserRole(ctx context.Context) string {
	if role, ok := ctx.Value(ContextKeyUserRole).(string); ok {
		return role
	}
	return ""
}
