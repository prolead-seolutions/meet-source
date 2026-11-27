package proleadmeet

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGoSDK_TokenAndWebhook(t *testing.T) {
	client := New(Config{
		ProjectID: "proj-123",
		Secret:    "super-secret-key-32-bytes-minimum!",
	})

	token, err := client.GenerateToken(ParticipantTokenOptions{
		RoomCode:         "pro-test-123",
		Name:             "Alice",
		Role:             "speaker",
		RecordingAllowed: true,
		TTL:              1 * time.Hour,
	})
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	if len(token) < 20 {
		t.Fatalf("token too short: %s", token)
	}

	roomURL := client.BuildRoomURL("pro-test-123", token, map[string]string{"watermark": "1"})
	if roomURL == "" {
		t.Fatal("expected valid room url")
	}

	payload := []byte(`{"id":"evt-1","type":"room.closed"}`)
	sig := "sha256=invalidsig"
	if VerifyWebhookSignature(payload, sig, "super-secret-key-32-bytes-minimum!") {
		t.Fatal("expected signature failure for invalid signature")
	}
}

func TestGoSDK_CreateRoomMock(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"id":"r-1","code":"pro-test-mock","title":"Mock Meeting","is_active":true}`))
	}))
	defer ts.Close()

	client := New(Config{
		APIURL:    ts.URL,
		APIKey:    "plk_live_test",
		ProjectID: "proj-1",
		Secret:    "sec-1",
	})

	room, err := client.CreateRoom(context.Background(), CreateRoomOptions{
		Title: "Mock Meeting",
	})
	if err != nil {
		t.Fatalf("CreateRoom error: %v", err)
	}
	if room.Code != "pro-test-mock" {
		t.Fatalf("unexpected room code: %s", room.Code)
	}
}
