package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/domain/repository"
)

type ProjectUsecase interface {
	CreateProject(ctx context.Context, name, org, webhook string) (*entity.Project, error)
	CreateProjectForOwner(ctx context.Context, ownerID, name, org, webhook string) (*entity.Project, error)
	GetProject(ctx context.Context, id string) (*entity.Project, error)
	ListProjects(ctx context.Context) ([]entity.Project, error)
	DeleteProject(ctx context.Context, id string) error
}

type projectUsecase struct {
	projectRepo repository.ProjectRepository
}

func NewProjectUsecase(projectRepo repository.ProjectRepository) ProjectUsecase {
	return &projectUsecase{projectRepo: projectRepo}
}

func (u *projectUsecase) CreateProject(ctx context.Context, name, org, webhook string) (*entity.Project, error) {
	return u.CreateProjectForOwner(ctx, "", name, org, webhook)
}

func (u *projectUsecase) CreateProjectForOwner(ctx context.Context, ownerID, name, org, webhook string) (*entity.Project, error) {
	if name == "" {
		return nil, errors.New("project name is required")
	}
	if org == "" {
		org = "Default Organization"
	}

	p := &entity.Project{
		ID:           uuid.New().String(),
		OwnerID:      ownerID,
		Name:         name,
		Organization: org,
		WebhookURL:   webhook,
		IsActive:     true,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	if err := u.projectRepo.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (u *projectUsecase) GetProject(ctx context.Context, id string) (*entity.Project, error) {
	return u.projectRepo.GetByID(ctx, id)
}

func (u *projectUsecase) ListProjects(ctx context.Context) ([]entity.Project, error) {
	return u.projectRepo.List(ctx)
}

func (u *projectUsecase) DeleteProject(ctx context.Context, id string) error {
	return u.projectRepo.Delete(ctx, id)
}
