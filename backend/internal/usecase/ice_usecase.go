package usecase

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"strings"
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
		if os.Getenv("PROLEAD_ENV") == "production" {
			log.Fatal("[ICE] TURN_SECRET must be set in production")
		}
		log.Println("[ICE] WARNING: TURN_SECRET not set, using development fallback secret")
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

	servers := []ICEServer{
		{
			URLs: []string{
				"stun:stun.l.google.com:19302",
				"stun:stun1.l.google.com:19302",
			},
		},
	}

	// Add configured TURN hosts (comma-separated for multi-region support e.g. "turn-us.prolead.io,turn-eu.prolead.io")
	hosts := strings.Split(u.turnHost, ",")
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if h != "" && h != "localhost" && h != "127.0.0.1" {
			servers = append(servers, ICEServer{
				URLs: []string{
					fmt.Sprintf("turn:%s:3478?transport=udp", h),
					fmt.Sprintf("turn:%s:3478?transport=tcp", h),
				},
				Username:   username,
				Credential: credential,
			})
		}
	}

	return servers, nil
}
