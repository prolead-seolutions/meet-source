package entity

import (
	"time"
)

// RoomCallSession represents a persisted call metrics session for a room.
type RoomCallSession struct {
	ID                    string     `gorm:"primaryKey;size:36" json:"id"`
	RoomCode              string     `gorm:"size:64;index;not null" json:"room_code"`
	StartedAt             time.Time  `gorm:"not null" json:"started_at"`
	EndedAt               *time.Time `json:"ended_at,omitempty"`
	DurationSeconds       int64      `gorm:"default:0" json:"duration_seconds"`
	TotalParticipantsSeen int        `gorm:"default:0" json:"total_participants_seen"`
	CreatedAt             time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt             time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}
