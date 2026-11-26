package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/usecase"
)

type RoomHandler struct {
	roomUsecase  usecase.RoomUsecase
	OnRoomClosed func(code string) // Gap #8: notify hub and SFU to disconnect live peers
}

func NewRoomHandler(roomUsecase usecase.RoomUsecase) *RoomHandler {
	return &RoomHandler{roomUsecase: roomUsecase}
}

type createRoomReq struct {
	ProjectID  string `json:"project_id"`
	Title      string `json:"title"`
	CustomCode string `json:"custom_code"`
}

func (h *RoomHandler) Create(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req createRoomReq
	_ = json.NewDecoder(r.Body).Decode(&req)

	// Fix #1: Prevent BOLA/IDOR — ensure room belongs to caller's project
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	if req.ProjectID == "" {
		req.ProjectID = authPID
	} else if authPID != "" && req.ProjectID != authPID {
		key, ok := middleware.GetAuthenticatedKey(r.Context())
		if !ok || key.Role != "admin" {
			http.Error(w, `{"error":"unauthorized: cannot create room under foreign project"}`, http.StatusForbidden)
			return
		}
	}

	room, err := h.roomUsecase.CreateRoom(r.Context(), req.ProjectID, req.Title, req.CustomCode)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(room)
}

func (h *RoomHandler) GetByCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"room code required"}`, http.StatusBadRequest)
		return
	}
	code := parts[3]

	room, err := h.roomUsecase.GetRoomByCode(r.Context(), code)
	if err != nil {
		http.Error(w, `{"error":"room not found or inactive"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(room)
}

func (h *RoomHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	projectID := r.URL.Query().Get("project_id")
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	if projectID == "" {
		projectID = authPID
	} else if authPID != "" && projectID != authPID {
		key, ok := middleware.GetAuthenticatedKey(r.Context())
		if !ok || key.Role != "admin" {
			http.Error(w, `{"error":"unauthorized to list foreign project rooms"}`, http.StatusForbidden)
			return
		}
	}

	rooms, err := h.roomUsecase.ListRooms(r.Context(), projectID)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rooms)
}

// Close handles room deactivation. Fix #14.
func (h *RoomHandler) Close(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"room code required"}`, http.StatusBadRequest)
		return
	}
	code := parts[3]

	// Verify room exists and belongs to caller
	room, err := h.roomUsecase.GetRoomByCode(r.Context(), code)
	if err != nil {
		http.Error(w, `{"error":"room not found"}`, http.StatusNotFound)
		return
	}

	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	if authPID != "" && room.ProjectID != authPID {
		key, ok := middleware.GetAuthenticatedKey(r.Context())
		if !ok || key.Role != "admin" {
			http.Error(w, `{"error":"unauthorized to close foreign room"}`, http.StatusForbidden)
			return
		}
	}

	if err := h.roomUsecase.CloseRoom(r.Context(), code); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	if h.OnRoomClosed != nil {
		h.OnRoomClosed(code)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "closed", "code": code})
}
