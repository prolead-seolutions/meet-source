package gorm

import (
	"context"
	"gorm.io/gorm"

	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/domain/repository"
)

type roomRepository struct {
	db *gorm.DB
}

func NewRoomRepository(db *gorm.DB) repository.RoomRepository {
	return &roomRepository{db: db}
}

func (r *roomRepository) Create(ctx context.Context, room *entity.Room) error {
	var existing entity.Room
	if err := r.db.WithContext(ctx).Where("code = ?", room.Code).First(&existing).Error; err == nil {
		// Existing room with this code found. Reactivate and update metadata. Gap #6.
		existing.ProjectID = room.ProjectID
		existing.Title = room.Title
		existing.IsActive = true
		if room.MaxParticipants > 0 {
			existing.MaxParticipants = room.MaxParticipants
		}
		room.ID = existing.ID
		room.CreatedAt = existing.CreatedAt
		return r.db.WithContext(ctx).Save(&existing).Error
	}
	return r.db.WithContext(ctx).Create(room).Error
}

func (r *roomRepository) GetByCode(ctx context.Context, code string) (*entity.Room, error) {
	var room entity.Room
	err := r.db.WithContext(ctx).First(&room, "code = ? AND is_active = ?", code, true).Error
	if err != nil {
		return nil, err
	}
	return &room, nil
}

func (r *roomRepository) List(ctx context.Context, projectID string) ([]entity.Room, error) {
	var rooms []entity.Room
	tx := r.db.WithContext(ctx).Where("is_active = ?", true)
	if projectID != "" {
		tx = tx.Where("project_id = ?", projectID)
	}
	err := tx.Order("created_at desc").Find(&rooms).Error
	return rooms, err
}

func (r *roomRepository) Deactivate(ctx context.Context, code string) error {
	return r.db.WithContext(ctx).Model(&entity.Room{}).Where("code = ?", code).Update("is_active", false).Error
}
