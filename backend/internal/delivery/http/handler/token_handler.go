package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/usecase"
)

type TokenHandler struct {
	tokenUsecase usecase.TokenUsecase
}

func NewTokenHandler(tokenUsecase usecase.TokenUsecase) *TokenHandler {
	return &TokenHandler{tokenUsecase: tokenUsecase}
}

type generateTokenReq struct {
	RoomCode string `json:"room_code"`
	Name     string `json:"name"`
	Role     string `json:"role"` // "host", "speaker", "listener"
	TTLHours int    `json:"ttl_hours"`
}

type generateTokenResp struct {
	Token     string `json:"token"`
	ExpiresIn int64  `json:"expires_in_seconds"`
}

func (h *TokenHandler) Generate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// Path: /api/v1/projects/{project_id}/tokens
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"invalid project tokens path"}`, http.StatusBadRequest)
		return
	}
	projectID := parts[3]

	// BOLA check: caller must belong to this project
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	if authPID != "" && authPID != projectID {
		key, ok := middleware.GetAuthenticatedKey(r.Context())
		if !ok || key.Role != "admin" {
			http.Error(w, `{"error":"unauthorized: cannot generate tokens for foreign project"}`, http.StatusForbidden)
			return
		}
	}

	var req generateTokenReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON request"}`, http.StatusBadRequest)
		return
	}

	ttl := 2 * time.Hour
	if req.TTLHours > 0 {
		ttl = time.Duration(req.TTLHours) * time.Hour
	}

	token, err := h.tokenUsecase.GenerateToken(r.Context(), projectID, req.RoomCode, req.Name, req.Role, ttl)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(generateTokenResp{
		Token:     token,
		ExpiresIn: int64(ttl.Seconds()),
	})
}

