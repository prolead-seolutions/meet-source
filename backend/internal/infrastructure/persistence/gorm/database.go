package gorm

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"prolead-meet/backend/internal/domain/entity"
)

type Database struct {
	DB *gorm.DB
}

func NewDatabase(dbPath string) (*Database, error) {
	driver := os.Getenv("DB_DRIVER")
	if driver == "" {
		driver = "sqlite"
	}

	var dialector gorm.Dialector
	switch driver {
	case "postgres":
		dsn := os.Getenv("DATABASE_URL")
		if dsn == "" {
			dsn = dbPath
		}
		if dsn == "" {
			return nil, fmt.Errorf("DATABASE_URL is required when DB_DRIVER=postgres")
		}
		dialector = postgres.Open(dsn)
	case "sqlite":
		if dbPath == "" {
			dbPath = "prolead.db"
		}
		dialector = sqlite.Open(dbPath)
	default:
		return nil, fmt.Errorf("unsupported DB_DRIVER: %s (expected sqlite or postgres)", driver)
	}

	gormDB, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if driver == "sqlite" {
		// Configure SQLite for concurrent reads/writes and avoid database locks
		sqlDB, err := gormDB.DB()
		if err == nil {
			sqlDB.SetMaxOpenConns(1)
			sqlDB.SetMaxIdleConns(1)
		}
		_ = gormDB.Exec("PRAGMA journal_mode = WAL;").Error
		_ = gormDB.Exec("PRAGMA busy_timeout = 5000;").Error
		_ = gormDB.Exec("PRAGMA synchronous = NORMAL;").Error
		_ = gormDB.Exec("PRAGMA foreign_keys = ON;").Error
	} else if driver == "postgres" {
		// Configure PostgreSQL connection pool for high concurrency
		sqlDB, err := gormDB.DB()
		if err == nil {
			sqlDB.SetMaxOpenConns(25)
			sqlDB.SetMaxIdleConns(5)
			sqlDB.SetConnMaxLifetime(15 * time.Minute)
			sqlDB.SetConnMaxIdleTime(5 * time.Minute)
		}
	}

	d := &Database{DB: gormDB}

	// Fix #11: AutoMigrate includes ChatMessage
	if err := d.AutoMigrate(); err != nil {
		return nil, fmt.Errorf("failed to auto migrate: %w", err)
	}

	if os.Getenv("PROLEAD_ENV") != "production" {
		d.SeedDefaultProject()
	}

	return d, nil
}

func (d *Database) AutoMigrate() error {
	return d.DB.AutoMigrate(
		&entity.User{},
		&entity.Project{},
		&entity.APIKey{},
		&entity.Room{},
		&entity.ChatMessage{},     // Fix #11: chat message persistence
		&entity.RoomCallSession{}, // Persisted call session duration & metrics
	)
}

func (d *Database) SeedDefaultProject() {
	var count int64
	d.DB.Model(&entity.Project{}).Count(&count)
	keyFilePath := ".prolead_dev_key"

	if count > 0 {
		// Fix #19: If dev key file does not exist, generate one for the first project
		if _, err := os.Stat(keyFilePath); os.IsNotExist(err) {
			var firstProj entity.Project
			if err := d.DB.First(&firstProj).Error; err == nil {
				d.seedDevKeyForProject(&firstProj, keyFilePath)
			}
		}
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

	log.Printf("==================================================================")
	log.Printf(" [GORM] Seeded Default Project: %s (%s)", defaultProject.Name, defaultProject.ID)
	d.seedDevKeyForProject(&defaultProject, keyFilePath)
	log.Printf("==================================================================")
}

func (d *Database) seedDevKeyForProject(project *entity.Project, keyFilePath string) {
	randomBytes := make([]byte, 16)
	_, _ = rand.Read(randomBytes)
	randomHex := hex.EncodeToString(randomBytes)
	rawKey := fmt.Sprintf("plk_live_%s", randomHex)

	hasher := sha256.New()
	hasher.Write([]byte(rawKey))
	keyHash := hex.EncodeToString(hasher.Sum(nil))

	keyPrefix := fmt.Sprintf("plk_live_%s...", randomHex[:6])

	devKey := entity.APIKey{
		ID:        uuid.New().String(),
		ProjectID: project.ID,
		Name:      "Development API Key",
		KeyPrefix: keyPrefix,
		KeyHash:   keyHash,
		Role:      "admin",
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
	}

	if err := d.DB.Create(&devKey).Error; err == nil {
		keyContent := fmt.Sprintf(
			"# ProLead Meet — Development API Key\n# Generated: %s\n# Project ID: %s\n# Project Name: %s\n\nAPI_KEY=%s\n",
			time.Now().UTC().Format(time.RFC3339),
			project.ID,
			project.Name,
			rawKey,
		)
		if writeErr := os.WriteFile(keyFilePath, []byte(keyContent), 0600); writeErr != nil {
			log.Printf("[GORM] Warning: could not write dev key file: %v", writeErr)
		} else {
			log.Printf(" [GORM] Dev key saved to: %s", keyFilePath)
		}
	}
}
