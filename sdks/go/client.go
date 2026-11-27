package proleadmeet

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	HeaderProLeadKey = "X-ProLead-Key"
	HeaderAPIKey     = "X-API-Key"
)

type Config struct {
	APIURL    string        `json:"api_url"`
	ClientURL string        `json:"client_url"`
	APIKey    string        `json:"api_key"`
	ProjectID string        `json:"project_id"`
	Secret    string        `json:"secret"`
	Timeout   time.Duration `json:"timeout"`
}

type Client struct {
	config     Config
	httpClient *http.Client
}

type Room struct {
	ID              string    `json:"id"`
	ProjectID       string    `json:"project_id"`
	Code            string    `json:"code"`
	Title           string    `json:"title"`
	IsActive        bool      `json:"is_active"`
	MaxParticipants int       `json:"max_participants"`
	CreatedAt       time.Time `json:"created_at"`
}

type CreateRoomOptions struct {
	Title      string `json:"title"`
	CustomCode string `json:"custom_code,omitempty"`
}

type ParticipantTokenOptions struct {
	RoomCode         string
	Name             string
	Role             string // "host", "speaker", "listener"
	RecordingAllowed bool
	TTL              time.Duration
}

type ParticipantMetric struct {
	PeerID            string     `json:"peer_id"`
	DisplayName       string     `json:"display_name"`
	Role              string     `json:"role"`
	JoinedAt          time.Time  `json:"joined_at"`
	LeftAt            *time.Time `json:"left_at,omitempty"`
	DurationSeconds   int64      `json:"duration_seconds"`
	DurationFormatted string     `json:"duration_formatted"`
	IsOnline          bool       `json:"is_online"`
}

type RoomMetrics struct {
	RoomCode               string              `json:"room_code"`
	IsActive               bool                `json:"is_active"`
	StartedAt              *time.Time          `json:"started_at,omitempty"`
	EndedAt                *time.Time          `json:"ended_at,omitempty"`
	DurationSeconds        int64               `json:"duration_seconds"`
	DurationFormatted      string              `json:"duration_formatted"`
	ActiveParticipantCount int                 `json:"active_participant_count"`
	TotalParticipantsSeen  int                 `json:"total_participants_seen"`
	Participants           []ParticipantMetric `json:"participants"`
}

type AISummaryActionItem struct {
	Task   string `json:"task"`
	Owner  string `json:"owner"`
	Status string `json:"status"`
}

type AISummaryResponse struct {
	RoomCode        string                `json:"room_code"`
	GeneratedAt     time.Time             `json:"generated_at"`
	Summary         string                `json:"summary"`
	KeyDecisions    []string              `json:"key_decisions"`
	ActionItems     []AISummaryActionItem `json:"action_items"`
	TopicsCovered   []string              `json:"topics_covered"`
	ParticipantMsgs int                   `json:"participant_message_count"`
}

type WebhookEvent struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Timestamp time.Time       `json:"timestamp"`
	Data      json.RawMessage `json:"data"`
}

func New(cfg Config) *Client {
	if cfg.APIURL == "" {
		cfg.APIURL = "http://localhost:8085/api/v1"
	}
	cfg.APIURL = strings.TrimRight(cfg.APIURL, "/")
	if cfg.ClientURL == "" {
		cfg.ClientURL = "http://localhost:4201"
	}
	cfg.ClientURL = strings.TrimRight(cfg.ClientURL, "/")
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	return &Client{
		config: cfg,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) setHeaders(req *http.Request) {
	if c.config.APIKey != "" {
		req.Header.Set(HeaderProLeadKey, c.config.APIKey)
		req.Header.Set(HeaderAPIKey, c.config.APIKey)
	}
	req.Header.Set("User-Agent", "ProLead-Meet-SDK-Go/1.0")
	req.Header.Set("Accept", "application/json")
}

// CreateRoom calls POST /api/v1/rooms
func (c *Client) CreateRoom(ctx context.Context, opts CreateRoomOptions) (*Room, error) {
	bodyData := map[string]string{
		"project_id":  c.config.ProjectID,
		"title":       opts.Title,
		"custom_code": opts.CustomCode,
	}
	b, err := json.Marshal(bodyData)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config.APIURL+"/rooms", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("prolead meet API error (%d): %s", resp.StatusCode, string(respBytes))
	}

	var room Room
	if err := json.NewDecoder(resp.Body).Decode(&room); err != nil {
		return nil, err
	}
	return &room, nil
}

