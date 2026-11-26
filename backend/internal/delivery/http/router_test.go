package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"prolead-meet/backend/internal/delivery/http/handler"
	"prolead-meet/backend/internal/delivery/ws"
	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/usecase"
)

type stubAPIKeyUsecase struct{}

func (s *stubAPIKeyUsecase) GenerateKey(ctx context.Context, projectID, name, role string) (string, *entity.APIKey, error) {
	return "", nil, nil
}
func (s *stubAPIKeyUsecase) ValidateKey(ctx context.Context, rawKey string) (*entity.APIKey, error) {
	if rawKey == "plk_live_valid_admin" {
		return &entity.APIKey{ID: "k1", ProjectID: "p1", Role: "admin", IsActive: true}, nil
	}
	return nil, errors.New("invalid key")
}
func (s *stubAPIKeyUsecase) ListKeys(ctx context.Context, projectID string) ([]entity.APIKey, error) {
	return nil, nil
}
func (s *stubAPIKeyUsecase) GetKeyByID(ctx context.Context, id string) (*entity.APIKey, error) {
	return nil, errors.New("not found")
}
func (s *stubAPIKeyUsecase) RevokeKey(ctx context.Context, id string) error {
	return nil
}

func TestRouterRequiresAPIKeyOnProtectedRoutes(t *testing.T) {
	roomHandler := handler.NewRoomHandler(nil)
	router := NewRouter(
		handler.NewProjectHandler(nil),
		handler.NewAPIKeyHandler(&stubAPIKeyUsecase{}),
		handler.NewTokenHandler(usecase.NewTokenUsecase()),
		roomHandler,
		handler.NewICEHandler(usecase.NewICEUsecase()),
		handler.NewAIHandler(),
		&ws.Hub{},
		&stubAPIKeyUsecase{},
		handler.NewAuthHandler(nil),
	)
	h := router.SetupRoutes()

	protected := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/projects"},
		{http.MethodPost, "/api/v1/projects"},
		{http.MethodGet, "/api/v1/projects/p1"},
		{http.MethodGet, "/api/v1/projects/p1/keys"},
		{http.MethodPost, "/api/v1/projects/p1/keys"},
		{http.MethodPost, "/api/v1/projects/p1/tokens"},
		{http.MethodPost, "/api/v1/projects/p1/webhooks/test"},
		{http.MethodDelete, "/api/v1/keys/k1"},
		{http.MethodGet, "/api/v1/rooms"},
		{http.MethodPost, "/api/v1/rooms"},
		{http.MethodPost, "/api/v1/rooms/abc/close"},
		{http.MethodPost, "/api/v1/meetings/summary"},
		{http.MethodGet, "/api/v1/auth/me"},
	}

	for _, tc := range protected {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without API key: got %d, want 401", tc.method, tc.path, rec.Code)
		}
	}

	// Public endpoints remain accessible
	for _, path := range []string{"/health", "/api/v1/ice-servers"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: got %d, want 200", path, rec.Code)
		}
	}

	// Auth endpoints enforce strict rate limiting (burst 5)
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "198.51.100.10:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i == 5 && rec.Code != http.StatusTooManyRequests {
			t.Errorf("expected 429 on 6th login attempt, got %d", rec.Code)
		}
	}
}
