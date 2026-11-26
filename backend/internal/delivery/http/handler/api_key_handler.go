package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/usecase"
)

type APIKeyHandler struct {
	keyUsecase usecase.APIKeyUsecase
}

func NewAPIKeyHandler(keyUsecase usecase.APIKeyUsecase) *APIKeyHandler {
	return &APIKeyHandler{keyUsecase: keyUsecase}
}

type generateKeyReq struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type generateKeyResp struct {
	RawKey string         `json:"raw_key"`
	APIKey *entity.APIKey `json:"api_key"`
}

func (h *APIKeyHandler) HandleProjectKeys(w http.ResponseWriter, r *http.Request) {
	// Path: /api/v1/projects/{project_id}/keys
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 5 {
		http.Error(w, `{"error":"invalid project keys path"}`, http.StatusBadRequest)
		return
	}
	projectID := parts[3]

	// Fix #1: BOLA authorization check — only project owners or master admins can view/generate keys
	callerKey, hasKey := middleware.GetAuthenticatedKey(r.Context())
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	if authPID != "" && authPID != projectID {
		if !hasKey || callerKey.Role != "admin" {
			http.Error(w, `{"error":"unauthorized: cannot access foreign project keys"}`, http.StatusForbidden)
			return
		}
	}

	switch r.Method {
	case http.MethodPost:
		// Only admin keys can generate new API keys
		if hasKey && callerKey.Role != "admin" {
			http.Error(w, `{"error":"forbidden: admin privileges required to generate API keys"}`, http.StatusForbidden)
			return
		}

		var req generateKeyReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		role := req.Role
		if role == "" {
			role = "admin"
		}

		rawKey, apiKey, err := h.keyUsecase.GenerateKey(r.Context(), projectID, req.Name, role)
		if err != nil {
			http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(generateKeyResp{
			RawKey: rawKey,
			APIKey: apiKey,
		})

	case http.MethodGet:
		keys, err := h.keyUsecase.ListKeys(r.Context(), projectID)
		if err != nil {
			http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keys)

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *APIKeyHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	// Path: /api/v1/keys/{key_id}
	if r.Method != http.MethodDelete {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"key id required"}`, http.StatusBadRequest)
		return
	}
	keyID := parts[3]

	callerKey, hasKey := middleware.GetAuthenticatedKey(r.Context())
	if hasKey && callerKey.Role != "admin" {
		http.Error(w, `{"error":"forbidden: admin privileges required to revoke keys"}`, http.StatusForbidden)
		return
	}

	// Gap #6: BOLA check — verify the target key belongs to caller's project
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	if authPID != "" {
		targetKey, err := h.keyUsecase.GetKeyByID(r.Context(), keyID)
		if err != nil {
			http.Error(w, `{"error":"key not found"}`, http.StatusNotFound)
			return
		}
		// Only allow if caller is in the same project or is a master admin (no project context)
		isMasterAdmin := hasKey && callerKey.Role == "admin" && callerKey.ProjectID == authPID
		if targetKey.ProjectID != authPID && !isMasterAdmin {
			http.Error(w, `{"error":"forbidden: cannot revoke keys from another project"}`, http.StatusForbidden)
			return
		}
	}

	if err := h.keyUsecase.RevokeKey(r.Context(), keyID); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "revoked"})
}
