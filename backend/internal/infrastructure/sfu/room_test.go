package sfu

import (
	"testing"
)

func TestRoomAddRemoveAndCapacity(t *testing.T) {
	sfuEngine, err := NewSFU()
	if err != nil {
		t.Fatalf("NewSFU failed: %v", err)
	}

	room := sfuEngine.GetOrCreateRoom("test-room", 2)

	pc1, err := sfuEngine.CreatePeerConnection()
	if err != nil {
		t.Fatalf("CreatePeerConnection 1 failed: %v", err)
	}
	pc2, err := sfuEngine.CreatePeerConnection()
	if err != nil {
		t.Fatalf("CreatePeerConnection 2 failed: %v", err)
	}
	pc3, err := sfuEngine.CreatePeerConnection()
	if err != nil {
		t.Fatalf("CreatePeerConnection 3 failed: %v", err)
	}

	p1 := NewPeer("p1", "Alice", "test-room", pc1, room)
	p2 := NewPeer("p2", "Bob", "test-room", pc2, room)
	p3 := NewPeer("p3", "Charlie", "test-room", pc3, room)

	if !room.AddPeer(p1) {
		t.Fatal("expected p1 to be added")
	}
	if !room.AddPeer(p2) {
		t.Fatal("expected p2 to be added")
	}
	if room.AddPeer(p3) {
		t.Fatal("expected p3 to be rejected at capacity 2")
	}
	_ = p3.PC.Close()

	if room.ParticipantCount() != 2 {
		t.Fatalf("expected ParticipantCount=2, got %d", room.ParticipantCount())
	}

	room.RemovePeer("p1")
	if room.ParticipantCount() != 1 {
		t.Fatalf("expected ParticipantCount=1 after RemovePeer, got %d", room.ParticipantCount())
	}

	sfuEngine.RemoveRoom("test-room")
}

func TestTrackKeySimulcastRID(t *testing.T) {
	if got := TrackKey("video-1", ""); got != "video-1" {
		t.Fatalf("expected video-1, got %q", got)
	}
	if got := TrackKey("video-1", "h"); got != "video-1:h" {
		t.Fatalf("expected video-1:h, got %q", got)
	}
}
