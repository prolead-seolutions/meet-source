package gorm

import (
	"context"
	"time"

	"gorm.io/gorm"
	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/domain/repository"
)

type apiKeyRepository struct {
	db *gorm.DB
}

func NewAPIKeyRepository(db *gorm.DB) repository.APIKeyRepository {
	return &apiKeyRepository{db: db}
}

func (r *apiKeyRepository) Create(ctx context.Context, apiKey *entity.APIKey) error {
	return r.db.WithContext(ctx).Create(apiKey).Error
}

func (r *apiKeyRepository) GetByID(ctx context.Context, id string) (*entity.APIKey, error) {
	var key entity.APIKey
	err := r.db.WithContext(ctx).First(&key, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &key, nil
}

func (r *apiKeyRepository) GetByHash(ctx context.Context, keyHash string) (*entity.APIKey, error) {
	var key entity.APIKey
	err := r.db.WithContext(ctx).First(&key, "key_hash = ? AND is_active = ?", keyHash, true).Error
	if err != nil {
		return nil, err
	}
	return &key, nil
}

func (r *apiKeyRepository) ListByProject(ctx context.Context, projectID string) ([]entity.APIKey, error) {
	var keys []entity.APIKey
	err := r.db.WithContext(ctx).Where("project_id = ?", projectID).Order("created_at desc").Find(&keys).Error
	return keys, err
}

func (r *apiKeyRepository) UpdateLastUsed(ctx context.Context, id string, lastUsed time.Time) error {
	return r.db.WithContext(ctx).Model(&entity.APIKey{}).Where("id = ?", id).Update("last_used_at", lastUsed).Error
}

func (r *apiKeyRepository) Revoke(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Model(&entity.APIKey{}).Where("id = ?", id).Update("is_active", false).Error
}
