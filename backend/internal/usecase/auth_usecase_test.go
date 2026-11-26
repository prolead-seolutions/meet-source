package usecase

import (
	"context"
	"errors"
	"testing"

	"prolead-meet/backend/internal/domain/entity"
)

type memUserRepo struct {
	byEmail map[string]*entity.User
	byID    map[string]*entity.User
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{
		byEmail: make(map[string]*entity.User),
		byID:    make(map[string]*entity.User),
	}
}

func (m *memUserRepo) Create(ctx context.Context, user *entity.User) error {
	m.byEmail[user.Email] = user
	m.byID[user.ID] = user
	return nil
}

func (m *memUserRepo) GetByEmail(ctx context.Context, email string) (*entity.User, error) {
	if u, ok := m.byEmail[email]; ok {
		return u, nil
	}
	return nil, errors.New("not found")
}

func (m *memUserRepo) GetByID(ctx context.Context, id string) (*entity.User, error) {
	if u, ok := m.byID[id]; ok {
		return u, nil
	}
	return nil, errors.New("not found")
}

func TestAuthUsecase_RegisterLoginAndValidate(t *testing.T) {
	uc := NewAuthUsecase(newMemUserRepo())
	ctx := context.Background()

	user, token, err := uc.Register(ctx, "Alice", "Alice@Example.com", "supersecret123")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if user.Email != "alice@example.com" {
		t.Fatalf("expected normalized email, got %q", user.Email)
	}

	// Duplicate email rejected
	if _, _, err := uc.Register(ctx, "Alice 2", "alice@example.com", "supersecret123"); err == nil {
		t.Fatal("expected duplicate email error")
	}

	// Wrong password rejected
	if _, _, err := uc.Login(ctx, "alice@example.com", "wrongpassword"); err == nil {
		t.Fatal("expected invalid password error")
	}

	// Valid login
	loggedIn, loginToken, err := uc.Login(ctx, "alice@example.com", "supersecret123")
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if loggedIn.ID != user.ID || loginToken == "" {
		t.Fatal("expected matching user ID and non-empty token")
	}

	// Token validation
	claims, err := uc.ValidateSessionToken(ctx, token)
	if err != nil {
		t.Fatalf("ValidateSessionToken failed: %v", err)
	}
	if claims.UserID != user.ID || claims.Email != "alice@example.com" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}
