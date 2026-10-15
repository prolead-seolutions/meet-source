# ProLead Meet 🎥

An enterprise-grade, Google Meet-like real-time video conferencing platform built with **Go (GORM & Clean Architecture)** on the backend and **Angular 22** on the frontend.

Features:
- **Developer API & Console**: Create projects, generate scoped API keys (`plk_live_...`), and automate room generation.
- **Selective Forwarding Unit (SFU)**: Pure Go WebRTC media router powered by `pion/webrtc/v4` (Opus audio, VP8/H.264 video, and high-framerate screen sharing).
- **Google Meet Experience**:
  - Pre-join lobby with camera & audio visualizer checks.
  - Multi-participant responsive video grid with active speaker border.
  - Spotlight Screen Sharing stage.
  - Floating pill bottom action bar (Mic, Camera, Screen Share, Hand Raise, Drawers, End Call).
  - Real-time in-call text chat & participant roster.

---

## Architecture

Built strictly following **Clean Architecture**:
```
backend/
├── cmd/server/main.go            # Composition root / Dependency injection
└── internal/
    ├── domain/                   # Enterprise Business Rules
    │   ├── entity/               # Project, APIKey, Room, Participant models (GORM)
    │   └── repository/           # Repository interfaces (Domain Ports)
    ├── usecase/                  # Application Business Rules
    │   ├── project_usecase.go    # Project management logic
    │   ├── api_key_usecase.go    # Cryptographic key generation & verification
    │   └── room_usecase.go       # Room lifecycle & code generation
    ├── infrastructure/           # Frameworks & Drivers
    │   ├── persistence/gorm/     # GORM SQLite/Postgres repository implementations
    │   └── sfu/                  # Pion WebRTC SFU engine & track routing
    └── delivery/                 # Interface Adapters
        ├── http/                 # REST controllers, routes, and CORS/Auth middleware
        └── ws/                   # Gorilla WebSocket signaling Hub & clients
```

---

## Quick Start (Local Development)

### 1. Start the Go Backend
```bash
cd backend
go run cmd/server/main.go
```
The server will start on `http://localhost:8080`.
- Health check: `http://localhost:8080/health`
- WebSocket signaling: `ws://localhost:8080/ws`
- REST API: `http://localhost:8080/api/v1`

### 2. Start the Angular Frontend
```bash
cd frontend
npm start
```
The application will open on `http://localhost:4200`.

---

## API Examples

### 1. Create a Project
```bash
curl -X POST http://localhost:8080/api/v1/projects \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My Video App",
    "organization": "Acme Corp"
  }'
```

### 2. Generate an API Key
```bash
curl -X POST http://localhost:8080/api/v1/projects/<PROJECT_ID>/keys \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Production Key",
    "role": "admin"
  }'
```
Response:
```json
{
  "raw_key": "plk_live_38ad8e...",
  "api_key": {
    "id": "...",
    "project_id": "...",
    "name": "Production Key",
    "key_prefix": "plk_live_38ad8e...",
    "role": "admin",
    "is_active": true
  }
}
```

### 3. Create a Meeting Room
```bash
curl -X POST http://localhost:8080/api/v1/rooms \
  -H "Content-Type: application/json" \
  -d '{
    "project_id": "<PROJECT_ID>",
    "title": "Quarterly Review"
  }'
```
Response:
```json
{
  "id": "...",
  "project_id": "...",
  "code": "pro-abc-xyz",
  "title": "Quarterly Review",
  "is_active": true
}
```

---

## Docker Deployment
```bash
cd deploy
docker compose up --build
```
This spins up:
- Go backend container with media UDP port exposure
- Angular SPA served via high-performance Nginx with proxy routing
- Coturn STUN/TURN server for NAT traversal
