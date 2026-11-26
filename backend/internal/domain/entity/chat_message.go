package entity

import (
	"time"
)

// ChatMessage represents a persisted in-call chat message. Fix #11.
type ChatMessage struct {
	ID         string    `gorm:"primaryKey;size:36" json:"id"`
	RoomCode   string    `gorm:"size:64;index;not null" json:"room_code"`
	SenderID   string    `gorm:"size:36;not null" json:"sender_id"`
	SenderName string    `gorm:"size:255;not null" json:"sender_name"`
	Content    string    `gorm:"type:text;not null" json:"content"`
	Timestamp  int64     `gorm:"not null" json:"timestamp"`
	CreatedAt  time.Time `gorm:"autoCreateTime" json:"created_at"`
}
