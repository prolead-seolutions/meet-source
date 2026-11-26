package entity

import (
	"time"
)

// Project represents a developer or organizational tenant
type Project struct {
	ID           string    `gorm:"primaryKey;size:36" json:"id"`
	OwnerID      string    `gorm:"index;size:36" json:"owner_id,omitempty"`
	Name         string    `gorm:"size:255;not null" json:"name"`
	Organization string    `gorm:"size:255;not null" json:"organization"`
	WebhookURL   string    `gorm:"size:500" json:"webhook_url,omitempty"`
	IsActive     bool      `gorm:"default:true;not null" json:"is_active"`
	CreatedAt    time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime" json:"updated_at"`

	// Relations
	APIKeys []APIKey `gorm:"foreignKey:ProjectID;constraint:OnDelete:CASCADE" json:"api_keys,omitempty"`
	Rooms   []Room   `gorm:"foreignKey:ProjectID;constraint:OnDelete:CASCADE" json:"rooms,omitempty"`
}
