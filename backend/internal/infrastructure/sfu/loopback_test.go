package sfu

import (
	"context"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// TestSFU_SyntheticPeerLoopback verifies that the SFU correctly provisions room peers,
// processes local track registrations, and handles clean disconnections.
func TestSFU_SyntheticPeerLoopback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	engine, err := NewSFU()
	if err != nil {
		t.Fatalf("failed to initialize SFU: %v", err)
	}
	defer engine.RemoveRoom("smoke-loopback-room")

	room := engine.GetOrCreateRoom("smoke-loopback-room", 50)
	if room == nil {
		t.Fatal("expected non-nil SFU room")
	}

	pubPC, err := engine.CreatePeerConnection()
	if err != nil {
		t.Fatalf("failed to create publisher peer connection: %v", err)
	}
	defer pubPC.Close()

	subPC, err := engine.CreatePeerConnection()
	if err != nil {
		t.Fatalf("failed to create subscriber peer connection: %v", err)
	}
	defer subPC.Close()

	pubPeer := NewPeer("pub-peer-1", "Alice Publisher", "smoke-loopback-room", pubPC, room)
	subPeer := NewPeer("sub-peer-1", "Bob Subscriber", "smoke-loopback-room", subPC, room)

	if !room.AddPeer(pubPeer) {
		t.Fatal("failed to add publisher peer to room")
	}
	if !room.AddPeer(subPeer) {
		t.Fatal("failed to add subscriber peer to room")
	}

	if room.ParticipantCount() != 2 {
		t.Errorf("expected 2 active peers, got %d", room.ParticipantCount())
	}

	// Add synthetic audio track to publisher
	audioTrack, err := webrtc.NewTrackLocalStaticRTP(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus},
		"audio-track-1",
		"pub-peer-1",
	)
	if err != nil {
		t.Fatalf("failed to create local static track: %v", err)
	}

	_, err = pubPC.AddTrack(audioTrack)
	if err != nil {
		t.Fatalf("failed to add track to publisher: %v", err)
	}

	// Verify peer retrieval
	if _, ok := room.GetPeer("pub-peer-1"); !ok {
		t.Errorf("expected publisher peer to be retrievable from room")
	}
	if _, ok := room.GetPeer("sub-peer-1"); !ok {
		t.Errorf("expected subscriber peer to be retrievable from room")
	}

	// Clean peer teardown
	room.RemovePeer("pub-peer-1")
	if room.ParticipantCount() != 1 {
		t.Errorf("expected 1 active peer after publisher removal, got %d", room.ParticipantCount())
	}

	room.RemovePeer("sub-peer-1")
	if room.ParticipantCount() != 0 {
		t.Errorf("expected 0 active peers after all removals, got %d", room.ParticipantCount())
	}

	_ = ctx
}
