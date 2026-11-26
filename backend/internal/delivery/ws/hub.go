package ws

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"golang.org/x/time/rate"

	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/domain/repository"
	"prolead-meet/backend/internal/infrastructure/sfu"
	"prolead-meet/backend/internal/infrastructure/webhook"
	"prolead-meet/backend/internal/usecase"
)

// Hub coordinates WebSocket signaling, room membership, and in-call state.
type Hub struct {
	roomUsecase       usecase.RoomUsecase
	apiKeyUsecase     usecase.APIKeyUsecase
	projectUsecase    usecase.ProjectUsecase
	tokenUsecase      usecase.TokenUsecase
	sfu               *sfu.SFU
	webhookDispatcher webhook.Dispatcher
	chatRepo          repository.ChatRepository
	originPolicy      *middleware.OriginPolicy
	upgrader          websocket.Upgrader

	// roomCode -> map[peerID]*Client
	rooms map[string]map[string]*Client

	// roomCode -> map[knockerID]*Client (pending knockers waiting for host approval)
	waitingKnockers map[string]map[string]*Client

	// In-call shared state preserved for late joiners
	whiteboardHistory map[string][]WhiteboardPayload
	activePolls       map[string]*PollPayload

	mu sync.RWMutex
}

func NewHub(
	roomUsecase usecase.RoomUsecase,
	apiKeyUsecase usecase.APIKeyUsecase,
	projectUsecase usecase.ProjectUsecase,
	tokenUsecase usecase.TokenUsecase,
	sfuEngine *sfu.SFU,
	webhookDispatcher webhook.Dispatcher,
	chatRepo repository.ChatRepository,
) *Hub {
	originPolicy := middleware.NewOriginPolicyFromEnv()
	return &Hub{
		roomUsecase:       roomUsecase,
		apiKeyUsecase:     apiKeyUsecase,
		projectUsecase:    projectUsecase,
		tokenUsecase:      tokenUsecase,
		sfu:               sfuEngine,
		webhookDispatcher: webhookDispatcher,
		chatRepo:          chatRepo,
		originPolicy:      originPolicy,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return originPolicy.IsAllowed(r.Header.Get("Origin"))
			},
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
		},
		rooms:             make(map[string]map[string]*Client),
		waitingKnockers:   make(map[string]map[string]*Client),
		whiteboardHistory: make(map[string][]WhiteboardPayload),
		activePolls:       make(map[string]*PollPayload),
	}
}

// ServeWS upgrades an HTTP connection after validating optional API key or participant token.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	rawKey := r.URL.Query().Get("api_key")
	if rawKey == "" {
		rawKey = r.Header.Get("X-API-Key")
	}

	var projectID string
	if rawKey != "" {
		apiKey, err := h.apiKeyUsecase.ValidateKey(r.Context(), rawKey)
		if err != nil {
			http.Error(w, `{"error":"invalid api key"}`, http.StatusUnauthorized)
			return
		}
		projectID = apiKey.ProjectID
	}

	rawToken := r.URL.Query().Get("token")
	var tokenClaims *usecase.ParticipantClaims
	if rawToken != "" && h.tokenUsecase != nil {
		claims, err := h.tokenUsecase.ValidateToken(r.Context(), rawToken)
		if err != nil {
			http.Error(w, `{"error":"invalid or expired participant token"}`, http.StatusUnauthorized)
			return
		}
		tokenClaims = claims
		if projectID == "" {
			projectID = claims.ProjectID
		}
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[WS] Upgrade error: %v", err)
		return
	}

	limiter := rate.NewLimiter(rate.Limit(50), 100)

	client := &Client{
		Hub:               h,
		Conn:              conn,
		Send:              make(chan []byte, 512),
		SendPrio:          make(chan []byte, 128),
		AuthenticatedPID:  projectID,
		TokenClaims:       tokenClaims,
		IsListener:        tokenClaims != nil && tokenClaims.Role == "listener",
		pendingCandidates: make([]webrtc.ICECandidateInit, 0),
		rateLimiter:       limiter,
	}

	go client.WritePump()
	go client.ReadPump()
}

