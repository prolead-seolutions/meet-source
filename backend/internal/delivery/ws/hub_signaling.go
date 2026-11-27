package ws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pion/webrtc/v4"

	"prolead-meet/backend/internal/infrastructure/logger"
	"prolead-meet/backend/internal/infrastructure/sfu"
)

func (h *Hub) handleJoin(client *Client, payload *JoinPayload) {
	roomCode := strings.ToLower(strings.TrimSpace(payload.RoomCode))
	if roomCode == "" {
		client.SendJSON(TypeError, ErrorPayload{Message: "room_code is required"})
		return
	}

	ctx := context.Background()

	projectID := client.AuthenticatedPID
	if payload.Token != "" && client.TokenClaims == nil && h.tokenUsecase != nil {
		if claims, err := h.tokenUsecase.ValidateToken(ctx, payload.Token); err == nil {
			client.TokenClaims = claims
			client.IsListener = claims.Role == "listener"
			if projectID == "" {
				projectID = claims.ProjectID
				client.AuthenticatedPID = projectID
			}
		} else {
			client.SendJSON(TypeError, ErrorPayload{Message: "invalid or expired participant token"})
			return
		}
	}

	if client.TokenClaims != nil && client.TokenClaims.RoomCode != "" && client.TokenClaims.RoomCode != roomCode {
		client.SendJSON(TypeError, ErrorPayload{Message: "token is not valid for this room"})
		return
	}

	if payload.APIKey != "" && projectID == "" {
		if apiKey, err := h.apiKeyUsecase.ValidateKey(ctx, payload.APIKey); err == nil {
			projectID = apiKey.ProjectID
			client.AuthenticatedPID = projectID
		}
	}

	room, err := h.roomUsecase.GetRoomByCode(ctx, roomCode)
	if err != nil {
		if projectID == "" {
			client.SendJSON(TypeError, ErrorPayload{Message: "room not found; provide a valid api_key to create rooms"})
			return
		}
		room, err = h.roomUsecase.CreateRoom(ctx, projectID, "Instant Meeting", roomCode)
		if err != nil {
			client.SendJSON(TypeError, ErrorPayload{Message: "unable to create room: " + err.Error()})
			return
		}
	}

	maxParticipants := room.MaxParticipants
	if maxParticipants <= 0 {
		maxParticipants = 50
	}
	h.mu.RLock()
	currentCount := len(h.rooms[roomCode])
	h.mu.RUnlock()
	if currentCount >= maxParticipants {
		client.SendJSON(TypeError, ErrorPayload{Message: "room is at capacity"})
		return
	}

	peerID := uuid.New().String()
	displayName := strings.TrimSpace(payload.DisplayName)
	if client.TokenClaims != nil && client.TokenClaims.Name != "" {
		if displayName == "" || displayName == "Participant" {
			displayName = client.TokenClaims.Name
		}
	}
	if displayName == "" {
		displayName = "Participant"
	} else if len(displayName) > 60 {
		displayName = displayName[:60]
	}

	h.mu.RLock()
	roomEmpty := len(h.rooms[roomCode]) == 0
	h.mu.RUnlock()
	isHost := !client.IsListener && (roomEmpty || (payload.IsHost && client.AuthenticatedPID != ""))
	if client.TokenClaims != nil && client.TokenClaims.Role == "host" {
		isHost = true
	}

	pc, err := h.sfu.CreatePeerConnection()
	if err != nil {
		log.Printf("[WS] PeerConnection creation error: %v", err)
		client.SendJSON(TypeError, ErrorPayload{Message: "webrtc peer creation failed"})
		return
	}

	sfuRoom := h.sfu.GetOrCreateRoom(roomCode, maxParticipants)
	sfuPeer := sfu.NewPeer(peerID, displayName, roomCode, pc, sfuRoom)
	sfuPeer.IsListener = client.IsListener

	sfuPeer.OnNegotiationNeeded = func(offer webrtc.SessionDescription) {
		client.SendJSON(TypeOffer, SDPPayload{SDP: offer})
	}

	pc.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		client.SendJSON(TypeCandidate, CandidatePayload{Candidate: candidate.ToJSON()})
	})

	client.PeerID = peerID
	client.RoomCode = roomCode
	client.DisplayName = displayName
	client.SFUPeer = sfuPeer
	client.IsHost = isHost
	client.ProjectID = room.ProjectID
	client.JoinedAt = time.Now().UTC()

	if !sfuRoom.AddPeer(sfuPeer) {
		_ = pc.Close()
		client.SendJSON(TypeError, ErrorPayload{Message: "room is at capacity"})
		return
	}

	h.mu.Lock()
	if _, ok := h.rooms[roomCode]; !ok {
		h.rooms[roomCode] = make(map[string]*Client)
	}
	h.rooms[roomCode][peerID] = client

	// Track call start time & participant entry
	if _, ok := h.roomSessions[roomCode]; !ok {
		h.roomSessions[roomCode] = &RoomCallSession{
			StartedAt:    client.JoinedAt,
			Participants: make(map[string]*ParticipantTimeRecord),
		}
	} else if h.roomSessions[roomCode].StartedAt.IsZero() || h.roomSessions[roomCode].EndedAt != nil {
		// New call session for this room
		h.roomSessions[roomCode].StartedAt = client.JoinedAt
		h.roomSessions[roomCode].EndedAt = nil
	}
	participantRole := "speaker"
	if isHost {
		participantRole = "host"
	}
	h.roomSessions[roomCode].Participants[peerID] = &ParticipantTimeRecord{
		PeerID:            peerID,
		DisplayName:       displayName,
		Role:              participantRole,
		JoinedAt:          client.JoinedAt,
		DurationSeconds:   0,
		DurationFormatted: "0s",
		IsOnline:          true,
	}

	existingParticipants := make([]ParticipantInfo, 0, len(h.rooms[roomCode])-1)
	for id, otherClient := range h.rooms[roomCode] {
		if id != peerID {
			existingParticipants = append(existingParticipants, ParticipantInfo{
				ID:              otherClient.PeerID,
				DisplayName:     otherClient.DisplayName,
				IsAudioMuted:    otherClient.IsAudioMuted,
				IsVideoMuted:    otherClient.IsVideoMuted,
				IsScreenSharing: otherClient.IsScreenSharing,
				IsHost:          otherClient.IsHost,
			})
		}
	}

	wbHistory := h.whiteboardHistory[roomCode]
	activePoll := h.activePolls[roomCode]
	h.mu.Unlock()

	recentChat := h.loadChatHistory(roomCode, 50)

	client.SendJSON(TypeRoomJoined, RoomJoinedPayload{
		PeerID:            peerID,
		RoomCode:          roomCode,
		DisplayName:       displayName,
		IsHost:            isHost,
		Participants:      existingParticipants,
		ChatHistory:       recentChat,
		WhiteboardHistory: wbHistory,
		ActivePoll:        activePoll,
	})

	h.broadcastToRoom(roomCode, peerID, TypeParticipantJoined, ParticipantInfo{
		ID:              peerID,
		DisplayName:     displayName,
		IsAudioMuted:    client.IsAudioMuted,
		IsVideoMuted:    client.IsVideoMuted,
		IsScreenSharing: client.IsScreenSharing,
		IsHost:          isHost,
	})

	log.Printf("[WS] Peer %s (%s) joined room %s [host=%v listener=%v]", peerID, displayName, roomCode, isHost, client.IsListener)
	logger.Default().Info(fmt.Sprintf("Participant %s (%s) joined room %s", peerID, displayName, roomCode), map[string]interface{}{
		"room_code":    roomCode,
		"peer_id":      peerID,
		"display_name": displayName,
		"is_host":      isHost,
		"is_listener":  client.IsListener,
		"project_id":   room.ProjectID,
	})

	go h.dispatchWebhookForRoom(room.ProjectID, "participant.joined", map[string]any{
		"room_code":    roomCode,
		"peer_id":      peerID,
		"display_name": displayName,
		"is_host":      isHost,
	})
}

