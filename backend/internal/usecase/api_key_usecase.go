package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/domain/repository"
)

type APIKeyUsecase interface {
	GenerateKey(ctx context.Context, projectID, name, role string) (rawKey string, apiKey *entity.APIKey, err error)
	ValidateKey(ctx context.Context, rawKey string) (*entity.APIKey, error)
	ListKeys(ctx context.Context, projectID string) ([]entity.APIKey, error)
	GetKeyByID(ctx context.Context, id string) (*entity.APIKey, error)
	RevokeKey(ctx context.Context, id string) error
}

type apiKeyUsecase struct {
	keyRepo     repository.APIKeyRepository
	projectRepo repository.ProjectRepository
}

func NewAPIKeyUsecase(keyRepo repository.APIKeyRepository, projectRepo repository.ProjectRepository) APIKeyUsecase {
	return &apiKeyUsecase{
		keyRepo:     keyRepo,
		projectRepo: projectRepo,
	}
}

func (u *apiKeyUsecase) GenerateKey(ctx context.Context, projectID, name, role string) (string, *entity.APIKey, error) {
	if projectID == "" {
		return "", nil, errors.New("project_id is required")
	}
	if name == "" {
		name = "API Key"
	}
	if role == "" {
		role = "admin"
	}

	// Verify project exists
	if _, err := u.projectRepo.GetByID(ctx, projectID); err != nil {
		return "", nil, fmt.Errorf("invalid project: %w", err)
	}

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", nil, err
	}
	randomPart := hex.EncodeToString(randomBytes)
	rawKey := fmt.Sprintf("plk_live_%s", randomPart)

	hasher := sha256.New()
	hasher.Write([]byte(rawKey))
	keyHash := hex.EncodeToString(hasher.Sum(nil))

	keyPrefix := fmt.Sprintf("plk_live_%s...", randomPart[:6])

	key := &entity.APIKey{
		ID:        uuid.New().String(),
		ProjectID: projectID,
		Name:      name,
		KeyPrefix: keyPrefix,
		KeyHash:   keyHash,
		Role:      role,
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
	}

	if err := u.keyRepo.Create(ctx, key); err != nil {
		return "", nil, err
	}

	return rawKey, key, nil
}

func (u *apiKeyUsecase) ValidateKey(ctx context.Context, rawKey string) (*entity.APIKey, error) {
	if rawKey == "" {
		return nil, errors.New("empty api key")
	}

	hasher := sha256.New()
	hasher.Write([]byte(rawKey))
	keyHash := hex.EncodeToString(hasher.Sum(nil))

	key, err := u.keyRepo.GetByHash(ctx, keyHash)
	if err != nil {
		return nil, errors.New("invalid or inactive api key")
	}

	// Async update last used timestamp
	go func(id string) {
		_ = u.keyRepo.UpdateLastUsed(context.Background(), id, time.Now().UTC())
	}(key.ID)

	return key, nil
}

func (u *apiKeyUsecase) ListKeys(ctx context.Context, projectID string) ([]entity.APIKey, error) {
	return u.keyRepo.ListByProject(ctx, projectID)
}

func (u *apiKeyUsecase) GetKeyByID(ctx context.Context, id string) (*entity.APIKey, error) {
	return u.keyRepo.GetByID(ctx, id)
}

func (u *apiKeyUsecase) RevokeKey(ctx context.Context, id string) error {
	return u.keyRepo.Revoke(ctx, id)
}
