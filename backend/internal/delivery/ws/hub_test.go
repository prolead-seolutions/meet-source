package ws

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/infrastructure/sfu"
	"prolead-meet/backend/internal/usecase"
)

type stubRoomUsecase struct {
	rooms map[string]*entity.Room
}

func (s *stubRoomUsecase) CreateRoom(ctx context.Context, projectID, title, customCode string) (*entity.Room, error) {
	r := &entity.Room{ID: "r1", ProjectID: projectID, Code: customCode, Title: title, IsActive: true, MaxParticipants: 2}
	s.rooms[customCode] = r
	return r, nil
}
func (s *stubRoomUsecase) GetRoomByCode(ctx context.Context, code string) (*entity.Room, error) {
	if r, ok := s.rooms[code]; ok {
		return r, nil
	}
	return nil, errors.New("not found")
}
func (s *stubRoomUsecase) ListRooms(ctx context.Context, projectID string) ([]entity.Room, error) {
	return nil, nil
}
func (s *stubRoomUsecase) CloseRoom(ctx context.Context, code string) error {
	delete(s.rooms, code)
	return nil
}
func (s *stubRoomUsecase) CreateBreakoutRooms(ctx context.Context, parentCode string, count int) ([]entity.Room, error) {
	return nil, nil
}

type stubKeyUsecase struct{}

func (s *stubKeyUsecase) GenerateKey(ctx context.Context, projectID, name, role string) (string, *entity.APIKey, error) {
	return "", nil, nil
}
func (s *stubKeyUsecase) ValidateKey(ctx context.Context, rawKey string) (*entity.APIKey, error) {
	return &entity.APIKey{ID: "k1", ProjectID: "p1", Role: "admin", IsActive: true}, nil
}
func (s *stubKeyUsecase) ListKeys(ctx context.Context, projectID string) ([]entity.APIKey, error) {
	return nil, nil
}
func (s *stubKeyUsecase) GetKeyByID(ctx context.Context, id string) (*entity.APIKey, error) {
	return nil, nil
}
func (s *stubKeyUsecase) RevokeKey(ctx context.Context, id string) error { return nil }

func newTestClient(hub *Hub, isListener bool) *Client {
	return &Client{
		Hub:         hub,
		Send:        make(chan []byte, 32),
		SendPrio:    make(chan []byte, 32),
		IsListener:  isListener,
		rateLimiter: rate.NewLimiter(rate.Limit(50), 100),
	}
}

func drainLastMessage(ch chan []byte) (*Message, bool) {
	var last *Message
	for {
		select {
		case raw := <-ch:
			var m Message
			if err := json.Unmarshal(raw, &m); err == nil {
				last = &m
			}
		default:
			return last, last != nil
		}
	}
}

func TestHubJoinNormalizationCapacityAndListenerRole(t *testing.T) {
	sfuEngine, err := sfu.NewSFU()
	if err != nil {
		t.Fatalf("NewSFU failed: %v", err)
	}
	roomUC := &stubRoomUsecase{
		rooms: map[string]*entity.Room{
			"pro-abc-123": {ID: "r1", ProjectID: "p1", Code: "pro-abc-123", IsActive: true, MaxParticipants: 2},
		},
	}
	hub := NewHub(roomUC, &stubKeyUsecase{}, nil, usecase.NewTokenUsecase(), sfuEngine, nil, nil)

	// 1. First client joins with mixed-case/whitespace room code -> becomes host
	c1 := newTestClient(hub, false)
	hub.handleJoin(c1, &JoinPayload{RoomCode: "  PRO-ABC-123  ", DisplayName: "Alice"})
	if c1.RoomCode != "pro-abc-123" {
		t.Fatalf("expected normalized roomCode pro-abc-123, got %q", c1.RoomCode)
	}
	if !c1.IsHost {
		t.Fatal("expected first participant to become host")
	}

	// 2. Listener joins and attempts restricted actions
	c2 := newTestClient(hub, true)
	hub.handleJoin(c2, &JoinPayload{RoomCode: "pro-abc-123", DisplayName: "Listener"})
	if c2.IsHost {
		t.Fatal("listener must not become host")
	}

	wbPayload, _ := json.Marshal(WhiteboardPayload{Type: "clear"})
	hub.HandleMessage(c2, &Message{Type: TypeWhiteboard, Payload: wbPayload})
	if msg, ok := drainLastMessage(c2.Send); !ok || msg.Type != TypeError {
		t.Fatalf("expected error message for listener whiteboard action, got %+v", msg)
	}

	// 3. Third client rejected when room is at MaxParticipants (2)
	c3 := newTestClient(hub, false)
	hub.handleJoin(c3, &JoinPayload{RoomCode: "pro-abc-123", DisplayName: "Charlie"})
	if msg, ok := drainLastMessage(c3.Send); !ok || msg.Type != TypeError {
		t.Fatalf("expected capacity error for 3rd peer, got %+v", msg)
	}

	// 4. Host leaves -> remaining peer promoted
	hub.Unregister(c1)
	time.Sleep(10 * time.Millisecond)
	if !c2.IsHost {
		t.Fatal("expected remaining participant to be promoted when host leaves")
	}

	// 5. CloseRoom clears active room map
	hub.CloseRoom("pro-abc-123")
	hub.mu.RLock()
	_, stillExists := hub.rooms["pro-abc-123"]
	hub.mu.RUnlock()
	if stillExists {
		t.Fatal("expected room to be removed after CloseRoom")
	}

	// 6. GetRoomMetrics tracks call duration and participant metrics
	metrics, err := hub.GetRoomMetrics("pro-abc-123")
	if err != nil {
		t.Fatalf("failed to get room metrics: %v", err)
	}
	if metrics.RoomCode != "pro-abc-123" {
		t.Errorf("expected room_code pro-abc-123, got %s", metrics.RoomCode)
	}
	if metrics.TotalParticipantsSeen < 2 {
		t.Errorf("expected at least 2 participants recorded, got %d", metrics.TotalParticipantsSeen)
	}
	if metrics.EndedAt == nil {
		t.Error("expected EndedAt to be non-nil after CloseRoom")
	}

	// 7. RecordTelemetry and MOS scoring calculation
	mos, rating, err := hub.RecordTelemetry("pro-abc-123", ClientTelemetry{
		PeerID:        "peer-1",
		RTTMs:         45,
		JitterMs:      8,
		PacketLossPct: 0.1,
	})
	if err != nil {
		t.Fatalf("unexpected error on RecordTelemetry: %v", err)
	}
	if mos < 4.0 || rating != "excellent" {
		t.Errorf("expected excellent MOS score >= 4.0, got %.2f (%s)", mos, rating)
	}

	metricsWithMOS, err := hub.GetRoomMetrics("pro-abc-123")
	if err != nil {
		t.Fatalf("failed to get room metrics: %v", err)
	}
	if metricsWithMOS.MOSScore < 4.0 {
		t.Errorf("expected room metrics MOS >= 4.0, got %.2f", metricsWithMOS.MOSScore)
	}
}