// HandleMessage dispatches an incoming WebSocket message from a client.
func (h *Hub) HandleMessage(client *Client, msg *Message) {
	isSignaling := msg.Type == TypeJoin || msg.Type == TypeOffer || msg.Type == TypeAnswer || msg.Type == TypeCandidate
	if !isSignaling && !client.rateLimiter.Allow() {
		log.Printf("[WS] Rate limit exceeded for peer %s (type %s)", client.PeerID, msg.Type)
		return
	}

	switch msg.Type {
	case TypeJoin:
		var payload JoinPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			client.SendJSON(TypeError, ErrorPayload{Message: "invalid join payload"})
			return
		}
		h.handleJoin(client, &payload)

	case TypeOffer:
		var payload SDPPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			client.SendJSON(TypeError, ErrorPayload{Message: "invalid offer payload"})
			return
		}
		h.handleOffer(client, &payload)

	case TypeAnswer:
		var payload SDPPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			client.SendJSON(TypeError, ErrorPayload{Message: "invalid answer payload"})
			return
		}
		h.handleAnswer(client, &payload)

	case TypeCandidate:
		var payload CandidatePayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			client.SendJSON(TypeError, ErrorPayload{Message: "invalid candidate payload"})
			return
		}
		h.handleCandidate(client, &payload)

	case TypeMediaState:
		var payload MediaStatePayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handleMediaState(client, &payload)
		}

	case TypeChatMessage:
		var payload ChatMessagePayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handleChatMessage(client, &payload)
		}

	case TypeCaption:
		var payload CaptionPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			payload.SpeakerID = client.PeerID
			payload.SpeakerName = client.DisplayName
			payload.Timestamp = time.Now().UnixMilli()
			h.broadcastToRoom(client.RoomCode, "", TypeCaption, payload)
		}

	case TypeHostAction:
		if !client.IsHost {
			client.SendJSON(TypeError, ErrorPayload{Message: "host privileges required"})
			return
		}
		var payload HostActionPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handleHostAction(client, &payload)
		}

	case TypeWhiteboard:
		if client.IsListener {
			client.SendJSON(TypeError, ErrorPayload{Message: "listener role cannot modify whiteboard"})
			return
		}
		var payload WhiteboardPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handleWhiteboard(client, &payload)
		}

	case TypePollCreated:
		if client.IsListener {
			client.SendJSON(TypeError, ErrorPayload{Message: "listener role cannot create polls"})
			return
		}
		var payload PollPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handlePollCreated(client, &payload)
		}

	case TypePollVote:
		var payload PollVotePayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handlePollVote(client, &payload)
		}

	case TypeHandRaise:
		var payload HandRaisePayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			payload.PeerID = client.PeerID
			payload.SenderName = client.DisplayName
			h.broadcastToRoom(client.RoomCode, "", TypeHandRaise, payload)
		}

	case TypeReaction:
		var payload ReactionPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			payload.PeerID = client.PeerID
			payload.SenderName = client.DisplayName
			h.broadcastToRoom(client.RoomCode, "", TypeReaction, payload)
		}

	case TypeScreenShareStarted:
		if client.IsListener {
			client.SendJSON(TypeError, ErrorPayload{Message: "listener role cannot share screen"})
			return
		}
		h.handleScreenShareState(client, msg.Payload, true)

	case TypeScreenShareStopped:
		h.handleScreenShareState(client, msg.Payload, false)

	case TypeKnockRequest:
		var payload KnockPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handleKnockRequest(client, &payload)
		}

	case TypeKnockDecision:
		if !client.IsHost {
			return
		}
		var payload KnockDecisionPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.handleKnockDecision(client, &payload)
		}

	case TypeBreakoutCreate:
		if !client.IsHost {
			client.SendJSON(TypeError, ErrorPayload{Message: "host privileges required for breakouts"})
			return
		}
		var payload BreakoutCreatePayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.broadcastToRoom(client.RoomCode, "", TypeBreakoutCreate, payload)
		}

	case TypeBreakoutMove:
		if !client.IsHost {
			return
		}
		var payload BreakoutMovePayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.broadcastToRoom(client.RoomCode, "", TypeBreakoutMove, payload)
		}

	case TypeBreakoutEnd:
		if !client.IsHost {
			return
		}
		var payload BreakoutEndPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.broadcastToRoom(client.RoomCode, "", TypeBreakoutEnd, payload)
		}

	case TypeWatermark:
		if !client.IsHost {
			return
		}
		var payload WatermarkPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			h.broadcastToRoom(client.RoomCode, "", TypeWatermark, payload)
		}

	case TypeQualityStats:
		var payload QualityStatsPayload
		if err := json.Unmarshal(msg.Payload, &payload); err == nil {
			if payload.PacketLoss > 5.0 || payload.RTTMs > 300 {
				log.Printf("[QualityAlert] Peer %s in room %s degradation: RTT=%.1fms, Loss=%.1f%%, Bitrate=%.1fkbps",
					client.PeerID, client.RoomCode, payload.RTTMs, payload.PacketLoss, payload.BitrateKbps)
			}
		}

	case TypePing:
		client.SendJSON(TypePong, map[string]string{"status": "ok"})
	}
}

