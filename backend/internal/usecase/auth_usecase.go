package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/domain/repository"
)

type UserClaims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Exp    int64  `json:"exp"`
}

type AuthUsecase interface {
	Register(ctx context.Context, name, email, password string) (*entity.User, string, error)
	Login(ctx context.Context, email, password string) (*entity.User, string, error)
	ValidateSessionToken(ctx context.Context, tokenStr string) (*UserClaims, error)
	GetUserByID(ctx context.Context, id string) (*entity.User, error)
}

type authUsecase struct {
	userRepo repository.UserRepository
	secret   []byte
}

func NewAuthUsecase(userRepo repository.UserRepository) AuthUsecase {
	secretStr := os.Getenv("AUTH_SECRET")
	if secretStr == "" {
		secretStr = os.Getenv("TOKEN_SECRET")
	}
	if secretStr == "" {
		secretStr = os.Getenv("WEBHOOK_SECRET")
	}
	if secretStr == "" {
		if os.Getenv("PROLEAD_ENV") == "production" {
			log.Fatal("[Auth] AUTH_SECRET or TOKEN_SECRET must be set in production")
		}
		log.Println("[Auth] WARNING: AUTH_SECRET not set, using development fallback secret")
		secretStr = "prolead_secret_user_session_auth_key_2026"
	}

	return &authUsecase{
		userRepo: userRepo,
		secret:   []byte(secretStr),
	}
}

func (u *authUsecase) Register(ctx context.Context, name, email, password string) (*entity.User, string, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))

	if name == "" {
		return nil, "", errors.New("name is required")
	}
	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, ".") {
		return nil, "", errors.New("valid email is required")
	}
	if len(password) < 8 {
		return nil, "", errors.New("password must be at least 8 characters")
	}

	if existing, err := u.userRepo.GetByEmail(ctx, email); err == nil && existing != nil {
		return nil, "", errors.New("an account with this email already exists")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}

	user := &entity.User{
		ID:           uuid.New().String(),
		Email:        email,
		Name:         name,
		PasswordHash: string(hash),
		Role:         "user",
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	if err := u.userRepo.Create(ctx, user); err != nil {
		return nil, "", err
	}

	token, err := u.signSessionToken(user, 7*24*time.Hour)
	if err != nil {
		return nil, "", err
	}

	return user, token, nil
}

func (u *authUsecase) Login(ctx context.Context, email, password string) (*entity.User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, "", errors.New("email and password are required")
	}

	user, err := u.userRepo.GetByEmail(ctx, email)
	if err != nil || user == nil {
		return nil, "", errors.New("invalid email or password")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", errors.New("invalid email or password")
	}

	token, err := u.signSessionToken(user, 7*24*time.Hour)
	if err != nil {
		return nil, "", err
	}

	return user, token, nil
}

func (u *authUsecase) ValidateSessionToken(ctx context.Context, tokenStr string) (*UserClaims, error) {
	tokenStr = strings.TrimSpace(tokenStr)
	if !strings.HasPrefix(tokenStr, "plus_") {
		return nil, errors.New("invalid session token prefix")
	}
	tokenStr = strings.TrimPrefix(tokenStr, "plus_")

	parts := strings.Split(tokenStr, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid session token format")
	}

	payloadB64, sigB64 := parts[0], parts[1]

	h := hmac.New(sha256.New, u.secret)
	h.Write([]byte(payloadB64))
	expectedSig := h.Sum(nil)

	actualSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil || !hmac.Equal(actualSig, expectedSig) {
		return nil, errors.New("invalid session token signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, errors.New("corrupted session token payload")
	}

	var claims UserClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("malformed session token claims")
	}

	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("session token expired")
	}

	return &claims, nil
}

func (u *authUsecase) GetUserByID(ctx context.Context, id string) (*entity.User, error) {
	return u.userRepo.GetByID(ctx, id)
}

func (u *authUsecase) signSessionToken(user *entity.User, ttl time.Duration) (string, error) {
	claims := UserClaims{
		UserID: user.ID,
		Email:  user.Email,
		Name:   user.Name,
		Role:   user.Role,
		Exp:    time.Now().Add(ttl).Unix(),
	}

	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadBytes)
	h := hmac.New(sha256.New, u.secret)
	h.Write([]byte(payloadB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	return fmt.Sprintf("plus_%s.%s", payloadB64, sigB64), nil
}
