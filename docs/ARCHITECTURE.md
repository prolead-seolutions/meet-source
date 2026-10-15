# ProLead Meet - Architecture & Design Specification

This document details the architectural blueprint, data flow, deployment topology, and technical design for **ProLead Meet**, built with **Go** (Backend & WebRTC SFU) and **Angular** (Frontend Client & Dev Portal).

---

## 1. System Overview

ProLead Meet delivers:
1. **Developer API & Portal**: Organizations can create projects and issue scoped API keys (e.g. `plk_live_...`) to embed video meetings into custom apps or automate meeting creation.
2. **Selective Forwarding Unit (SFU) Media Engine**: Built using pure Go (`pion/webrtc/v4`), providing scalable multi-party video conferencing, low latency, and high-framerate screen sharing.
3. **Google Meet-style UI Experience**: Angular standalone frontend featuring a pre-meeting AV lobby, auto-adapting video grid, spotlight screen share stage, floating media control bar, in-call chat, and participant manager.

---

## 2. System Context (C4 Level 1)

```mermaid
flowchart TB
    subgraph Users["Users & Stakeholders"]
        dev["Developer / Admin<br/>(Manages Projects & API Keys)"]
        host["Meeting Host<br/>(Initiates & Moderates Meetings)"]
        participant["Meeting Participant<br/>(Audio, Video, Screen Share)"]
        thirdPartyApp["Third-Party Service / App<br/>(Integrates via REST API)"]
    end

    subgraph ProLeadSystem["ProLead Meet Platform"]
        portal["Angular Web App<br/>(Dev Portal + Google Meet-style UI)"]
        backend["Go API & Signaling Gateway<br/>(REST & WebSocket)"]
        sfu["Go Pion Media Server (SFU)<br/>(WebRTC Audio/Video/Screen Tracks)"]
    end

    subgraph Infrastructure["External Services"]
        turn["STUN / TURN Server (coturn)<br/>(NAT Traversal & Media Relay)"]
        db[(PostgreSQL / SQLite Storage)]
    end

    dev -->|Configures Projects & Keys| portal
    host -->|Creates & Moderates Rooms| portal
    participant -->|Joins Meeting Room| portal
    thirdPartyApp -->|REST API with API Key| backend

    portal -->|HTTP REST: Auth & Management| backend
    portal -->|WebSocket: Signaling & Events| backend
    portal <-->|WebRTC Media RTP/RTCP| sfu

    backend <-->|Store & Retrieve Data| db
    sfu <-->|ICE Candidates / Relay| turn
    portal <-->|STUN/TURN Binding| turn
```

---

## 3. Container & Component Architecture (C4 Level 2)

```mermaid
flowchart LR
    subgraph Frontend["Angular Frontend (v22+)"]
        subgraph DevConsole["Developer Console"]
            ProjectMgmt["Project & API Key Manager"]
            AnalyticsView["Usage & Room Analytics"]
        end

        subgraph MeetClient["Google Meet Client"]
            PreJoin["Pre-Join Lobby & AV Check"]
            ActiveMeeting["Meeting Room View"]
            MediaControls["Mute / Cam / Screen Share Bar"]
            ParticipantGrid["Dynamic Responsive Grid Layout"]
            ChatAndSidebar["In-Call Chat & Participant List"]
        end

        subgraph CoreServices["Client Services"]
            SignalingClient["WebSocket Signaling Service"]
            WebRTCManager["WebRTC PeerConnection Manager"]
            DevicesService["MediaStream & Device Selection"]
            AuthService["API Key & Session Store"]
        end
    end

    subgraph GoBackend["Go Backend Core"]
        subgraph HTTPServer["HTTP / REST API Engine"]
            KeyMiddleware["API Key Auth Middleware"]
            ProjectHandler["Project Controller"]
            RoomHandler["Room Controller"]
            UserHandler["Session & Token Controller"]
        end

        subgraph SignalingServer["Real-Time Signaling Engine"]
            WSHub["WebSocket Hub & Room Dispatcher"]
            MessageRouter["SDP Offer/Answer & ICE Router"]
            StateSync["Participant State Broadcast"]
        end

        subgraph MediaEngine["Selective Forwarding Unit (SFU)"]
            PionEngine["Pion WebRTC Engine"]
            TrackRouter["Publisher / Subscriber Track Router"]
            ScreenShareRouter["Dedicated High-Res Screen Pipeline"]
        end

        subgraph StorageLayer["Data Access Layer"]
            Repo["Repository Interfaces"]
            DB[(PostgreSQL / SQLite)]
        end
    end

    ProjectMgmt --> AuthService
    ActiveMeeting --> MediaControls
    ActiveMeeting --> ParticipantGrid
    ActiveMeeting --> ChatAndSidebar

    CoreServices --> HTTPServer
    SignalingClient <--> WSHub
    WebRTCManager <--> PionEngine
    HTTPServer --> Repo
    WSHub --> TrackRouter
    Repo --> DB
```

