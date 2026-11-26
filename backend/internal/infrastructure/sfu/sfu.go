package sfu

import (
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"sync"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/webrtc/v4"
)

// SettingEngine is stored so CreatePeerConnection can use it
type SFU struct {
	api     *webrtc.API
	roomsv  map[string]*Room
	mu      sync.RWMutex
	settings *webrtc.SettingEngine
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

	// Video RTCP feedback with Google REMB, NACK, FIR, PLI, and TWCC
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
			RTCPFeedback: videoRTCPFeedback,
		},
		PayloadType: 96,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, fmt.Errorf("register vp8: %w", err)
	}

	// Fix #18: Register VP9 video codec for better compression at lower bandwidth
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeVP9,
			ClockRate:    90000,
			SDPFmtpLine:  "profile-id=0",
			RTCPFeedback: videoRTCPFeedback,
		},
		PayloadType: 98,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		// VP9 not critical — log and continue
		fmt.Printf("[SFU] VP9 registration warning: %v\n", err)
	}

	// Register H264 video codec
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeH264,
			ClockRate:    90000,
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
		// Register for both audio and video where applicable
		_ = mediaEngine.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: ext}, webrtc.RTPCodecTypeVideo)
		_ = mediaEngine.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: ext}, webrtc.RTPCodecTypeAudio)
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

	settingEngine := webrtc.SettingEngine{}

	// For localhost / dev: gather loopback candidates so ICE works without STUN.
	// In production set PUBLIC_IP env var to your server's public IP.
	publicIP := os.Getenv("PUBLIC_IP")
	if publicIP != "" {
		settingEngine.SetNAT1To1IPs([]string{publicIP}, webrtc.ICECandidateTypeHost)
	} else {
		// Gather loopback + local network candidates (works for localhost dev)
		settingEngine.SetNetworkTypes([]webrtc.NetworkType{
			webrtc.NetworkTypeUDP4,
			webrtc.NetworkTypeTCP4,
		})
	}

	// Ephemeral UDP port range for media forwarding (matches Docker Compose 50000-50100)
	portMin := uint16(50000)
	portMax := uint16(50100)
	if minStr := os.Getenv("UDP_PORT_MIN"); minStr != "" {
		if val, err := strconv.ParseUint(minStr, 10, 16); err == nil {
			portMin = uint16(val)
		}
	}
	if maxStr := os.Getenv("UDP_PORT_MAX"); maxStr != "" {
		if val, err := strconv.ParseUint(maxStr, 10, 16); err == nil {
			portMax = uint16(val)
		}
	}
	if portMin > 0 && portMax >= portMin {
		if err := settingEngine.SetEphemeralUDPPortRange(portMin, portMax); err != nil {
			log.Printf("[SFU] Warning: failed to set ephemeral UDP port range (%d-%d): %v", portMin, portMax, err)
		} else {
			log.Printf("[SFU] Configured ephemeral UDP media port range: %d-%d", portMin, portMax)
		}
	}

	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(mediaEngine),
		webrtc.WithInterceptorRegistry(interceptorRegistry),
		webrtc.WithSettingEngine(settingEngine),
	)

	return &SFU{
		api:      api,
		roomsv:   make(map[string]*Room),
		settings: &settingEngine,
	}, nil
}

// GetOrCreateRoom returns the SFU room instance for a given room code
func (s *SFU) GetOrCreateRoom(roomCode string, maxParticipants int) *Room {
	s.mu.Lock()
	defer s.mu.Unlock()

	room, exists := s.roomsv[roomCode]
	if !exists {
		room = NewRoom(roomCode, s.api)
		if maxParticipants > 0 {
			room.MaxParticipants = maxParticipants
		}
		s.roomsv[roomCode] = room
	}
	return room
}

// RemoveRoom cleans up an empty room
func (s *SFU) RemoveRoom(roomCode string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if room, exists := s.roomsv[roomCode]; exists {
		room.Close()
		delete(s.roomsv, roomCode)
	}
}

// CreatePeerConnection creates a new WebRTC PeerConnection.
// The SFU is server-side — it does NOT need external STUN (it has a fixed IP).
// Using empty ICEServers avoids failed STUN lookups that corrupt ICE keepalives.
func (s *SFU) CreatePeerConnection() (*webrtc.PeerConnection, error) {
	config := webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{}, // no STUN needed on the server side
	}
	return s.api.NewPeerConnection(config)
}

// localIPs returns the machine's non-loopback IPv4 addresses for candidate logging.
func localIPs() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip != nil && !ip.IsLoopback() && ip.To4() != nil {
				ips = append(ips, ip.String())
			}
		}
	}
	return ips
}
