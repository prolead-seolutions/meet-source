package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	httpDelivery "prolead-meet/backend/internal/delivery/http"
	"prolead-meet/backend/internal/delivery/http/handler"
	"prolead-meet/backend/internal/delivery/ws"
	gormpkg "prolead-meet/backend/internal/infrastructure/persistence/gorm"
	"prolead-meet/backend/internal/infrastructure/sfu"
	"prolead-meet/backend/internal/usecase"
)

func TestEndToEnd_RegisterProjectKeyRoomAndTokenFlow(t *testing.T) {
	db, err := gormpkg.NewDatabase(filepath.Join(t.TempDir(), "e2e.db"))
	if err != nil {
		t.Fatalf("NewDatabase failed: %v", err)
	}
	sfuEngine, err := sfu.NewSFU()
	if err != nil {
		t.Fatalf("NewSFU failed: %v", err)
	}

	userRepo := gormpkg.NewUserRepository(db.DB)
	projectRepo := gormpkg.NewProjectRepository(db.DB)
	keyRepo := gormpkg.NewAPIKeyRepository(db.DB)
	roomRepo := gormpkg.NewRoomRepository(db.DB)
	chatRepo := gormpkg.NewChatRepository(db.DB)

	authUC := usecase.NewAuthUsecase(userRepo)
	projUC := usecase.NewProjectUsecase(projectRepo)
	keyUC := usecase.NewAPIKeyUsecase(keyRepo, projectRepo)
	roomUC := usecase.NewRoomUsecase(roomRepo, projectRepo, nil)
	iceUC := usecase.NewICEUsecase()
	tokenUC := usecase.NewTokenUsecase()

	hub := ws.NewHub(roomUC, keyUC, projUC, tokenUC, sfuEngine, nil, chatRepo)
	router := httpDelivery.NewRouter(
		handler.NewProjectHandler(projUC),
		handler.NewAPIKeyHandler(keyUC),
		handler.NewTokenHandler(tokenUC),
		handler.NewRoomHandler(roomUC),
		handler.NewICEHandler(iceUC),
		handler.NewAIHandler(),
		hub,
		keyUC,
		handler.NewAuthHandler(authUC),
		authUC,
	)

	srv := httptest.NewServer(router.SetupRoutes())
	defer srv.Close()

	// 1. Register user
	regBody, _ := json.Marshal(map[string]string{
		"name":     "E2E Admin",
		"email":    "e2e@prolead.test",
		"password": "password123",
	})
	resp, err := http.Post(srv.URL+"/api/v1/auth/register", "application/json", bytes.NewReader(regBody))
	if err != nil {
		t.Fatalf("register request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d", resp.StatusCode)
	}
	var authResp struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&authResp)
	if authResp.Token == "" {
		t.Fatal("expected non-empty session token")
	}

	// 2. Create project using session token
	projBody, _ := json.Marshal(map[string]string{"name": "E2E Project", "organization": "QA"})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/projects", bytes.NewReader(projBody))
	req.Header.Set("Authorization", "Bearer "+authResp.Token)
	req.Header.Set("Content-Type", "application/json")
	projResp, err := http.DefaultClient.Do(req)
	if err != nil || projResp.StatusCode != http.StatusCreated {
		t.Fatalf("create project failed: err=%v status=%v", err, projResp)
	}
	var proj struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(projResp.Body).Decode(&proj)
	_ = projResp.Body.Close()

	// 3. Generate API key using session token
	keyBody, _ := json.Marshal(map[string]string{"name": "E2E Key", "role": "admin"})
	keyReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/projects/"+proj.ID+"/keys", bytes.NewReader(keyBody))
	keyReq.Header.Set("Authorization", "Bearer "+authResp.Token)
	keyResp, err := http.DefaultClient.Do(keyReq)
	if err != nil || keyResp.StatusCode != http.StatusCreated {
		t.Fatalf("generate key failed: err=%v status=%v", err, keyResp)
	}
	var keyOut struct {
		RawKey string `json:"raw_key"`
	}
	_ = json.NewDecoder(keyResp.Body).Decode(&keyOut)
	_ = keyResp.Body.Close()
	if keyOut.RawKey == "" {
		t.Fatal("expected non-empty API key")
	}

	// 4. Create room using X-API-Key
	roomBody, _ := json.Marshal(map[string]string{"project_id": proj.ID, "title": "E2E Standup"})
	roomReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/rooms", bytes.NewReader(roomBody))
	roomReq.Header.Set("X-API-Key", keyOut.RawKey)
	roomResp, err := http.DefaultClient.Do(roomReq)
	if err != nil || roomResp.StatusCode != http.StatusCreated {
		t.Fatalf("create room failed: err=%v status=%v", err, roomResp)
	}
	var room struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(roomResp.Body).Decode(&room)
	_ = roomResp.Body.Close()

	// 5. Mint participant token
	tokBody, _ := json.Marshal(map[string]any{"room_code": room.Code, "name": "Guest", "role": "speaker"})
	tokReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/projects/"+proj.ID+"/tokens", bytes.NewReader(tokBody))
	tokReq.Header.Set("X-API-Key", keyOut.RawKey)
	tokResp, err := http.DefaultClient.Do(tokReq)
	if err != nil || tokResp.StatusCode != http.StatusCreated {
		t.Fatalf("generate token failed: err=%v status=%v", err, tokResp)
	}
	_ = tokResp.Body.Close()

	// 6. Query Room Call Metrics via X-ProLead-Key
	metricsReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/rooms/"+room.Code+"/metrics", nil)
	metricsReq.Header.Set("X-ProLead-Key", keyOut.RawKey)
	metricsResp, err := http.DefaultClient.Do(metricsReq)
	if err != nil || metricsResp.StatusCode != http.StatusOK {
		t.Fatalf("get room metrics failed: err=%v status=%v", err, metricsResp)
	}
	var metricsOut struct {
		RoomCode        string `json:"room_code"`
		DurationSeconds int64  `json:"duration_seconds"`
	}
	_ = json.NewDecoder(metricsResp.Body).Decode(&metricsOut)
	_ = metricsResp.Body.Close()
	if metricsOut.RoomCode != room.Code {
		t.Fatalf("expected metrics for room %s, got %s", room.Code, metricsOut.RoomCode)
	}
}
