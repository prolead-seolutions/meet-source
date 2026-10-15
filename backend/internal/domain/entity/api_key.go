package entity

import (
	"time"
)

// APIKey represents a cryptographically verified access key for a project
type APIKey struct {
	ID         string     `gorm:"primaryKey;size:36" json:"id"`
	ProjectID  string     `gorm:"size:36;index;not null" json:"project_id"`
	Name       string     `gorm:"size:255;not null" json:"name"`
	KeyPrefix  string     `gorm:"size:64;not null" json:"key_prefix"` // e.g. "plk_live_ab12..."
	KeyHash    string     `gorm:"size:64;uniqueIndex;not null" json:"-"`
	Role       string     `gorm:"size:50;default:'admin';not null" json:"role"` // admin, room_creator, participant
	IsActive   bool       `gorm:"default:true;not null" json:"is_active"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `gorm:"autoCreateTime" json:"created_at"`
}
