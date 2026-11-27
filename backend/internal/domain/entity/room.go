package entity

import (
	"time"
)

// Room represents a video conferencing room
type Room struct {
	ID              string    `gorm:"primaryKey;size:36" json:"id"`
	ProjectID       string    `gorm:"size:36;index;not null" json:"project_id"`
	Code            string    `gorm:"size:64;uniqueIndex;not null" json:"code"` // e.g. "pro-xyz-abc"
	Title           string    `gorm:"size:255;not null" json:"title"`
	ParentCode      string    `gorm:"size:64;index" json:"parent_code,omitempty"` // For breakout rooms
	IsActive        bool      `gorm:"default:true;not null" json:"is_active"`
	MaxParticipants int       `gorm:"default:50;not null" json:"max_participants"` // Fix #13
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`
}
