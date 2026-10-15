package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"prolead-meet/backend/internal/delivery/http/handler"
	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/delivery/ws"
)

type Router struct {
	projectHandler *handler.ProjectHandler
	apiKeyHandler  *handler.APIKeyHandler
	roomHandler    *handler.RoomHandler
	iceHandler     *handler.ICEHandler
	hub            *ws.Hub
}

func NewRouter(
	projectHandler *handler.ProjectHandler,
	apiKeyHandler *handler.APIKeyHandler,
	roomHandler *handler.RoomHandler,
	iceHandler *handler.ICEHandler,
	hub *ws.Hub,
) *Router {
	return &Router{
		projectHandler: projectHandler,
		apiKeyHandler:  apiKeyHandler,
		roomHandler:    roomHandler,
		iceHandler:     iceHandler,
		hub:            hub,
	}
}

func (rt *Router) SetupRoutes() http.Handler {
	mux := http.NewServeMux()

	// Health Check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "healthy",
			"service": "ProLead Meet API",
			"version": "1.0.0",
		})
	})

	// WebSocket Signaling endpoint
	mux.HandleFunc("/ws", rt.hub.ServeWS)

	// API v1 Routing
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.Trim(r.URL.Path, "/")
		parts := strings.Split(path, "/")

		// /api/v1/...
		if len(parts) < 3 {
			http.NotFound(w, r)
			return
		}

		resource := parts[2]

		switch resource {
		case "projects":
			if len(parts) == 3 {
				// /api/v1/projects
				switch r.Method {
				case http.MethodPost:
					rt.projectHandler.Create(w, r)
				case http.MethodGet:
					rt.projectHandler.List(w, r)
				default:
					http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
				}
				return
			}

			// /api/v1/projects/{id} or /api/v1/projects/{id}/keys
			if len(parts) >= 5 && parts[4] == "keys" {
				rt.apiKeyHandler.HandleProjectKeys(w, r)
				return
			}

			if len(parts) == 4 {
				rt.projectHandler.GetByID(w, r)
				return
			}

		case "keys":
			// /api/v1/keys/{id}
			if len(parts) == 4 && r.Method == http.MethodDelete {
				rt.apiKeyHandler.Revoke(w, r)
				return
			}

		case "rooms":
			if len(parts) == 3 {
				// /api/v1/rooms
				switch r.Method {
				case http.MethodPost:
					rt.roomHandler.Create(w, r)
				case http.MethodGet:
					rt.roomHandler.List(w, r)
				default:
					http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
				}
				return
			}

			if len(parts) == 4 {
				// /api/v1/rooms/{code}
				rt.roomHandler.GetByCode(w, r)
				return
			}

		case "ice-servers":
			rt.iceHandler.GetServers(w, r)
			return
		}

		http.NotFound(w, r)
	})

	return middleware.EnableCORS(mux)
}
