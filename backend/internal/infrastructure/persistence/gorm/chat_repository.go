package gorm

import (
	"context"

	"gorm.io/gorm"

	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/domain/repository"
)

type chatRepository struct {
	db *gorm.DB
}

// NewChatRepository creates a new ChatRepository backed by GORM.
func NewChatRepository(db *gorm.DB) repository.ChatRepository {
	return &chatRepository{db: db}
}

func (r *chatRepository) Save(ctx context.Context, id, roomCode, senderID, senderName, content string, timestamp int64) error {
	msg := entity.ChatMessage{
		ID:         id,
		RoomCode:   roomCode,
		SenderID:   senderID,
		SenderName: senderName,
		Content:    content,
		Timestamp:  timestamp,
	}
	return r.db.WithContext(ctx).Create(&msg).Error
}

func (r *chatRepository) Recent(ctx context.Context, roomCode string, limit int) ([]entity.ChatMessage, error) {
	var messages []entity.ChatMessage
	err := r.db.WithContext(ctx).
		Where("room_code = ?", roomCode).
		Order("timestamp asc").
		Limit(limit).
		Find(&messages).Error
	if err != nil {
		return nil, err
	}
	return messages, nil
}