func (h *Hub) handleOffer(client *Client, payload *SDPPayload) {
	if client.SFUPeer == nil || client.SFUPeer.PC == nil {
		return
	}

	pc := client.SFUPeer.PC
	wasHandshakeComplete := client.SFUPeer.IsHandshakeComplete()

	if pc.SignalingState() != webrtc.SignalingStateStable {
		log.Printf("[WS] Offer collision for %s (SFU state: %s) — deferring client offer; SFU renegotiation takes precedence",
			client.PeerID, pc.SignalingState())
		return
	}

	if err := pc.SetRemoteDescription(payload.SDP); err != nil {
		log.Printf("[WS] SetRemoteDescription error for %s: %v", client.PeerID, err)
		return
	}

	client.drainPendingCandidates()

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		log.Printf("[WS] CreateAnswer error for %s: %v", client.PeerID, err)
		return
	}

	if err := pc.SetLocalDescription(answer); err != nil {
		log.Printf("[WS] SetLocalDescription error for %s: %v", client.PeerID, err)
		return
	}

	client.SendJSON(TypeAnswer, SDPPayload{SDP: answer})
	client.SFUPeer.SetHandshakeComplete()

	if !wasHandshakeComplete && client.SFUPeer.Room != nil {
		subscribed := client.SFUPeer.Room.SubscribePeerToExistingTracks(client.SFUPeer)
		if subscribed > 0 || client.SFUPeer.NeedsRenegotiation() {
			client.SFUPeer.Renegotiate()
		}
	} else if client.SFUPeer.NeedsRenegotiation() {
		client.SFUPeer.Renegotiate()
	}
}

