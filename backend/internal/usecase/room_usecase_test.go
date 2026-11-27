package usecase_test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/infrastructure/webhook"
	"prolead-meet/backend/internal/usecase"
)

type mockRoomRepo struct {
	rooms map[string]*entity.Room
}

func newMockRoomRepo() *mockRoomRepo {
	return &mockRoomRepo{rooms: make(map[string]*entity.Room)}
}

func (m *mockRoomRepo) Create(ctx context.Context, room *entity.Room) error {
	m.rooms[room.Code] = room
	return nil
}

func (m *mockRoomRepo) GetByCode(ctx context.Context, code string) (*entity.Room, error) {
	r, ok := m.rooms[code]
	if !ok || !r.IsActive {
		return nil, errors.New("room not found or inactive")
	}
	return r, nil
}

func (m *mockRoomRepo) List(ctx context.Context, projectID string) ([]entity.Room, error) {
	var list []entity.Room
	for _, r := range m.rooms {
		if projectID == "" || r.ProjectID == projectID {
			list = append(list, *r)
		}
	}
	return list, nil
}

func (m *mockRoomRepo) Deactivate(ctx context.Context, code string) error {
	if r, ok := m.rooms[code]; ok {
		r.IsActive = false
		return nil
	}
	return errors.New("room not found")
}

type mockWebhookDispatcher struct {
	dispatched []string
}

func (m *mockWebhookDispatcher) Dispatch(url, eventType string, data any) {
	m.dispatched = append(m.dispatched, eventType)
}

func (m *mockWebhookDispatcher) GetFailedDeliveries() []webhook.FailedDelivery {
	return nil
}

func (m *mockWebhookDispatcher) ReplayFailedDelivery(id string) (*webhook.FailedDelivery, error) {
	return nil, nil
}

func (m *mockRoomRepo) CreateBreakoutRooms(ctx context.Context, parentCode string, count int) ([]entity.Room, error) {
	return nil, nil
}

func TestRoomUsecase_CreateAndGetRoom(t *testing.T) {
	ctx := context.Background()
	roomRepo := newMockRoomRepo()
	projRepo := newMockProjectRepo()
	dispatcher := &mockWebhookDispatcher{}

	proj := &entity.Project{ID: "proj-1", Name: "Test Project", IsActive: true}
	_ = projRepo.Create(ctx, proj)

	uc := usecase.NewRoomUsecase(roomRepo, projRepo, dispatcher)

	// 1. Create room with auto-generated code
	room, err := uc.CreateRoom(ctx, "proj-1", "Weekly Standup", "")
	if err != nil {
		t.Fatalf("unexpected error creating room: %v", err)
	}

	// Verify Google Meet format code: pro-xxx-xxx
	matched, err := regexp.MatchString(`^pro-[a-z]{3}-[a-z]{3}$`, room.Code)
	if err != nil || !matched {
		t.Errorf("expected code to match pro-xxx-xxx format, got %s", room.Code)
	}

	// 2. Fetch room by code
	fetched, err := uc.GetRoomByCode(ctx, room.Code)
	if err != nil {
		t.Fatalf("failed to fetch room: %v", err)
	}
	if fetched.Title != "Weekly Standup" {
		t.Errorf("expected title 'Weekly Standup', got '%s'", fetched.Title)
	}

	// 3. Close room
	if err := uc.CloseRoom(ctx, room.Code); err != nil {
		t.Fatalf("failed to close room: %v", err)
	}

	// 4. Getting closed room should fail
	if _, err := uc.GetRoomByCode(ctx, room.Code); err == nil {
		t.Errorf("expected error getting deactivated room")
	}
}

func TestRoomUsecase_CreateRoom_CustomCode(t *testing.T) {
	ctx := context.Background()
	roomRepo := newMockRoomRepo()
	projRepo := newMockProjectRepo()
	dispatcher := &mockWebhookDispatcher{}

	proj := &entity.Project{ID: "proj-1", Name: "Test Project", IsActive: true}
	_ = projRepo.Create(ctx, proj)

	uc := usecase.NewRoomUsecase(roomRepo, projRepo, dispatcher)

	room, err := uc.CreateRoom(ctx, "proj-1", "Design Review", "custom-design-room")
	if err != nil {
		t.Fatalf("unexpected error creating room: %v", err)
	}
	if room.Code != "custom-design-room" {
		t.Errorf("expected code 'custom-design-room', got '%s'", room.Code)
	}
}

