package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/domain/repository"
	"prolead-meet/backend/internal/infrastructure/webhook"
)

type RoomUsecase interface {
	CreateRoom(ctx context.Context, projectID, title, customCode string) (*entity.Room, error)
	CreateBreakoutRooms(ctx context.Context, parentCode string, count int) ([]entity.Room, error)
	GetRoomByCode(ctx context.Context, code string) (*entity.Room, error)
	ListRooms(ctx context.Context, projectID string) ([]entity.Room, error)
	CloseRoom(ctx context.Context, code string) error
}

type roomUsecase struct {
	roomRepo          repository.RoomRepository
	projectRepo       repository.ProjectRepository
	webhookDispatcher webhook.Dispatcher
}

func NewRoomUsecase(
	roomRepo repository.RoomRepository, 
	projectRepo repository.ProjectRepository,
	webhookDispatcher webhook.Dispatcher,
) RoomUsecase {
	return &roomUsecase{
		roomRepo:          roomRepo,
		projectRepo:       projectRepo,
		webhookDispatcher: webhookDispatcher,
	}
}

func (u *roomUsecase) CreateRoom(ctx context.Context, projectID, title, customCode string) (*entity.Room, error) {
	if projectID == "" {
		// Use first available project if none provided
		projects, err := u.projectRepo.List(ctx)
		if err != nil || len(projects) == 0 {
			return nil, errors.New("no project found to associate with room")
		}
		projectID = projects[0].ID
	}

	code := customCode
	if code == "" {
		code = generateRoomCode()
	} else {
		code = strings.ToLower(strings.TrimSpace(code))
	}

	if title == "" {
		title = fmt.Sprintf("Meeting %s", code)
	}

	room := &entity.Room{
		ID:              uuid.New().String(),
		ProjectID:       projectID,
		Code:            code,
		Title:           title,
		IsActive:        true,
		MaxParticipants: 50,
		CreatedAt:       time.Now().UTC(),
	}

	if err := u.roomRepo.Create(ctx, room); err != nil {
		return nil, fmt.Errorf("could not create room: %w", err)
	}

	// Dispatch webhook event
	go func() {
		if proj, err := u.projectRepo.GetByID(context.Background(), projectID); err == nil && proj.WebhookURL != "" {
			u.webhookDispatcher.Dispatch(proj.WebhookURL, "room.created", room)
		}
	}()

	return room, nil
}

func (u *roomUsecase) GetRoomByCode(ctx context.Context, code string) (*entity.Room, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	return u.roomRepo.GetByCode(ctx, code)
}

func (u *roomUsecase) ListRooms(ctx context.Context, projectID string) ([]entity.Room, error) {
	return u.roomRepo.List(ctx, projectID)
}

func (u *roomUsecase) CloseRoom(ctx context.Context, code string) error {
	err := u.roomRepo.Deactivate(ctx, code)
	if err == nil {
		go func() {
			if room, err := u.roomRepo.GetByCode(context.Background(), code); err == nil {
				if proj, err := u.projectRepo.GetByID(context.Background(), room.ProjectID); err == nil && proj.WebhookURL != "" {
					u.webhookDispatcher.Dispatch(proj.WebhookURL, "room.closed", map[string]string{
						"room_code": code,
					})
				}
			}
		}()
	}
	return err
}

func (u *roomUsecase) CreateBreakoutRooms(ctx context.Context, parentCode string, count int) ([]entity.Room, error) {
	parent, err := u.roomRepo.GetByCode(ctx, parentCode)
	if err != nil {
		return nil, errors.New("parent room not found or inactive")
	}

	if count <= 0 {
		count = 2
	}
	if count > 10 {
		count = 10
	}

	var breakouts []entity.Room
	for i := 1; i <= count; i++ {
		code := fmt.Sprintf("%s-bo-%d", parentCode, i)
		title := fmt.Sprintf("%s - Breakout %d", parent.Title, i)
		room := &entity.Room{
			ID:              uuid.New().String(),
			ProjectID:       parent.ProjectID,
			Code:            code,
			Title:           title,
			ParentCode:      parentCode,
			IsActive:        true,
			MaxParticipants: 20,
		}
		if err := u.roomRepo.Create(ctx, room); err != nil {
			return nil, err
		}
		breakouts = append(breakouts, *room)
	}

	if u.webhookDispatcher != nil {
		proj, err := u.projectRepo.GetByID(ctx, parent.ProjectID)
		if err == nil && proj != nil && proj.WebhookURL != "" {
			u.webhookDispatcher.Dispatch(proj.WebhookURL, "breakout.created", map[string]any{
				"parent_code": parentCode,
				"breakouts":   breakouts,
			})
		}
	}

	return breakouts, nil
}

// generateRoomCode produces a Google Meet style code: "pro-abc-xyz"
func generateRoomCode() string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	part1 := make([]byte, 3)
	part2 := make([]byte, 3)
	for i := 0; i < 3; i++ {
		part1[i] = letters[int(b[i])%len(letters)]
		part2[i] = letters[int(b[i+3])%len(letters)]
	}
	return fmt.Sprintf("pro-%s-%s", string(part1), string(part2))
}
