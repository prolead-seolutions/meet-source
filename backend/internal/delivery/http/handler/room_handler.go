package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/delivery/ws"
	"prolead-meet/backend/internal/infrastructure/webhook"
	"prolead-meet/backend/internal/usecase"
)

type RoomHandler struct {
	roomUsecase       usecase.RoomUsecase
	projectUsecase    usecase.ProjectUsecase
	webhookDispatcher webhook.Dispatcher
	OnRoomClosed      func(code string) // Gap #8: notify hub and SFU to disconnect live peers
	OnGetMetrics      func(code string) (*ws.RoomMetrics, error)
	OnRecordTelemetry func(code string, t ws.ClientTelemetry) (float64, string, error)
}

func NewRoomHandler(roomUsecase usecase.RoomUsecase) *RoomHandler {
	return &RoomHandler{roomUsecase: roomUsecase}
}

func (h *RoomHandler) SetProjectUsecase(pu usecase.ProjectUsecase) {
	h.projectUsecase = pu
}

func (h *RoomHandler) SetWebhookDispatcher(wd webhook.Dispatcher) {
	h.webhookDispatcher = wd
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

// GetMetrics handles GET /api/v1/rooms/{code}/metrics to return call duration and participant metrics.
func (h *RoomHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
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

	if h.OnGetMetrics == nil {
		http.Error(w, `{"error":"metrics engine not available"}`, http.StatusInternalServerError)
		return
	}

	metrics, err := h.OnGetMetrics(code)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(metrics)
}

// CreateBreakouts handles POST /api/v1/rooms/{code}/breakouts
func (h *RoomHandler) CreateBreakouts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"parent room code required"}`, http.StatusBadRequest)
		return
	}
	parentCode := parts[3]

	var req struct {
		Count int `json:"count"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Count <= 0 {
		req.Count = 2
	}

	breakouts, err := h.roomUsecase.CreateBreakoutRooms(r.Context(), parentCode, req.Count)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"parent_code": parentCode,
		"count":       len(breakouts),
		"breakouts":   breakouts,
	})
}

// to accept webm meeting recordings
// and trigger a signed recording.ready webhook event to subscribers.
// UploadRecording handles POST /api/v1/rooms/{code}/recordings
// and trigger a signed recording.ready webhook event to subscribers.
func (h *RoomHandler) UploadRecording(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"room code required"}`, http.StatusBadRequest)
		return
	}
	code := parts[3]

	// 50MB max recording payload limit
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)
	fileBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, `{"error":"failed to read recording upload payload"}`, http.StatusBadRequest)
		return
	}

	storageDir := os.Getenv("RECORDING_STORAGE_DIR")
	if storageDir == "" {
		storageDir = "/tmp/prolead-recordings"
	}
	_ = os.MkdirAll(storageDir, 0755)

	filename := "recording-" + code + "-" + time.Now().Format("20060102-150405") + ".webm"
	fullPath := filepath.Join(storageDir, filename)
	if err := os.WriteFile(fullPath, fileBytes, 0644); err != nil {
		http.Error(w, `{"error":"failed to persist recording"}`, http.StatusInternalServerError)
		return
	}

	publicBaseURL := os.Getenv("PUBLIC_URL")
	if publicBaseURL == "" {
		publicBaseURL = "http://localhost:8085"
	}
	recordingURL := strings.TrimRight(publicBaseURL, "/") + "/recordings/" + filename

	// Dispatch webhook recording.ready if project webhook URL configured
	if h.webhookDispatcher != nil && h.projectUsecase != nil {
		room, err := h.roomUsecase.GetRoomByCode(r.Context(), code)
		if err == nil && room != nil && room.ProjectID != "" {
			proj, err := h.projectUsecase.GetProject(r.Context(), room.ProjectID)
			if err == nil && proj != nil && proj.WebhookURL != "" {
				h.webhookDispatcher.Dispatch(proj.WebhookURL, "recording.ready", map[string]any{
					"room_code":     code,
					"recording_url": recordingURL,
					"size_bytes":    len(fileBytes),
					"created_at":    time.Now().UTC().Format(time.RFC3339),
				})
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":        "uploaded",
		"room_code":     code,
		"recording_url": recordingURL,
		"size_bytes":    len(fileBytes),
	})
}

// RecordTelemetry handles POST /api/v1/rooms/{code}/telemetry
func (h *RoomHandler) RecordTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"room code required"}`, http.StatusBadRequest)
		return
	}
	code := parts[3]

	var req ws.ClientTelemetry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid telemetry payload"}`, http.StatusBadRequest)
		return
	}

	if h.OnRecordTelemetry == nil {
		http.Error(w, `{"error":"telemetry engine not available"}`, http.StatusInternalServerError)
		return
	}

	mos, rating, err := h.OnRecordTelemetry(code, req)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "recorded",
		"room_code":      code,
		"mos_score":      mos,
		"quality_rating": rating,
	})
}
