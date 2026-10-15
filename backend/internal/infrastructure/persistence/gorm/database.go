package gorm

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"prolead-meet/backend/internal/domain/entity"
)

type Database struct {
	DB *gorm.DB
}

func NewDatabase(dbPath string) (*Database, error) {
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect database via GORM: %w", err)
	}

	// Auto-migrate tables
	if err := db.AutoMigrate(
		&entity.Project{},
		&entity.APIKey{},
		&entity.Room{},
	); err != nil {
		return nil, fmt.Errorf("auto-migration failed: %w", err)
	}

	d := &Database{DB: db}
	d.seedDefaults()

	return d, nil
}

func (d *Database) seedDefaults() {
	var count int64
	d.DB.Model(&entity.Project{}).Count(&count)
	if count > 0 {
		return
	}

	defaultProject := entity.Project{
		ID:           uuid.New().String(),
		Name:         "ProLead Workspace",
		Organization: "ProLead Global",
		IsActive:     true,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	if err := d.DB.Create(&defaultProject).Error; err != nil {
		log.Printf("[GORM] Failed to seed default project: %v", err)
		return
	}

	// Create default master API Key
	randomBytes := make([]byte, 16)
	_, _ = rand.Read(randomBytes)
	randomHex := hex.EncodeToString(randomBytes)
	rawKey := fmt.Sprintf("plk_live_%s", randomHex)

	hasher := sha256.New()
	hasher.Write([]byte(rawKey))
	keyHash := hex.EncodeToString(hasher.Sum(nil))

	keyPrefix := fmt.Sprintf("plk_live_%s...", randomHex[:6])

	defaultKey := entity.APIKey{
		ID:        uuid.New().String(),
		ProjectID: defaultProject.ID,
		Name:      "Default Development Key",
		KeyPrefix: keyPrefix,
		KeyHash:   keyHash,
		Role:      "admin",
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
	}

	if err := d.DB.Create(&defaultKey).Error; err == nil {
		log.Printf("==================================================================")
		log.Printf(" [GORM] Seeded Default Project: %s (%s)", defaultProject.Name, defaultProject.ID)
		log.Printf(" [GORM] Initial API Key generated: %s", rawKey)
		log.Printf("==================================================================")
	}
}
