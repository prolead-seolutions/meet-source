package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	httpDelivery "prolead-meet/backend/internal/delivery/http"
	"prolead-meet/backend/internal/delivery/http/handler"
	"prolead-meet/backend/internal/delivery/ws"
	gormpkg "prolead-meet/backend/internal/infrastructure/persistence/gorm"
	"prolead-meet/backend/internal/infrastructure/sfu"
	"prolead-meet/backend/internal/infrastructure/webhook"
	"prolead-meet/backend/internal/usecase"
)

func main() {
	loadEnvFiles(".env", "../.env")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "prolead.db"
	}

	log.Printf("[Init] Starting ProLead Meet Server (Clean Architecture + GORM + Pion SFU)")

	// 1. Infrastructure: GORM Database (with ChatMessage migration — Fix #11)
	gormDB, err := gormpkg.NewDatabase(dbPath)
	if err != nil {
		log.Fatalf("[GORM] Database initialization error: %v", err)
	}

	// 2. Infrastructure: Pion WebRTC SFU Engine & Webhook Dispatcher
	sfuEngine, err := sfu.NewSFU()
	if err != nil {
		log.Fatalf("[SFU] Media engine initialization error: %v", err)
	}
	webhookDispatcher := webhook.NewDispatcher(os.Getenv("WEBHOOK_SECRET"), 256)

	// 3. Repositories (Domain Data Adapters)
	userRepo := gormpkg.NewUserRepository(gormDB.DB)
	projectRepo := gormpkg.NewProjectRepository(gormDB.DB)
	apiKeyRepo := gormpkg.NewAPIKeyRepository(gormDB.DB)
	roomRepo := gormpkg.NewRoomRepository(gormDB.DB)
	chatRepo := gormpkg.NewChatRepository(gormDB.DB) // Fix #11

	// 4. Use Cases (Application Core / Business Logic)
	authUsecase := usecase.NewAuthUsecase(userRepo)
	projectUsecase := usecase.NewProjectUsecase(projectRepo)
	apiKeyUsecase := usecase.NewAPIKeyUsecase(apiKeyRepo, projectRepo)
	roomUsecase := usecase.NewRoomUsecase(roomRepo, projectRepo, webhookDispatcher)
	iceUsecase := usecase.NewICEUsecase()
	tokenUsecase := usecase.NewTokenUsecase()

	// 5. Delivery Layer: Handlers & WebSocket Hub
	authHandler := handler.NewAuthHandler(authUsecase)
	projectHandler := handler.NewProjectHandler(projectUsecase)
	projectHandler.SetWebhookDispatcher(webhookDispatcher)
	apiKeyHandler := handler.NewAPIKeyHandler(apiKeyUsecase)
	tokenHandler := handler.NewTokenHandler(tokenUsecase)
	roomHandler := handler.NewRoomHandler(roomUsecase)
	roomHandler.SetProjectUsecase(projectUsecase)
	roomHandler.SetWebhookDispatcher(webhookDispatcher)
	iceHandler := handler.NewICEHandler(iceUsecase)
	aiHandler := handler.NewAIHandler()

	// Fix #1 #2 #4 #6 #7 #10 #11 #15 #20: Hub now includes projectUsecase, tokenUsecase, chatRepo and rate limiting
	hub := ws.NewHub(roomUsecase, apiKeyUsecase, projectUsecase, tokenUsecase, sfuEngine, webhookDispatcher, chatRepo)

	// Gap #1 (Phase 4): Wire roomHandler.OnRoomClosed to hub.CloseRoom
	roomHandler.OnRoomClosed = hub.CloseRoom

	// Fix #5: Router now wires auth middleware & user login/registration
	router := httpDelivery.NewRouter(projectHandler, apiKeyHandler, tokenHandler, roomHandler, iceHandler, aiHandler, hub, apiKeyUsecase, authHandler, authUsecase)
	httpHandler := router.SetupRoutes()

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      httpHandler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in background
	go func() {
		log.Printf("==================================================================")
		log.Printf("🚀 ProLead Meet Server is listening on http://localhost:%s", port)
		log.Printf("📡 WebSocket Signaling endpoint: ws://localhost:%s/ws", port)
		log.Printf("🔑 REST API base: http://localhost:%s/api/v1", port)
		log.Printf("==================================================================")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server Listen error: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[Server] Gracefully shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("[Server] Forced shutdown: %v", err)
	}

	log.Println("[Server] Exited successfully.")
}

// loadEnvFiles loads key=value pairs from the first existing .env file without overriding OS env vars.
func loadEnvFiles(paths ...string) {
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(rawLine)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			idx := strings.IndexByte(line, '=')
			if idx <= 0 {
				continue
			}
			key := strings.TrimSpace(line[:idx])
			val := strings.TrimSpace(line[idx+1:])
			val = strings.Trim(val, `"'`)
			if key != "" && os.Getenv(key) == "" {
				_ = os.Setenv(key, val)
			}
		}
		log.Printf("[Init] Loaded environment from %s", p)
		return
	}
}
