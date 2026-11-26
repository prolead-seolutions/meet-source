package ws

import (
	"context"
	"log"
	"strings"

	"github.com/google/uuid"
)

func (h *Hub) handleKnockRequest(client *Client, payload *KnockPayload) {
	roomCode := strings.ToLower(strings.TrimSpace(payload.RoomCode))
	if roomCode == "" {
		roomCode = client.RoomCode
	}
	if roomCode == "" {
		client.SendJSON(TypeError, ErrorPayload{Message: "room_code required to knock"})
		return
	}
	knockerID := client.PeerID
	if knockerID == "" {
		knockerID = uuid.New().String()
		client.PeerID = knockerID
	}
	client.RoomCode = roomCode
	if strings.TrimSpace(payload.KnockerName) != "" {
		client.DisplayName = strings.TrimSpace(payload.KnockerName)
	} else if client.DisplayName == "" {
		client.DisplayName = "Guest"
	}

	h.mu.Lock()
	if _, ok := h.waitingKnockers[roomCode]; !ok {
		h.waitingKnockers[roomCode] = make(map[string]*Client)
	}
	h.waitingKnockers[roomCode][knockerID] = client
	h.mu.Unlock()

	payload.RoomCode = roomCode
	payload.KnockerID = knockerID
	payload.KnockerName = client.DisplayName
	h.sendToHost(roomCode, TypeKnockRequest, payload)
}

func (h *Hub) handleHostAction(hostClient *Client, payload *HostActionPayload) {
	log.Printf("[WS] Host %s performed action: %s on target %s in room %s",
		hostClient.PeerID, payload.Action, payload.TargetID, hostClient.RoomCode)

	switch payload.Action {
	case "mute_all":
		h.broadcastToRoom(hostClient.RoomCode, hostClient.PeerID, TypeHostAction, payload)

	case "mute_participant":
		if payload.TargetID != "" {
			h.mu.RLock()
			roomClients, exists := h.rooms[hostClient.RoomCode]
			var targetClient *Client
			if exists {
				targetClient = roomClients[payload.TargetID]
			}
			h.mu.RUnlock()

			if targetClient != nil {
				targetClient.SendJSON(TypeHostAction, HostActionPayload{Action: "mute_participant", TargetID: payload.TargetID})
			}
		}

	case "kick_participant":
		if payload.TargetID != "" {
			h.mu.RLock()
			roomClients, exists := h.rooms[hostClient.RoomCode]
			var targetClient *Client
			if exists {
				targetClient = roomClients[payload.TargetID]
			}
			h.mu.RUnlock()

			if targetClient != nil {
				targetClient.SendJSON(TypeHostAction, HostActionPayload{Action: "kicked"})
				_ = targetClient.Conn.Close()
			}
		}

	case "end_meeting":
		h.broadcastToRoom(hostClient.RoomCode, "", TypeHostAction, HostActionPayload{Action: "meeting_ended"})
		h.mu.Lock()
		roomClients := h.rooms[hostClient.RoomCode]
		delete(h.rooms, hostClient.RoomCode)
		delete(h.whiteboardHistory, hostClient.RoomCode)
		delete(h.activePolls, hostClient.RoomCode)
		h.mu.Unlock()

		for _, client := range roomClients {
			_ = client.Conn.Close()
		}
		h.sfu.RemoveRoom(hostClient.RoomCode)

		go func(code string) {
			_ = h.roomUsecase.CloseRoom(context.Background(), code)
		}(hostClient.RoomCode)
	}
}

func (h *Hub) sendToHost(roomCode, msgType string, payload any) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, client := range h.rooms[roomCode] {
		if client.IsHost {
			client.SendJSON(msgType, payload)
			return
		}
	}
}

func (h *Hub) handleKnockDecision(hostClient *Client, payload *KnockDecisionPayload) {
	roomCode := strings.ToLower(strings.TrimSpace(payload.RoomCode))
	if roomCode == "" {
		roomCode = hostClient.RoomCode
	}

	h.mu.Lock()
	var knocker *Client
	if waiting, ok := h.waitingKnockers[roomCode]; ok {
		knocker = waiting[payload.KnockerID]
		delete(waiting, payload.KnockerID)
		if len(waiting) == 0 {
			delete(h.waitingKnockers, roomCode)
		}
	}
	h.mu.Unlock()

	if knocker != nil {
		payload.RoomCode = roomCode
		knocker.SendJSON(TypeKnockDecision, payload)
	}
}
