# ProMentor & ProLead Meet Ecosystem Architecture

This document provides a comprehensive technical blueprint of the unified **ProMentor** (Mentorship & Learning Platform) and **ProLead Meet** (Enterprise WebRTC SFU & Real-Time Media Engine) ecosystem.

---

## 1. High-Level Architecture Overview

```
 +---------------------------------------------------------------------------------------+
 |                                  CLIENT TIER                                          |
 |                                                                                       |
 |   +------------------------------------+      +-----------------------------------+   |
 |   |        ProMentor Web App           |      |     ProLead Meet Web Client       |   |
 |   |        (Angular 19 / SPA)          |      |       (Angular 19 / SFU)          |   |
 |   |  - Mentorship dashboards           |      |  - Video/Audio grid               |   |
 |   |  - Session booking & payments      |      |  - Screen share & whiteboard      |   |
 |   |  - Embedded Meeting Player         |      |  - Virtual background / noise gate|   |
 |   +-----------------+------------------+      +-----------------+-----------------+   |
 |                     |                                           |                     |
 |                     | (Embeds SDK / Iframe)                     |                     |
 |                     +------------------+------------------------+                     |
 |                                        |                                              |
 |                   +--------------------+---------------------+                        |
 |                   | Official Client SDKs (9 Languages)       |                        |
 |                   | TS/JS, Angular, React, Vue, Flutter,     |                        |
 |                   | Python, Go, Rust, Node.js                |                        |
 |                   +--------------------+---------------------+                        |
 +----------------------------------------|----------------------------------------------+
                                          |
                                          v
 +---------------------------------------------------------------------------------------+
 |                                  SERVICE LAYER                                        |
 |                                                                                       |
 |   +------------------------------------+      +-----------------------------------+   |
 |   |         ProMentor API              |      |        ProLead Meet API & SFU     |   |
 |   |         (Go / Gin / REST)          |      |        (Go / Pion WebRTC SFU)     |   |
 |   |                                    |      |                                   |   |
 |   |  - Auth & RBAC (JWT / Argon2id)    |      |  - WebRTC DTLS-SRTP Media Routing |   |
 |   |  - Mentor/Mentee Matchmaking       | REST |  - Dynamic Simulcast & Bandwidth  |   |
 |   |  - Booking & Schedules             +----->+  - Room Lifecycle & Token Auth    |   |
 |   |  - Payment & Subscriptions         |      |  - Prometheus SRE Metrics         |   |
 |   |  - Webhook Receiver                |<-----+  - Multi-tenant Webhook Dispatch  |   |
 |   |    (HMAC-SHA256 signature check)   | Whk  |    (Granular event filtering)     |   |
 |   +-----------------+------------------+      +-----------------+-----------------+   |
 |                     |                                           |                     |
 +---------------------|-------------------------------------------|---------------------+
                       |                                           |
                       v                                           v
 +---------------------------------------------------------------------------------------+
 |                                 INFRASTRUCTURE                                        |
 |                                                                                       |
 |   +------------------------------------+      +-----------------------------------+   |
 |   |        ProMentor Persistence       |      |       ProLead Meet State & Media  |   |
 |   |                                    |      |                                   |   |
 |   |  - PostgreSQL 16 (Primary DB)      |      |  - Redis 7 (Room state & Pub/Sub) |   |
 |   |  - Redis 7 (Rate limits, sessions) |      |  - TURN / STUN (Coturn ICE)       |   |
 |   |  - MinIO / S3 (Assets & avatars)   |      |  - MinIO / S3 (Session recordings)|   |
 |   +------------------------------------+      +-----------------------------------+   |
 +---------------------------------------------------------------------------------------+
```

---

## 2. Integration Lifecycle & Data Flows

### A. Room Provisioning
1. When a mentorship session is booked or started in ProMentor, ProMentor backend calls ProLead Meet REST API:
   ```http
   POST /api/v1/rooms
   Authorization: Bearer <PROLEAD_API_KEY>
   Content-Type: application/json

   {
     "title": "Architecture Mentorship - Session #402",
     "maxParticipants": 2,
     "settings": {
       "allowChat": true,
       "allowScreenShare": true,
       "requireApproval": false
     }
   }
   ```
2. ProLead Meet returns `{ "roomCode": "pro-402-xyz", "expiresAt": "..." }`.
3. ProMentor associates `roomCode` with the `Session` record in PostgreSQL.

### B. Participant Join & Embed
1. ProMentor Angular client renders `<prolead-meet-embed>` component:
   ```html
   <prolead-meet-embed
     [roomCode]="session.roomCode"
     [displayName]="currentUser.name"
     [role]="currentUser.role"
     [authToken]="session.meetJwt"
     (onMeetingLeft)="handleMeetingEnded()">
   </prolead-meet-embed>
   ```
2. The embed initiates WebRTC ICE candidate gathering and SDP offer/answer exchange through Pion SFU.

### C. Webhook Event Loop & Synchronization
1. When room events occur, ProLead Meet dispatches signed webhook events:
   - `room.started`: Meeting begins.
   - `participant.joined`: Mentor or mentee connects.
   - `participant.left`: Participant disconnects.
   - `recording.completed`: Session recording ready on S3/MinIO.
   - `room.ended`: Meeting closes.
2. Webhooks carry the HMAC-SHA256 signature in `X-ProLead-Signature-256`:
   ```go
   mac := hmac.New(sha256.New(), []byte(webhookSecret))
   mac.Write(payload)
   expectedSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
   ```
3. ProMentor verifies signature and automatically updates session state (`in_progress`, `completed`, `duration_minutes`).

---

## 3. Security Boundary & Cryptography

| Component | Protocol / Standard | Details |
| --------- | ------------------- | ------- |
| WebRTC Media | DTLS 1.2 / SRTP | AES-GCM-128 encryption, peer-to-SFU forward secrecy |
| Signaling | WSS (WebSocket over TLS 1.3) | Ephemeral join tokens, room access verification |
| REST APIs | HTTPS / TLS 1.3 | JWT Bearer tokens, RBAC roles, rate limiting |
| Webhook Dispatch | HMAC-SHA256 | Replay-protected with timestamp headers & backoff retries |
| Database | PostgreSQL 16 + GORM | Parameterized queries, AES-256-GCM encrypted PII |

---

## 4. Multi-SDK Ecosystem

Both platforms are supported by official client libraries:
- **`@prolead/meet-embed`**: Drop-in vanilla JS / Web Component iframe wrapper.
- **`@prolead/meet-angular`**: Angular 19 reactive service and embed component.
- **React (`@prolead/meet-react`)**: React 18+ hook and component wrappers.
- **Vue (`@prolead/meet-vue`)**: Vue 3 composables and component.
- **Flutter (`prolead_meet_flutter`)**: Cross-platform mobile audio/video bridge.
- **Backend SDKs**: Go (`prolead-sdk-go`), Python (`prolead-meet`), Node.js (`prolead-meet-node`), Rust (`prolead-meet-rs`).

---

## 5. Deployment Topology

- **Docker Compose**: Standard unified stack (`compose.yaml`) with PostgreSQL, Redis, ProMentor API, ProMentor Frontend, ProLead Meet Backend, and ProLead Meet Frontend.
- **Kubernetes**: Production manifests located in `prolead meet/deploy/k8s/` containing ConfigMaps, Secrets, Horizontal Pod Autoscalers, and Ingress with Traefik/Nginx routing.
- **Observability**: Prometheus metrics scraped at `:8080/metrics` visualizable via preconfigured Grafana dashboards (`deploy/grafana-dashboard.json`).
