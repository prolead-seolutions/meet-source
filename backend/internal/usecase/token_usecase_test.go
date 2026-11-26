package usecase_test

import (
	"context"
	"testing"
	"time"

	"prolead-meet/backend/internal/usecase"
)

func TestTokenUsecase_GenerateAndValidateToken(t *testing.T) {
	ctx := context.Background()
	uc := usecase.NewTokenUsecase()

	// 1. Generate valid token
	token, err := uc.GenerateToken(ctx, "proj-abc", "pro-xyz-123", "Alice Smith", "host", 1*time.Hour)
	if err != nil {
		t.Fatalf("unexpected error generating token: %v", err)
	}

	// 2. Validate token
	claims, err := uc.ValidateToken(ctx, token)
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if claims.ProjectID != "proj-abc" {
		t.Errorf("expected project_id proj-abc, got %s", claims.ProjectID)
	}
	if claims.RoomCode != "pro-xyz-123" {
		t.Errorf("expected room_code pro-xyz-123, got %s", claims.RoomCode)
	}
	if claims.Role != "host" {
		t.Errorf("expected role host, got %s", claims.Role)
	}

	// 3. Tampered token should fail
	tamperedToken := token + "tampered"
	if _, err := uc.ValidateToken(ctx, tamperedToken); err == nil {
		t.Errorf("expected tampered token to fail validation")
	}

	// 4. Expired token should fail
	expiredToken, err := uc.GenerateToken(ctx, "proj-abc", "pro-xyz-123", "Bob", "speaker", -10*time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := uc.ValidateToken(ctx, expiredToken); err == nil {
		t.Errorf("expected expired token to fail validation")
	}
}