func (h *Hub) handleAnswer(client *Client, payload *SDPPayload) {
	if client.SFUPeer == nil || client.SFUPeer.PC == nil {
		return
	}

	pc := client.SFUPeer.PC
	if err := pc.SetRemoteDescription(payload.SDP); err != nil {
		log.Printf("[WS] SetRemoteDescription (answer) error for %s: %v", client.PeerID, err)
		return
	}

	client.drainPendingCandidates()

	if client.SFUPeer.NeedsRenegotiation() {
		client.SFUPeer.Renegotiate()
	}
}

func (h *Hub) handleCandidate(client *Client, payload *CandidatePayload) {
	if client.SFUPeer == nil || client.SFUPeer.PC == nil {
		return
	}

	pc := client.SFUPeer.PC
	if pc.RemoteDescription() == nil {
		client.bufferCandidate(payload.Candidate)
		return
	}

	if err := pc.AddICECandidate(payload.Candidate); err != nil {
		log.Printf("[WS] AddICECandidate error for %s: %v", client.PeerID, err)
	}
}

func (h *Hub) handleMediaState(client *Client, payload *MediaStatePayload) {
	if client.IsListener {
		payload.IsAudioMuted = true
		payload.IsVideoMuted = true
		payload.IsScreenSharing = false
	}
	client.IsAudioMuted = payload.IsAudioMuted
	client.IsVideoMuted = payload.IsVideoMuted
	client.IsScreenSharing = payload.IsScreenSharing

	if client.SFUPeer != nil {
		client.SFUPeer.IsAudioMuted = payload.IsAudioMuted
		client.SFUPeer.IsVideoMuted = payload.IsVideoMuted
		client.SFUPeer.IsScreenSharing = payload.IsScreenSharing
	}

	payload.PeerID = client.PeerID
	h.broadcastToRoom(client.RoomCode, client.PeerID, TypeMediaState, payload)
}

func (h *Hub) handleScreenShareState(client *Client, rawPayload json.RawMessage, started bool) {
	var payload map[string]any
	if err := json.Unmarshal(rawPayload, &payload); err != nil {
		return
	}
	if payload["peer_id"] == nil || payload["peer_id"] == "" {
		payload["peer_id"] = client.PeerID
	}
	client.IsScreenSharing = started
	if client.SFUPeer != nil {
		client.SFUPeer.IsScreenSharing = started
	}
	if started {
		log.Printf("[WS] Peer %s broadcasting screen share start, streamId=%v", client.PeerID, payload["stream_id"])
		h.broadcastToRoom(client.RoomCode, client.PeerID, TypeScreenShareStarted, payload)
	} else {
		log.Printf("[WS] Peer %s broadcasting screen share stop", client.PeerID)
		h.broadcastToRoom(client.RoomCode, client.PeerID, TypeScreenShareStopped, payload)
	}
}