// Unregister cleans up a disconnected client and promotes a new host if needed.
func (h *Hub) Unregister(client *Client) {
	var newHostClient *Client
	roomCode := client.RoomCode
	peerID := client.PeerID
	wasHost := client.IsHost
	projectID := client.ProjectID
	if projectID == "" {
		projectID = client.AuthenticatedPID
	}

	h.mu.Lock()
	if roomCode != "" && peerID != "" {
		if waiting, ok := h.waitingKnockers[roomCode]; ok {
			delete(waiting, peerID)
			if len(waiting) == 0 {
				delete(h.waitingKnockers, roomCode)
			}
		}

		if roomClients, ok := h.rooms[roomCode]; ok {
			delete(roomClients, peerID)
			if len(roomClients) == 0 {
				delete(h.rooms, roomCode)
				delete(h.whiteboardHistory, roomCode)
				delete(h.activePolls, roomCode)
				h.sfu.RemoveRoom(roomCode)
			} else if wasHost {
				for _, remaining := range roomClients {
					remaining.IsHost = true
					newHostClient = remaining
					log.Printf("[WS] Promoted peer %s to host in room %s", remaining.PeerID, roomCode)
					break
				}
			}
		}
	}
	h.mu.Unlock()

	if client.SFUPeer != nil {
		if sfuRoom := client.SFUPeer.Room; sfuRoom != nil {
			sfuRoom.RemovePeer(peerID)
		} else {
			client.SFUPeer.Close()
		}
	}

	if roomCode != "" && peerID != "" {
		h.broadcastToRoom(roomCode, peerID, TypeParticipantLeft, map[string]string{
			"peer_id": peerID,
		})

		if newHostClient != nil {
			h.broadcastToRoom(roomCode, "", "host_changed", map[string]string{
				"host_id": newHostClient.PeerID,
			})
			newHostClient.SendJSON("host_promoted", map[string]bool{"is_host": true})
		}

		log.Printf("[WS] Peer %s left room %s", peerID, roomCode)

		go h.dispatchWebhookForRoom(projectID, "participant.left", map[string]any{
			"room_code": roomCode,
			"peer_id":   peerID,
		})
	}
}

func (h *Hub) broadcastToRoom(roomCode, excludePeerID, msgType string, payload any) {
	h.mu.RLock()
	roomClients, exists := h.rooms[roomCode]
	if !exists {
		h.mu.RUnlock()
		return
	}

	clientsToNotify := make([]*Client, 0, len(roomClients))
	for peerID, client := range roomClients {
		if peerID != excludePeerID {
			clientsToNotify = append(clientsToNotify, client)
		}
	}
	h.mu.RUnlock()

	for _, client := range clientsToNotify {
		client.SendJSON(msgType, payload)
	}
}

// CloseRoom forcefully terminates an active meeting room and evicts all peers.
func (h *Hub) CloseRoom(roomCode string) {
	h.mu.Lock()
	clients := h.rooms[roomCode]
	delete(h.rooms, roomCode)
	delete(h.whiteboardHistory, roomCode)
	delete(h.activePolls, roomCode)
	h.mu.Unlock()

	for _, client := range clients {
		client.SendJSON(TypeHostAction, HostActionPayload{Action: "meeting_ended"})
		if client.Conn != nil {
			_ = client.Conn.Close()
		}
	}
	if h.sfu != nil {
		h.sfu.RemoveRoom(roomCode)
	}
	log.Printf("[Hub] Room %s closed via API, %d participants disconnected", roomCode, len(clients))
}