// GetRoom calls GET /api/v1/rooms/{code}
func (c *Client) GetRoom(ctx context.Context, roomCode string) (*Room, error) {
	reqURL := fmt.Sprintf("%s/rooms/%s", c.config.APIURL, url.PathEscape(roomCode))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("room not found")
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("prolead meet API error (%d)", resp.StatusCode)
	}

	var room Room
	if err := json.NewDecoder(resp.Body).Decode(&room); err != nil {
		return nil, err
	}
	return &room, nil
}

// CloseRoom calls DELETE /api/v1/rooms/{code}
func (c *Client) CloseRoom(ctx context.Context, roomCode string) error {
	reqURL := fmt.Sprintf("%s/rooms/%s", c.config.APIURL, url.PathEscape(roomCode))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, reqURL, nil)
	if err != nil {
		return err
	}
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("failed to close room (%d)", resp.StatusCode)
	}
	return nil
}

// GenerateToken creates an authenticated cryptographic HMAC participant token (plt_...)
func (c *Client) GenerateToken(opts ParticipantTokenOptions) (string, error) {
	if c.config.Secret == "" {
		return "", errors.New("secret is required to generate participant token")
	}
	if opts.Role == "" {
		opts.Role = "speaker"
	}
	if opts.TTL <= 0 {
		opts.TTL = 2 * time.Hour
	}

	claims := map[string]interface{}{
		"project_id":        c.config.ProjectID,
		"room_code":         strings.ToLower(strings.TrimSpace(opts.RoomCode)),
		"name":              opts.Name,
		"role":              opts.Role,
		"recording_allowed": opts.RecordingAllowed,
		"exp":               time.Now().Add(opts.TTL).Unix(),
	}

	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, []byte(c.config.Secret))
	mac.Write([]byte(payloadB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return fmt.Sprintf("plt_%s.%s", payloadB64, sigB64), nil
}

// BuildRoomURL creates the full client URL with token and optional query params
func (c *Client) BuildRoomURL(roomCode, token string, extraParams map[string]string) string {
	base := fmt.Sprintf("%s/room/%s", c.config.ClientURL, roomCode)
	params := url.Values{}
	if token != "" {
		params.Set("token", token)
	}
	for k, v := range extraParams {
		params.Set(k, v)
	}
	if q := params.Encode(); q != "" {
		return base + "?" + q
	}
	return base
}

// GetRoomMetrics calls GET /api/v1/rooms/{code}/metrics
func (c *Client) GetRoomMetrics(ctx context.Context, roomCode string) (*RoomMetrics, error) {
	reqURL := fmt.Sprintf("%s/rooms/%s/metrics", c.config.APIURL, url.PathEscape(roomCode))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("metrics request failed (%d)", resp.StatusCode)
	}

	var metrics RoomMetrics
	if err := json.NewDecoder(resp.Body).Decode(&metrics); err != nil {
		return nil, err
	}
	return &metrics, nil
}

// GenerateAISummary calls POST /api/v1/meetings/summary
func (c *Client) GenerateAISummary(ctx context.Context, roomCode string, transcripts, chatMessages []string) (*AISummaryResponse, error) {
	bodyData := map[string]interface{}{
		"room_code":     roomCode,
		"transcripts":   transcripts,
		"chat_messages": chatMessages,
	}
	b, err := json.Marshal(bodyData)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config.APIURL+"/meetings/summary", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("AI summary error (%d): %s", resp.StatusCode, string(respBytes))
	}

	var summary AISummaryResponse
	if err := json.NewDecoder(resp.Body).Decode(&summary); err != nil {
		return nil, err
	}
	return &summary, nil
}

// VerifyWebhookSignature verifies HMAC-SHA256 signature from ProLead Meet webhooks
func VerifyWebhookSignature(payload []byte, signatureHeader, secret string) bool {
	if secret == "" || signatureHeader == "" {
		return false
	}
	sigParts := strings.Split(signatureHeader, "=")
	rawSig := signatureHeader
	if len(sigParts) == 2 && sigParts[0] == "sha256" {
		rawSig = sigParts[1]
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expectedSig := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(rawSig), []byte(expectedSig))
}
