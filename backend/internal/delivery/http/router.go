package http

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"prolead-meet/backend/internal/delivery/http/handler"
	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/delivery/ws"
	"prolead-meet/backend/internal/infrastructure/logger"
	"prolead-meet/backend/internal/infrastructure/metrics"
	"prolead-meet/backend/internal/usecase"
)

type Router struct {
	authHandler    *handler.AuthHandler
	projectHandler *handler.ProjectHandler
	apiKeyHandler  *handler.APIKeyHandler
	tokenHandler   *handler.TokenHandler
	roomHandler    *handler.RoomHandler
	iceHandler     *handler.ICEHandler
	aiHandler      *handler.AIHandler
	hub            *ws.Hub
	authMiddleware *middleware.AuthMiddleware
}

func NewRouter(
	projectHandler *handler.ProjectHandler,
	apiKeyHandler *handler.APIKeyHandler,
	tokenHandler *handler.TokenHandler,
	roomHandler *handler.RoomHandler,
	iceHandler *handler.ICEHandler,
	aiHandler *handler.AIHandler,
	hub *ws.Hub,
	apiKeyUsecase usecase.APIKeyUsecase,
	authOpts ...any,
) *Router {
	// Gap #8: wire roomHandler closure hook to ws.Hub so live calls are terminated
	roomHandler.OnRoomClosed = hub.CloseRoom
	roomHandler.OnGetMetrics = hub.GetRoomMetrics
	roomHandler.OnRecordTelemetry = hub.RecordTelemetry

	var authHandler *handler.AuthHandler
	var authUsecase usecase.AuthUsecase
	for _, opt := range authOpts {
		switch v := opt.(type) {
		case *handler.AuthHandler:
			authHandler = v
		case usecase.AuthUsecase:
			authUsecase = v
		}
	}

	return &Router{
		authHandler:    authHandler,
		projectHandler: projectHandler,
		apiKeyHandler:  apiKeyHandler,
		tokenHandler:   tokenHandler,
		roomHandler:    roomHandler,
		iceHandler:     iceHandler,
		aiHandler:      aiHandler,
		hub:            hub,
		authMiddleware: middleware.NewAuthMiddleware(apiKeyUsecase, authUsecase),
	}
}

