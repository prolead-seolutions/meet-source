package ws

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"golang.org/x/time/rate"

	"prolead-meet/backend/internal/infrastructure/sfu"
	"prolead-meet/backend/internal/usecase"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 20 * time.Second
	pingPeriod     = 15 * time.Second
	maxMessageSize = 512 * 1024 // 512 KB
)

type Client struct {
	Hub         *Hub
	Conn        *websocket.Conn
	Send        chan []byte // Fix #15: normal messages
	SendPrio    chan []byte // Fix #15: priority channel for signaling (offer/answer/candidate)
	PeerID      string
	RoomCode    string
	DisplayName string
	JoinedAt    time.Time
	SFUPeer          *sfu.Peer
	IsHost           bool // Fix #2
	IsListener       bool
	AuthenticatedPID string // Fix #1/#4: project from validated API key
	ProjectID   string // Gap #5: room's project ID for webhooks
	TokenClaims *usecase.ParticipantClaims

	IsAudioMuted    bool
	IsVideoMuted    bool
	IsScreenSharing bool

	// Fix #7: buffer ICE candidates until remote description is set
	pendingCandidates []webrtc.ICECandidateInit
	candidateMu       sync.Mutex

	// Fix #10: per-client rate limiter
	rateLimiter *rate.Limiter

	mu sync.Mutex
}

func (c *Client) ReadPump() {
	defer func() {
		c.Hub.Unregister(c)
		_ = c.Conn.Close()
	}()

	c.Conn.SetReadLimit(maxMessageSize)
	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, rawMsg, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("[WS] Read error for client %s: %v", c.PeerID, err)
			}
			break
		}

		var msg Message
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			log.Printf("[WS] JSON decode error: %v", err)
			continue
		}

		c.Hub.HandleMessage(c, &msg)
	}
}

// WritePump — Fix #22: each message sent in its own WebSocket frame.
// Fix #15 / Phase 3 Gap 2: Priority channel is prioritized without blocking normal queue or ping timer.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.Conn.Close()
	}()

	for {
		// Non-blocking priority drain first
		select {
		case msg, ok := <-c.SendPrio:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
			continue
		default:
		}

		// Blocking wait on either priority channel, normal channel, or ping timer
		select {
		case msg, ok := <-c.SendPrio:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case msg, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// SendJSON — Fix #15: signaling messages (offer/answer/candidate) go to priority channel.
func (c *Client) SendJSON(msgType string, payload any) {
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		log.Printf("[WS] Failed to marshal payload: %v", err)
		return
	}

	envelope := Message{
		Type:    msgType,
		Payload: rawPayload,
	}

	bytes, err := json.Marshal(envelope)
	if err != nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Fix #15: route signaling messages to high-priority channel
	isPriority := msgType == TypeOffer || msgType == TypeAnswer || msgType == TypeCandidate

	if isPriority {
		select {
		case c.SendPrio <- bytes:
		default:
			// Fix #15: close connection rather than silently drop critical signaling
			log.Printf("[WS] Priority buffer full for peer %s (%s), closing connection", c.PeerID, msgType)
			_ = c.Conn.Close()
		}
	} else {
		select {
		case c.Send <- bytes:
		default:
			log.Printf("[WS] Send buffer full for peer %s, dropping non-critical message (%s)", c.PeerID, msgType)
		}
	}
}

// bufferCandidate stores an ICE candidate for later processing. Fix #7.
func (c *Client) bufferCandidate(candidate webrtc.ICECandidateInit) {
	c.candidateMu.Lock()
	defer c.candidateMu.Unlock()
	c.pendingCandidates = append(c.pendingCandidates, candidate)
	log.Printf("[WS] Buffered ICE candidate for peer %s (total=%d)", c.PeerID, len(c.pendingCandidates))
}

// drainPendingCandidates applies all buffered ICE candidates. Fix #7.
func (c *Client) drainPendingCandidates() {
	c.candidateMu.Lock()
	pending := c.pendingCandidates
	c.pendingCandidates = nil
	c.candidateMu.Unlock()

	if len(pending) == 0 || c.SFUPeer == nil || c.SFUPeer.PC == nil {
		return
	}

	log.Printf("[WS] Draining %d buffered ICE candidates for peer %s", len(pending), c.PeerID)
	for _, candidate := range pending {
		if err := c.SFUPeer.PC.AddICECandidate(candidate); err != nil {
			log.Printf("[WS] AddICECandidate (buffered) error for %s: %v", c.PeerID, err)
		}
	}
}
