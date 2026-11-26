package gorm

import (
	"path/filepath"
	"testing"
)

func TestNewDatabase_SQLiteAndValidation(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "test.db")
	db, err := NewDatabase(tmpDB)
	if err != nil {
		t.Fatalf("NewDatabase(sqlite) failed: %v", err)
	}
	if db == nil || db.DB == nil {
		t.Fatal("expected non-nil Database")
	}

	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DATABASE_URL", "")
	if _, err := NewDatabase(""); err == nil {
		t.Fatal("expected error when DB_DRIVER=postgres and DATABASE_URL is empty")
	}

	t.Setenv("DB_DRIVER", "mysql")
	if _, err := NewDatabase(""); err == nil {
		t.Fatal("expected error for unsupported DB_DRIVER")
	}
}
