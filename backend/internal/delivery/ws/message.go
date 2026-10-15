package ws

import (
	"encoding/json"

	"github.com/pion/webrtc/v4"
)

const (
	TypeJoin              = "join"
	TypeRoomJoined        = "room_joined"
	TypeOffer             = "offer"
	TypeAnswer            = "answer"
	TypeCandidate         = "candidate"
	TypeParticipantJoined = "participant_joined"
	TypeParticipantLeft   = "participant_left"
	TypeMediaState        = "media_state"
	TypeChatMessage       = "chat_message"
	TypePing              = "ping"
	TypePong              = "pong"
	TypeError             = "error"
)

type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type JoinPayload struct {
	RoomCode    string `json:"room_code"`
	DisplayName string `json:"display_name"`
	APIKey      string `json:"api_key,omitempty"`
}

type ParticipantInfo struct {
	ID              string `json:"id"`
	DisplayName     string `json:"display_name"`
	IsAudioMuted    bool   `json:"is_audio_muted"`
	IsVideoMuted    bool   `json:"is_video_muted"`
	IsScreenSharing bool   `json:"is_screen_sharing"`
}

type RoomJoinedPayload struct {
	PeerID       string            `json:"peer_id"`
	RoomCode     string            `json:"room_code"`
	DisplayName  string            `json:"display_name"`
	Participants []ParticipantInfo `json:"participants"`
}

type SDPPayload struct {
	SDP webrtc.SessionDescription `json:"sdp"`
}

type CandidatePayload struct {
	Candidate webrtc.ICECandidateInit `json:"candidate"`
}

type MediaStatePayload struct {
	PeerID          string `json:"peer_id,omitempty"`
	IsAudioMuted    bool   `json:"is_audio_muted"`
	IsVideoMuted    bool   `json:"is_video_muted"`
	IsScreenSharing bool   `json:"is_screen_sharing"`
}

type ChatMessagePayload struct {
	ID         string `json:"id"`
	RoomCode   string `json:"room_code"`
	SenderID   string `json:"sender_id"`
	SenderName string `json:"sender_name"`
	Content    string `json:"content"`
	Timestamp  int64  `json:"timestamp"`
}

type ErrorPayload struct {
	Message string `json:"message"`
}
