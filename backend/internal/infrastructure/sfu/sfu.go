package sfu

import (
	"fmt"
	"sync"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/webrtc/v4"
)

// SFU manages real-time WebRTC audio/video/screen routing across rooms
type SFU struct {
	api   *webrtc.API
	rooms map[string]*Room
	mu    sync.RWMutex
}

func NewSFU() (*SFU, error) {
	mediaEngine := &webrtc.MediaEngine{}

	// Register Opus audio codec
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeOpus,
			ClockRate:    48000,
			Channels:     2,
			SDPFmtpLine:  "minptime=10;useinbandfec=1",
			RTCPFeedback: nil,
		},
		PayloadType: 111,
	}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, fmt.Errorf("register opus: %w", err)
	}

	// Video RTCP feedback with Google REMB, NACK, FIR, and PLI
	videoRTCPFeedback := []webrtc.RTCPFeedback{
		{Type: "goog-remb", Parameter: ""},
		{Type: "ccm", Parameter: "fir"},
		{Type: "nack", Parameter: ""},
		{Type: "nack", Parameter: "pli"},
		{Type: "transport-cc", Parameter: ""},
	}

	// Register VP8 video codec
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeVP8,
			ClockRate:    90000,
			Channels:     0,
			SDPFmtpLine:  "",
			RTCPFeedback: videoRTCPFeedback,
		},
		PayloadType: 96,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, fmt.Errorf("register vp8: %w", err)
	}

	// Register H264 video codec
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeH264,
			ClockRate:    90000,
			Channels:     0,
			SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
			RTCPFeedback: videoRTCPFeedback,
		},
		PayloadType: 102,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, fmt.Errorf("register h264: %w", err)
	}

	// Register RTP Header Extensions (TWCC, Audio Level, Mid, RID for Simulcast)
	for _, ext := range []string{
		"http://www.ietf.org/id/draft-holmer-rmcat-transport-wide-cc-extensions-01",
		"urn:ietf:params:rtp-hdrext:ssrc-audio-level",
		"urn:ietf:params:rtp-hdrext:sdes:mid",
		"urn:ietf:params:rtp-hdrext:sdes:rtp-stream-id",
	} {
		if err := mediaEngine.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: ext}, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, err
		}
	}

	interceptorRegistry := &interceptor.Registry{}

	// Add TWCC responder for bandwidth estimation & congestion control
	twccResponder, err := twcc.NewSenderInterceptor()
	if err == nil {
		interceptorRegistry.Add(twccResponder)
	}

	// Add NACK interceptor for packet loss recovery
	nackGenerator, err := nack.NewGeneratorInterceptor()
	if err == nil {
		interceptorRegistry.Add(nackGenerator)
	}

	if err := webrtc.RegisterDefaultInterceptors(mediaEngine, interceptorRegistry); err != nil {
		return nil, fmt.Errorf("register default interceptors: %w", err)
	}

	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(mediaEngine),
		webrtc.WithInterceptorRegistry(interceptorRegistry),
	)

	return &SFU{
		api:   api,
		rooms: make(map[string]*Room),
	}, nil
}

// GetOrCreateRoom returns the SFU room instance for a given room code
func (s *SFU) GetOrCreateRoom(roomCode string) *Room {
	s.mu.Lock()
	defer s.mu.Unlock()

	room, exists := s.rooms[roomCode]
	if !exists {
		room = NewRoom(roomCode, s.api)
		s.rooms[roomCode] = room
	}
	return room
}

// RemoveRoom cleans up an empty room
func (s *SFU) RemoveRoom(roomCode string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if room, exists := s.rooms[roomCode]; exists {
		room.Close()
		delete(s.rooms, roomCode)
	}
}

// CreatePeerConnection creates a new WebRTC PeerConnection with default STUN config
func (s *SFU) CreatePeerConnection() (*webrtc.PeerConnection, error) {
	config := webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{
				URLs: []string{
					"stun:stun.l.google.com:19302",
					"stun:stun1.l.google.com:19302",
				},
			},
		},
	}
	return s.api.NewPeerConnection(config)
}
