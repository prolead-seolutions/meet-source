package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpDelivery "prolead-meet/backend/internal/delivery/http"
	"prolead-meet/backend/internal/delivery/http/handler"
	"prolead-meet/backend/internal/delivery/ws"
	"prolead-meet/backend/internal/infrastructure/persistence/gorm"
	"prolead-meet/backend/internal/infrastructure/sfu"
	"prolead-meet/backend/internal/infrastructure/webhook"
	"prolead-meet/backend/internal/usecase"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "prolead.db"
	}

	log.Printf("[Init] Starting ProLead Meet Server (Clean Architecture + GORM + Pion SFU)")

	// 1. Infrastructure: GORM Database
	gormDB, err := gorm.NewDatabase(dbPath)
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
	projectRepo := gorm.NewProjectRepository(gormDB.DB)
	apiKeyRepo := gorm.NewAPIKeyRepository(gormDB.DB)
	roomRepo := gorm.NewRoomRepository(gormDB.DB)

	// 4. Use Cases (Application Core / Business Logic)
	projectUsecase := usecase.NewProjectUsecase(projectRepo)
	apiKeyUsecase := usecase.NewAPIKeyUsecase(apiKeyRepo, projectRepo)
	roomUsecase := usecase.NewRoomUsecase(roomRepo, projectRepo, webhookDispatcher)
	iceUsecase := usecase.NewICEUsecase()

	// 5. Delivery Layer: Handlers & WebSocket Hub
	projectHandler := handler.NewProjectHandler(projectUsecase)
	apiKeyHandler := handler.NewAPIKeyHandler(apiKeyUsecase)
	roomHandler := handler.NewRoomHandler(roomUsecase)
	iceHandler := handler.NewICEHandler(iceUsecase)

	hub := ws.NewHub(roomUsecase, apiKeyUsecase, sfuEngine, webhookDispatcher)

	router := httpDelivery.NewRouter(projectHandler, apiKeyHandler, roomHandler, iceHandler, hub)
	handler := router.SetupRoutes()

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      handler,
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
