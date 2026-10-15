package handler

import (
	"encoding/json"
	"net/http"

	"prolead-meet/backend/internal/usecase"
)

type ICEHandler struct {
	iceUsecase usecase.ICEUsecase
}

func NewICEHandler(iceUsecase usecase.ICEUsecase) *ICEHandler {
	return &ICEHandler{iceUsecase: iceUsecase}
}

func (h *ICEHandler) GetServers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := r.URL.Query().Get("user_id")
	servers, err := h.iceUsecase.GetICEServers(userID)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ice_servers": servers,
	})
}
