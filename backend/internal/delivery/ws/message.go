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

	// New AI, Collaboration & Moderation Message Types
	TypeCaption       = "caption"
	TypeKnockRequest  = "knock_request"
	TypeKnockDecision = "knock_decision"
	TypeHostAction    = "host_action"
	TypeWhiteboard    = "whiteboard"
	TypePollCreated   = "poll_created"
	TypePollVote      = "poll_vote"
	TypeHandRaise     = "hand_raise"
	TypeReaction      = "reaction"

	// Screen Share Signaling (stream ID broadcast for reliable remote track routing)
	TypeScreenShareStarted = "screen_share_started"
	TypeScreenShareStopped = "screen_share_stopped"

	// Enterprise Breakouts, Watermarking & Quality Stats
	TypeBreakoutCreate = "breakout_create"
	TypeBreakoutMove   = "breakout_move"
	TypeBreakoutEnd    = "breakout_end"
	TypeWatermark      = "watermark"
	TypeQualityStats   = "quality_stats"
)

type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type JoinPayload struct {
	RoomCode    string `json:"room_code"`
	DisplayName string `json:"display_name"`
	APIKey      string `json:"api_key,omitempty"`
	Token       string `json:"token,omitempty"` // Participant signed token (Fix: Token auth)
	IsHost      bool   `json:"is_host,omitempty"`
}

type ParticipantInfo struct {
	ID              string `json:"id"`
	DisplayName     string `json:"display_name"`
	IsAudioMuted    bool   `json:"is_audio_muted"`
	IsVideoMuted    bool   `json:"is_video_muted"`
	IsScreenSharing bool   `json:"is_screen_sharing"`
	IsHost          bool   `json:"is_host"`
}

