package entity

import "time"

// Participant represents a live caller in a meeting room session
type Participant struct {
	ID              string    `json:"id"`
	RoomCode        string    `json:"room_code"`
	DisplayName     string    `json:"display_name"`
	IsAudioMuted    bool      `json:"is_audio_muted"`
	IsVideoMuted    bool      `json:"is_video_muted"`
	IsScreenSharing bool      `json:"is_screen_sharing"`
	JoinedAt        time.Time `json:"joined_at"`
}

// ChatMessage represents a live message exchanged in a room
type ChatMessage struct {
	ID         string `json:"id"`
	RoomCode   string `json:"room_code"`
	SenderID   string `json:"sender_id"`
	SenderName string `json:"sender_name"`
	Content    string `json:"content"`
	Timestamp  int64  `json:"timestamp"`
}
