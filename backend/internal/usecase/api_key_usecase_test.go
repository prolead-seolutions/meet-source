package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/usecase"
)

type mockAPIKeyRepo struct {
	keys map[string]*entity.APIKey
}

func newMockAPIKeyRepo() *mockAPIKeyRepo {
	return &mockAPIKeyRepo{keys: make(map[string]*entity.APIKey)}
}

func (m *mockAPIKeyRepo) Create(ctx context.Context, apiKey *entity.APIKey) error {
	m.keys[apiKey.ID] = apiKey
	return nil
}

func (m *mockAPIKeyRepo) GetByID(ctx context.Context, id string) (*entity.APIKey, error) {
	k, ok := m.keys[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return k, nil
}

func (m *mockAPIKeyRepo) GetByHash(ctx context.Context, keyHash string) (*entity.APIKey, error) {
	for _, k := range m.keys {
		if k.KeyHash == keyHash {
			if !k.IsActive {
				return nil, errors.New("key revoked")
			}
			return k, nil
		}
	}
	return nil, errors.New("not found")
}

func (m *mockAPIKeyRepo) ListByProject(ctx context.Context, projectID string) ([]entity.APIKey, error) {
	var res []entity.APIKey
	for _, k := range m.keys {
		if k.ProjectID == projectID {
			res = append(res, *k)
		}
	}
	return res, nil
}

func (m *mockAPIKeyRepo) UpdateLastUsed(ctx context.Context, id string, lastUsed time.Time) error {
	if k, ok := m.keys[id]; ok {
		k.LastUsedAt = &lastUsed
		return nil
	}
	return errors.New("not found")
}

func (m *mockAPIKeyRepo) Revoke(ctx context.Context, id string) error {
	if k, ok := m.keys[id]; ok {
		k.IsActive = false
		return nil
	}
	return errors.New("not found")
}

type mockProjectRepo struct {
	projects map[string]*entity.Project
}

func newMockProjectRepo() *mockProjectRepo {
	return &mockProjectRepo{projects: make(map[string]*entity.Project)}
}

func (m *mockProjectRepo) Create(ctx context.Context, p *entity.Project) error {
	m.projects[p.ID] = p
	return nil
}

func (m *mockProjectRepo) GetByID(ctx context.Context, id string) (*entity.Project, error) {
	p, ok := m.projects[id]
	if !ok {
		return nil, errors.New("project not found")
	}
	return p, nil
}

func (m *mockProjectRepo) List(ctx context.Context) ([]entity.Project, error) {
	var list []entity.Project
	for _, p := range m.projects {
		list = append(list, *p)
	}
	return list, nil
}

func (m *mockProjectRepo) Update(ctx context.Context, p *entity.Project) error {
	m.projects[p.ID] = p
	return nil
}

func (m *mockProjectRepo) Delete(ctx context.Context, id string) error {
	delete(m.projects, id)
	return nil
}

func (m *mockProjectRepo) Count(ctx context.Context) (int64, error) {
	return int64(len(m.projects)), nil
}

func TestAPIKeyUsecase_GenerateAndValidateKey(t *testing.T) {
	ctx := context.Background()
	keyRepo := newMockAPIKeyRepo()
	projRepo := newMockProjectRepo()

	proj := &entity.Project{ID: "proj-123", Name: "Test Project", IsActive: true}
	_ = projRepo.Create(ctx, proj)

	uc := usecase.NewAPIKeyUsecase(keyRepo, projRepo)

	// 1. Generate Key
	rawKey, apiKey, err := uc.GenerateKey(ctx, "proj-123", "Admin Key", "admin")
	if err != nil {
		t.Fatalf("unexpected error generating key: %v", err)
	}
	if !strings.HasPrefix(rawKey, "plk_live_") {
		t.Errorf("raw key should start with plk_live_, got %s", rawKey)
	}
	if apiKey.Role != "admin" {
		t.Errorf("expected role admin, got %s", apiKey.Role)
	}
	if !apiKey.IsActive {
		t.Errorf("expected new key to be active")
	}

	// 2. Validate Key
	validated, err := uc.ValidateKey(ctx, rawKey)
	if err != nil {
		t.Fatalf("validation failed: %v", err)
	}
	if validated.ID != apiKey.ID {
		t.Errorf("expected validated key id %s, got %s", apiKey.ID, validated.ID)
	}

	// 3. Validate Invalid Key
	if _, err := uc.ValidateKey(ctx, "invalid_key"); err == nil {
		t.Errorf("expected error for invalid key")
	}

	// 4. Revoke Key
	if err := uc.RevokeKey(ctx, apiKey.ID); err != nil {
		t.Fatalf("revoke failed: %v", err)
	}

	// 5. Validating revoked key should fail
	if _, err := uc.ValidateKey(ctx, rawKey); err == nil {
		t.Errorf("expected validation to fail on revoked key")
	}
}

func TestAPIKeyUsecase_GenerateKey_NonExistentProject(t *testing.T) {
	ctx := context.Background()
	keyRepo := newMockAPIKeyRepo()
	projRepo := newMockProjectRepo()

	uc := usecase.NewAPIKeyUsecase(keyRepo, projRepo)

	_, _, err := uc.GenerateKey(ctx, "non-existent-proj", "Key", "admin")
	if err == nil {
		t.Fatalf("expected error for non-existent project")
	}
}

