package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type Event struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"` // e.g. "room.created", "participant.joined", "participant.left"
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data"`
}

type Dispatcher interface {
	Dispatch(webhookURL string, eventType string, data any)
}

type asyncDispatcher struct {
	client *http.Client
	queue  chan dispatchJob
	secret string
}

type dispatchJob struct {
	url   string
	event Event
}

func NewDispatcher(secret string, bufferSize int) Dispatcher {
	if secret == "" {
		secret = "prolead_webhook_default_secret"
	}
	d := &asyncDispatcher{
		client: &http.Client{Timeout: 10 * time.Second},
		queue:  make(chan dispatchJob, bufferSize),
		secret: secret,
	}

	// Start worker pool
	for i := 0; i < 3; i++ {
		go d.worker()
	}

	return d
}

func (d *asyncDispatcher) Dispatch(webhookURL string, eventType string, data any) {
	if webhookURL == "" {
		return
	}

	event := Event{
		ID:        hex.EncodeToString(randomBytes(12)),
		Type:      eventType,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}

	select {
	case d.queue <- dispatchJob{url: webhookURL, event: event}:
	default:
		log.Printf("[Webhook] Queue full, dropped event: %s", eventType)
	}
}

func (d *asyncDispatcher) worker() {
	for job := range d.queue {
		d.send(job.url, job.event)
	}
}

func (d *asyncDispatcher) send(webhookURL string, event Event) {
	bodyBytes, err := json.Marshal(event)
	if err != nil {
		return
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, webhookURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ProLead-Meet-Webhook/1.0")
	req.Header.Set("X-ProLead-Event", event.Type)

	// Sign payload with HMAC-SHA256
	h := hmac.New(sha256.New, []byte(d.secret))
	h.Write(bodyBytes)
	signature := hex.EncodeToString(h.Sum(nil))
	req.Header.Set("X-ProLead-Signature", signature)

	resp, err := d.client.Do(req)
	if err != nil {
		log.Printf("[Webhook] Failed to deliver event %s to %s: %v", event.Type, webhookURL, err)
		return
	}
	_ = resp.Body.Close()
	log.Printf("[Webhook] Delivered event %s to %s (Status: %d)", event.Type, webhookURL, resp.StatusCode)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 31)
	}
	return b
}
