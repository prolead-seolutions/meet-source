package ws

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

func (h *Hub) handleChatMessage(client *Client, payload *ChatMessagePayload) {
	content := strings.TrimSpace(payload.Content)
	if len(content) == 0 {
		return
	}
	if len(content) > 2000 {
		content = content[:2000]
	}
	payload.Content = content
	payload.RoomCode = client.RoomCode
	payload.SenderID = client.PeerID
	payload.SenderName = client.DisplayName
	payload.Timestamp = time.Now().UnixMilli()
	if payload.ID == "" {
		payload.ID = uuid.New().String()
	}

	if h.chatRepo != nil {
		go h.chatRepo.Save(context.Background(), payload.ID, payload.RoomCode,
			payload.SenderID, payload.SenderName, payload.Content, payload.Timestamp)
	}

	h.broadcastToRoom(client.RoomCode, "", TypeChatMessage, payload)
}

func (h *Hub) handleWhiteboard(client *Client, payload *WhiteboardPayload) {
	h.mu.Lock()
	switch payload.Type {
	case "clear":
		h.whiteboardHistory[client.RoomCode] = nil
	case "stroke":
		h.whiteboardHistory[client.RoomCode] = append(h.whiteboardHistory[client.RoomCode], *payload)
	case "share":
		if payload.SharerID == "" {
			payload.SharerID = client.PeerID
		}
		if payload.SharerName == "" {
			payload.SharerName = client.DisplayName
		}
	}
	h.mu.Unlock()
	h.broadcastToRoom(client.RoomCode, client.PeerID, TypeWhiteboard, *payload)
}

func (h *Hub) handlePollCreated(client *Client, payload *PollPayload) {
	payload.CreatorID = client.PeerID
	if payload.ID == "" {
		payload.ID = uuid.New().String()
	}
	h.mu.Lock()
	h.activePolls[client.RoomCode] = payload
	h.mu.Unlock()
	h.broadcastToRoom(client.RoomCode, "", TypePollCreated, *payload)
}

func (h *Hub) handlePollVote(client *Client, payload *PollVotePayload) {
	payload.VoterID = client.PeerID
	h.mu.Lock()
	if poll, ok := h.activePolls[client.RoomCode]; ok && poll.ID == payload.PollID {
		for i := range poll.Options {
			if poll.Options[i].ID == payload.OptionID {
				poll.Options[i].Votes++
				break
			}
		}
	}
	h.mu.Unlock()
	h.broadcastToRoom(client.RoomCode, "", TypePollVote, *payload)
}

func (h *Hub) loadChatHistory(roomCode string, limit int) []ChatMessagePayload {
	if h.chatRepo == nil {
		return nil
	}
	msgs, err := h.chatRepo.Recent(context.Background(), roomCode, limit)
	if err != nil {
		return nil
	}
	out := make([]ChatMessagePayload, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, ChatMessagePayload{
			ID:         m.ID,
			RoomCode:   m.RoomCode,
			SenderID:   m.SenderID,
			SenderName: m.SenderName,
			Content:    m.Content,
			Timestamp:  m.Timestamp,
		})
	}
	return out
}

func (h *Hub) dispatchWebhookForRoom(projectID, eventType string, data any) {
	if projectID == "" || h.webhookDispatcher == nil || h.projectUsecase == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	proj, err := h.projectUsecase.GetProject(ctx, projectID)
	if err == nil && proj != nil && proj.WebhookURL != "" {
		h.webhookDispatcher.Dispatch(proj.WebhookURL, eventType, data)
	}
}