---

## 4. WebRTC Signaling & Media Flow Sequence

```mermaid
sequenceDiagram
    autonumber
    actor Alice as Participant 1 (Alice)
    participant WS as Go WebSocket Signaling
    participant SFU as Go Pion SFU Engine
    actor Bob as Participant 2 (Bob)

    Note over Alice,Bob: Room Connection & Negotiation
    Alice->>WS: Connect WebSocket (RoomID, Bearer/Key)
    Bob->>WS: Connect WebSocket (RoomID, Bearer/Key)
    WS-->>Alice: Room State (Existing Participants)
    WS-->>Bob: Room State (Existing Participants)

    Note over Alice,SFU: Alice Publishes Mic + Camera
    Alice->>Alice: getUserMedia({ audio: true, video: true })
    Alice->>SFU: WebRTC PeerConnection (SendOnly) Offer (SDP)
    SFU-->>Alice: SFU Answer (SDP)
    Alice<-->SFU: ICE Candidate Exchange (Trickle ICE)
    Alice->>SFU: Stream Audio & Video RTP Packets

    Note over SFU,Bob: SFU Notifies & Routes to Bob
    SFU->>WS: Notify New Tracks Available (Alice: Cam + Mic)
    WS->>Bob: Event: TrackPublished (Alice)
    Bob->>SFU: WebRTC PeerConnection (RecvOnly) Renegotiation
    SFU->>Bob: Stream Alice's RTP Packets to Bob's UI Grid

    Note over Alice,Bob: Screen Sharing Workflow
    Alice->>Alice: getDisplayMedia({ video: { cursor: "always" } })
    Alice->>SFU: Add Screen Share Track to Send Connection
    Alice->>WS: Event: ScreenShareStarted (Alice)
    WS->>Bob: Event: ScreenShareStarted (Alice)
    Bob->>Bob: Expand Primary Screen Stage Layout
    SFU->>Bob: Forward High-Res Screen RTP Stream
    Alice->>Alice: Stop Screen Share
    Alice->>WS: Event: ScreenShareStopped
    WS->>Bob: Event: ScreenShareStopped (Return to equal grid)
```

---

## 5. Deployment Topology

```mermaid
flowchart TB
    subgraph Internet["Public Internet"]
        ClientWeb["Web Browser Clients (Angular)"]
        ExternalAPI["Third-Party API Consumers"]
    end

    subgraph Edge["Reverse Proxy & Edge Gateway"]
        NginxProxy["Nginx / Caddy Edge Gateway<br/>(TLS Termination, WSS & HTTPS Routing)"]
    end

    subgraph InternalNetwork["Containerized App Stack (Docker Compose / K8s)"]
        subgraph BackendNodes["Go Services"]
            APIGo["Go Core API & WS Signaling Service<br/>Port: 8080"]
            PionSFU["Go Pion SFU Media Gateway<br/>Signaling: In-Process<br/>UDP RTP Ports: 50000-50100"]
        end

        subgraph FrontendNodes["Web Static"]
            AngularDist["Nginx Static Asset Server<br/>(Angular 22 SPA)"]
        end

        subgraph DB["Persistence"]
            Postgres[(PostgreSQL 16 Database)]
        end
    end

    subgraph NATTraversal["NAT Traversal Infra"]
        CoturnServer["Coturn STUN / TURN Server<br/>Ports: 3478 UDP/TCP, 49152-65535 UDP"]
    end

    ClientWeb -->|HTTPS (Port 443)| NginxProxy
    ClientWeb -->|WSS (Signaling)| NginxProxy
    ExternalAPI -->|HTTPS (REST API)| NginxProxy

    ClientWeb <-->|Direct WebRTC UDP| PionSFU
    ClientWeb <-->|STUN/TURN Relay (Fallback)| CoturnServer
    CoturnServer <-->|Relayed UDP Media| PionSFU

    NginxProxy -->|/api & /ws| APIGo
    NginxProxy -->|Static HTML/JS| AngularDist
    APIGo --> Postgres
```
