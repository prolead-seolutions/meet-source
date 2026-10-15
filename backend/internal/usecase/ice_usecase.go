package usecase

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"os"
	"time"
)

type ICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

type ICEUsecase interface {
	GetICEServers(userID string) ([]ICEServer, error)
}

type iceUsecase struct {
	turnSecret string
	turnHost   string
}

func NewICEUsecase() ICEUsecase {
	secret := os.Getenv("TURN_SECRET")
	if secret == "" {
		secret = "prolead_turn_secret_auth_token_2026_xyz"
	}
	host := os.Getenv("TURN_HOST")
	if host == "" {
		host = "localhost"
	}

	return &iceUsecase{
		turnSecret: secret,
		turnHost:   host,
	}
}

func (u *iceUsecase) GetICEServers(userID string) ([]ICEServer, error) {
	if userID == "" {
		userID = "prolead_caller"
	}

	// 24-hour expiration timestamp
	expiry := time.Now().Add(24 * time.Hour).Unix()
	username := fmt.Sprintf("%d:%s", expiry, userID)

	mac := hmac.New(sha1.New, []byte(u.turnSecret))
	mac.Write([]byte(username))
	credential := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	return []ICEServer{
		{
			URLs: []string{
				"stun:stun.l.google.com:19302",
				"stun:stun1.l.google.com:19302",
			},
		},
		{
			URLs: []string{
				fmt.Sprintf("turn:%s:3478?transport=udp", u.turnHost),
				fmt.Sprintf("turn:%s:3478?transport=tcp", u.turnHost),
			},
			Username:   username,
			Credential: credential,
		},
	}, nil
}
