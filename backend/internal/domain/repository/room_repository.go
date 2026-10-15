package repository

import (
	"context"
	"prolead-meet/backend/internal/domain/entity"
)

type RoomRepository interface {
	Create(ctx context.Context, room *entity.Room) error
	GetByCode(ctx context.Context, code string) (*entity.Room, error)
	List(ctx context.Context, projectID string) ([]entity.Room, error)
	Deactivate(ctx context.Context, code string) error
}
