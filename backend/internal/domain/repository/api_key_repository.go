package repository

import (
	"context"
	"time"

	"prolead-meet/backend/internal/domain/entity"
)

type APIKeyRepository interface {
	Create(ctx context.Context, apiKey *entity.APIKey) error
	GetByID(ctx context.Context, id string) (*entity.APIKey, error)
	GetByHash(ctx context.Context, keyHash string) (*entity.APIKey, error)
	ListByProject(ctx context.Context, projectID string) ([]entity.APIKey, error)
	UpdateLastUsed(ctx context.Context, id string, lastUsed time.Time) error
	Revoke(ctx context.Context, id string) error
}
