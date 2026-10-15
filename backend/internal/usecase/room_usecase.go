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
)

type RoomUsecase interface {
	CreateRoom(ctx context.Context, projectID, title, customCode string) (*entity.Room, error)
	GetRoomByCode(ctx context.Context, code string) (*entity.Room, error)
	ListRooms(ctx context.Context, projectID string) ([]entity.Room, error)
	CloseRoom(ctx context.Context, code string) error
}

type roomUsecase struct {
	roomRepo    repository.RoomRepository
	projectRepo repository.ProjectRepository
}

func NewRoomUsecase(roomRepo repository.RoomRepository, projectRepo repository.ProjectRepository) RoomUsecase {
	return &roomUsecase{
		roomRepo:    roomRepo,
		projectRepo: projectRepo,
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
		ID:        uuid.New().String(),
		ProjectID: projectID,
		Code:      code,
		Title:     title,
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
	}

	if err := u.roomRepo.Create(ctx, room); err != nil {
		return nil, fmt.Errorf("could not create room: %w", err)
	}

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
	return u.roomRepo.Deactivate(ctx, code)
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