type RoomJoinedPayload struct {
	PeerID            string               `json:"peer_id"`
	RoomCode          string               `json:"room_code"`
	DisplayName       string               `json:"display_name"`
	IsHost            bool                 `json:"is_host"`
	Participants      []ParticipantInfo    `json:"participants"`
	ChatHistory       []ChatMessagePayload `json:"chat_history"` // Fix #11
	WhiteboardHistory []WhiteboardPayload  `json:"whiteboard_history,omitempty"` // Fix #15
	ActivePoll        *PollPayload         `json:"active_poll,omitempty"`        // Fix #15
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

// Live Closed Captions
type CaptionPayload struct {
	SpeakerID   string `json:"speaker_id"`
	SpeakerName string `json:"speaker_name"`
	Text        string `json:"text"`
	IsFinal     bool   `json:"is_final"`
	Timestamp   int64  `json:"timestamp"`
}

// Host Moderation Actions
type HostActionPayload struct {
	Action   string `json:"action"` // "mute_all", "kick_participant", "end_meeting"
	TargetID string `json:"target_id,omitempty"`
}

// Whiteboard Sync
type WhiteboardPayload struct {
	Type       string  `json:"type"` // "stroke", "clear", "share"
	PrevX      float64 `json:"prev_x,omitempty"`
	PrevY      float64 `json:"prev_y,omitempty"`
	CurrX      float64 `json:"curr_x,omitempty"`
	CurrY      float64 `json:"curr_y,omitempty"`
	Color      string  `json:"color,omitempty"`
	Width      float64 `json:"width,omitempty"`
	IsEraser   bool    `json:"is_eraser,omitempty"`
	IsSharing  bool    `json:"is_sharing,omitempty"`
	SharerID   string  `json:"sharer_id,omitempty"`
	SharerName string  `json:"sharer_name,omitempty"`
}

func (w *WhiteboardPayload) UnmarshalJSON(data []byte) error {
	type Alias WhiteboardPayload
	aux := struct {
		*Alias
		FromX    *float64 `json:"fromX"`
		FromY    *float64 `json:"fromY"`
		ToX      *float64 `json:"toX"`
		ToY      *float64 `json:"toY"`
		PrevXAlt *float64 `json:"prevX"`
		PrevYAlt *float64 `json:"prevY"`
		CurrXAlt *float64 `json:"currX"`
		CurrYAlt *float64 `json:"currY"`
		Size     *float64 `json:"size"`
		IsSharingAlt *bool `json:"isSharing"`
		SharerIdAlt *string `json:"sharerId"`
		SharerNameAlt *string `json:"sharerName"`
	}{
		Alias: (*Alias)(w),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.FromX != nil && w.PrevX == 0 {
		w.PrevX = *aux.FromX
	}
	if aux.PrevXAlt != nil && w.PrevX == 0 {
		w.PrevX = *aux.PrevXAlt
	}
	if aux.FromY != nil && w.PrevY == 0 {
		w.PrevY = *aux.FromY
	}
	if aux.PrevYAlt != nil && w.PrevY == 0 {
		w.PrevY = *aux.PrevYAlt
	}
	if aux.ToX != nil && w.CurrX == 0 {
		w.CurrX = *aux.ToX
	}
	if aux.CurrXAlt != nil && w.CurrX == 0 {
		w.CurrX = *aux.CurrXAlt
	}
	if aux.ToY != nil && w.CurrY == 0 {
		w.CurrY = *aux.ToY
	}
	if aux.CurrYAlt != nil && w.CurrY == 0 {
		w.CurrY = *aux.CurrYAlt
	}
	if aux.Size != nil && w.Width == 0 {
		w.Width = *aux.Size
	}
	if aux.IsSharingAlt != nil {
		w.IsSharing = *aux.IsSharingAlt
	}
	if aux.SharerIdAlt != nil && w.SharerID == "" {
		w.SharerID = *aux.SharerIdAlt
	}
	if aux.SharerNameAlt != nil && w.SharerName == "" {
		w.SharerName = *aux.SharerNameAlt
	}
	if w.Type == "" {
		w.Type = "stroke"
	}
	return nil
}

// Live In-Call Polls
type PollOption struct {
	ID    int    `json:"id"`
	Text  string `json:"text"`
	Votes int    `json:"votes"`
}

type PollPayload struct {
	ID        string       `json:"id"`
	Question  string       `json:"question"`
	Options   []PollOption `json:"options"`
	CreatorID string       `json:"creator_id"`
}

type PollVotePayload struct {
	PollID   string `json:"poll_id"`
	OptionID int    `json:"option_id"`
	VoterID  string `json:"voter_id"`
}

// KnockPayload is sent by a participant requesting to join a locked room. Fix #20.
type KnockPayload struct {
	RoomCode    string `json:"room_code"`
	KnockerID   string `json:"knocker_id"`
	KnockerName string `json:"knocker_name"`
	Message     string `json:"message,omitempty"`
}

// KnockDecisionPayload is sent by the host to approve or deny a knock. Fix #20.
type KnockDecisionPayload struct {
	RoomCode  string `json:"room_code,omitempty"`
	KnockerID string `json:"knocker_id"`
	Approved  bool   `json:"approved"`
}

// HandRaisePayload broadcasts participant hand raise status
type HandRaisePayload struct {
	PeerID     string `json:"peer_id"`
	SenderName string `json:"sender_name,omitempty"`
	Raised     bool   `json:"raised"`
}

// ReactionPayload broadcasts in-call floating emoji reactions
type ReactionPayload struct {
	PeerID     string `json:"peer_id"`
	SenderName string `json:"sender_name,omitempty"`
	Emoji      string `json:"emoji"`
}

type BreakoutCreatePayload struct {
	Rooms []string `json:"rooms"` // Child room codes/titles
}

type BreakoutMovePayload struct {
	TargetRoomCode string `json:"target_room_code"`
	ParticipantID  string `json:"participant_id"`
}

type BreakoutEndPayload struct {
	MainRoomCode string `json:"main_room_code"`
}

type WatermarkPayload struct {
	Enabled bool   `json:"enabled"`
	Text    string `json:"text,omitempty"`
}

type QualityStatsPayload struct {
	RTTMs       float64 `json:"rtt_ms"`
	PacketLoss  float64 `json:"packet_loss"`
	BitrateKbps float64 `json:"bitrate_kbps"`
	Resolution  string  `json:"resolution,omitempty"`
}
