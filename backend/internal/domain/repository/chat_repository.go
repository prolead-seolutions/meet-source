package repository

import (
	"context"

	"prolead-meet/backend/internal/domain/entity"
)

// ChatRepository defines the storage interface for meeting chat history. Fix #11.
type ChatRepository interface {
	Save(ctx context.Context, id, roomCode, senderID, senderName, content string, timestamp int64) error
	Recent(ctx context.Context, roomCode string, limit int) ([]entity.ChatMessage, error)
}
