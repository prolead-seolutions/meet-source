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
	"os"
	"strings"
	"time"
)

type ParticipantClaims struct {
	ProjectID        string `json:"project_id"`
	RoomCode         string `json:"room_code"`
	Name             string `json:"name"`
	Role             string `json:"role"` // "host", "speaker", "listener"
	RecordingAllowed bool   `json:"recording_allowed,omitempty"`
	Exp              int64  `json:"exp"`
}

type TokenUsecase interface {
	GenerateToken(ctx context.Context, projectID, roomCode, name, role string, ttl time.Duration) (string, error)
	ValidateToken(ctx context.Context, tokenStr string) (*ParticipantClaims, error)
}

type tokenUsecase struct {
	secret []byte
}

func NewTokenUsecase() TokenUsecase {
	secretStr := os.Getenv("TOKEN_SECRET")
	if secretStr == "" {
		secretStr = os.Getenv("WEBHOOK_SECRET")
	}
	if secretStr == "" {
		if os.Getenv("PROLEAD_ENV") == "production" {
			log.Fatal("[Token] TOKEN_SECRET must be set in production")
		}
		log.Println("[Token] WARNING: TOKEN_SECRET not set, using development fallback secret")
		secretStr = "prolead_secret_participant_token_auth_key_2026"
	}
	return &tokenUsecase{secret: []byte(secretStr)}
}

func (u *tokenUsecase) GenerateToken(ctx context.Context, projectID, roomCode, name, role string, ttl time.Duration) (string, error) {
	if projectID == "" {
		return "", errors.New("project_id is required")
	}
	if roomCode == "" {
		return "", errors.New("room_code is required")
	}
	if role == "" {
		role = "speaker"
	}
	exp := time.Now().Add(ttl).Unix()
	if ttl == 0 {
		exp = time.Now().Add(2 * time.Hour).Unix()
	}

	claims := ParticipantClaims{
		ProjectID: projectID,
		RoomCode:  strings.ToLower(strings.TrimSpace(roomCode)),
		Name:      name,
		Role:      role,
		Exp:       exp,
	}

	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadBytes)

	h := hmac.New(sha256.New, u.secret)
	h.Write([]byte(payloadB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	return fmt.Sprintf("plt_%s.%s", payloadB64, sigB64), nil
}

func (u *tokenUsecase) ValidateToken(ctx context.Context, tokenStr string) (*ParticipantClaims, error) {
	tokenStr = strings.TrimSpace(tokenStr)
	tokenStr = strings.TrimPrefix(tokenStr, "plt_")

	parts := strings.Split(tokenStr, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid token format")
	}

	payloadB64 := parts[0]
	sigB64 := parts[1]

	// Verify HMAC signature
	h := hmac.New(sha256.New, u.secret)
	h.Write([]byte(payloadB64))
	expectedSig := h.Sum(nil)
	actualSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil || !hmac.Equal(actualSig, expectedSig) {
		return nil, errors.New("invalid token signature")
	}

	// Decode payload
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, errors.New("corrupted token payload")
	}

	var claims ParticipantClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("malformed token claims")
	}

	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("token expired")
	}

	return &claims, nil
}