func (rt *Router) SetupRoutes() http.Handler {
	mux := http.NewServeMux()
	rateLimiter := middleware.NewIPRateLimiter(30, 60)     // Gap #7: 30 req/sec, burst 60
	authRateLimiter := middleware.NewIPRateLimiter(0.2, 5) // Strict brute-force limit on login/register

	// Health Check (public)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "healthy",
			"service": "ProLead Meet API",
			"version": "1.0.0",
		})
	})

	// Prometheus Metrics endpoint
	mux.HandleFunc("/metrics", metrics.Handler)

	// Interactive OpenAPI Documentation (Swagger UI)
	mux.HandleFunc("/api/v1/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		html := `<!DOCTYPE html>
<html>
<head>
  <title>ProLead Meet API Reference</title>
  <meta charset="utf-8"/>
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui.css" />
</head>
<body style="margin:0;background:#0f172a">
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui-bundle.js"></script>
  <script>
    window.ui = SwaggerUIBundle({
      url: '/docs/openapi.yaml',
      dom_id: '#swagger-ui',
      deepLinking: true,
      presets: [
        SwaggerUIBundle.presets.apis,
        SwaggerUIBundle.SwaggerUIStandalonePreset
      ]
    });
  </script>
</body>
</html>`
		_, _ = w.Write([]byte(html))
	})

	// Serve raw OpenAPI specification
	mux.HandleFunc("/docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "docs/openapi.yaml")
	})

	// WebSocket Signaling endpoint (auth handled inside ServeWS itself — Fix #1)
	mux.HandleFunc("/ws", rt.hub.ServeWS)

	// Serve persisted recordings statically
	storageDir := os.Getenv("RECORDING_STORAGE_DIR")
	if storageDir == "" {
		storageDir = "/tmp/prolead-recordings"
	}
	_ = os.MkdirAll(storageDir, 0755)
	mux.Handle("/recordings/", http.StripPrefix("/recordings/", http.FileServer(http.Dir(storageDir))))

	// API v1 Routing
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.Trim(r.URL.Path, "/")
		parts := strings.Split(path, "/")

		if len(parts) < 3 {
			http.NotFound(w, r)
			return
		}

		resource := parts[2]

		switch resource {
		case "auth":
			if rt.authHandler == nil || len(parts) < 4 {
				http.NotFound(w, r)
				return
			}
			switch parts[3] {
			case "register":
				authRateLimiter.RateLimit(http.HandlerFunc(rt.authHandler.Register)).ServeHTTP(w, r)
				return
			case "login":
				authRateLimiter.RateLimit(http.HandlerFunc(rt.authHandler.Login)).ServeHTTP(w, r)
				return
			case "me":
				rt.authMiddleware.RequireUserSession(rt.authHandler.Me).ServeHTTP(w, r)
				return
			}

		case "projects":
			if len(parts) == 3 {
				switch r.Method {
				case http.MethodPost:
					rt.authMiddleware.RequireAPIKey(rt.projectHandler.Create).ServeHTTP(w, r)
				case http.MethodGet:
					rt.authMiddleware.RequireAPIKey(rt.projectHandler.List).ServeHTTP(w, r)
				default:
					http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
				}
				return
			}

			// /api/v1/projects/{id}/keys
			if len(parts) >= 5 && parts[4] == "keys" {
				rt.authMiddleware.RequireAPIKey(rt.apiKeyHandler.HandleProjectKeys).ServeHTTP(w, r)
				return
			}

			// /api/v1/projects/{id}/tokens
			if len(parts) >= 5 && parts[4] == "tokens" {
				rt.authMiddleware.RequireAPIKey(rt.tokenHandler.Generate).ServeHTTP(w, r)
				return
			}

			// /api/v1/projects/{id}/webhooks/test
			if len(parts) >= 6 && parts[4] == "webhooks" && parts[5] == "test" {
				rt.authMiddleware.RequireAPIKey(rt.projectHandler.TestWebhook).ServeHTTP(w, r)
				return
			}

			if len(parts) == 4 {
				rt.authMiddleware.RequireAPIKey(rt.projectHandler.GetByID).ServeHTTP(w, r)
				return
			}

		case "keys":
			// /api/v1/keys/{id} DELETE
			if len(parts) == 4 && r.Method == http.MethodDelete {
				rt.authMiddleware.RequireAPIKey(rt.apiKeyHandler.Revoke).ServeHTTP(w, r)
				return
			}

		case "rooms":
			if len(parts) == 3 {
				switch r.Method {
				case http.MethodPost:
					rt.authMiddleware.RequireAPIKey(rt.roomHandler.Create).ServeHTTP(w, r)
				case http.MethodGet:
					rt.authMiddleware.RequireAPIKey(rt.roomHandler.List).ServeHTTP(w, r)
				default:
					http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
				}
				return
			}

			// /api/v1/rooms/{code}/close — Fix #14: room close endpoint
			if len(parts) >= 5 && parts[4] == "close" {
				rt.authMiddleware.RequireAPIKey(rt.roomHandler.Close).ServeHTTP(w, r)
				return
			}

			// /api/v1/rooms/{code}/metrics — Call duration & participant time tracking
			if len(parts) >= 5 && parts[4] == "metrics" {
				rt.authMiddleware.RequireAPIKey(rt.roomHandler.GetMetrics).ServeHTTP(w, r)
				return
			}

			// /api/v1/rooms/{code}/telemetry — Client WebRTC stats & MOS scoring
			if len(parts) >= 5 && parts[4] == "telemetry" {
				rt.roomHandler.RecordTelemetry(w, r)
				return
			}

			// /api/v1/rooms/{code}/recordings — Recording upload & archival
			if len(parts) >= 5 && parts[4] == "recordings" {
				rt.authMiddleware.RequireAPIKey(rt.roomHandler.UploadRecording).ServeHTTP(w, r)
				return
			}

			// /api/v1/rooms/{code}/breakouts — Breakout rooms creation
			if len(parts) >= 5 && parts[4] == "breakouts" {
				rt.authMiddleware.RequireAPIKey(rt.roomHandler.CreateBreakouts).ServeHTTP(w, r)
				return
			}

			if len(parts) == 4 {
				if r.Method == http.MethodDelete {
					// Fix #14: DELETE /api/v1/rooms/{code}
					rt.authMiddleware.RequireAPIKey(rt.roomHandler.Close).ServeHTTP(w, r)
					return
				}
				// GET /api/v1/rooms/{code} — public for lobby preview
				rt.roomHandler.GetByCode(w, r)
				return
			}

		case "ice-servers":
			// Public — ICE servers are needed before auth during join
			rt.iceHandler.GetServers(w, r)
			return

		case "meetings":
			if len(parts) >= 4 && parts[3] == "summary" {
				// Fix #5: AI summary requires auth
				rt.authMiddleware.RequireAPIKey(rt.aiHandler.GenerateSummary).ServeHTTP(w, r)
				return
			}

		case "webhooks":
			if len(parts) >= 4 && parts[3] == "dlq" {
				if len(parts) >= 6 && parts[5] == "replay" {
					rt.authMiddleware.RequireAPIKey(rt.projectHandler.ReplayDeadLetterEvent).ServeHTTP(w, r)
					return
				}
				rt.authMiddleware.RequireAPIKey(rt.projectHandler.GetDeadLetterEvents).ServeHTTP(w, r)
				return
			}
		}

		http.NotFound(w, r)
	})

	return logger.Middleware("prolead-meet")(middleware.EnableCORS(rateLimiter.RateLimit(mux)))
}
