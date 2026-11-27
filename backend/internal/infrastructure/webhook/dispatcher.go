package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type Event struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"` // e.g. "room.created", "participant.joined", "participant.left"
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data"`
}

type FailedDelivery struct {
	ID         string    `json:"id"`
	EventID    string    `json:"event_id"`
	Type       string    `json:"type"`
	WebhookURL string    `json:"webhook_url"`
	Payload    string    `json:"payload"`
	StatusCode int       `json:"status_code"`
	LastError  string    `json:"last_error"`
	Attempts   int       `json:"attempts"`
	FailedAt   time.Time `json:"failed_at"`
}

type Dispatcher interface {
	Dispatch(webhookURL string, eventType string, data any)
	GetFailedDeliveries() []FailedDelivery
	ReplayFailedDelivery(id string) (*FailedDelivery, error)
}

type asyncDispatcher struct {
	client    *http.Client
	queue     chan dispatchJob
	secret    string
	dlqMu     sync.RWMutex
	dlqEvents []FailedDelivery
}

type dispatchJob struct {
	url   string
	event Event
}

// NewSafeHTTPClient returns an HTTP client whose DialContext blocks loopback and private network IPs.
// In development mode (PROLEAD_ENV != "production"), loopback and localhost connections are permitted for local integrations.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	isProd := os.Getenv("PROLEAD_ENV") == "production"
	safeTransport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if isProd && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()) {
					return nil, errors.New("SSRF protection: webhook target resolved to restricted internal/private IP")
				}
			}
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: safeTransport,
	}
}

func NewDispatcher(secret string, bufferSize int) Dispatcher {
	if secret == "" {
		if os.Getenv("PROLEAD_ENV") == "production" {
			log.Fatal("[Webhook] WEBHOOK_SECRET must be set in production")
		}
		log.Println("[Webhook] WARNING: WEBHOOK_SECRET not set, using development fallback secret")
		secret = "prolead_webhook_default_secret"
	}

	d := &asyncDispatcher{
		client: NewSafeHTTPClient(10 * time.Second),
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

	// URL-based event filtering query param e.g. "?events=recording.ready,room.closed"
	if strings.Contains(webhookURL, "events=") {
		parsed, err := url.Parse(webhookURL)
		if err == nil {
			allowed := parsed.Query().Get("events")
			if allowed != "" && !strings.Contains(allowed, eventType) && !strings.Contains(allowed, "*") {
				// Suppressed by subscriber's event filter
				return
			}
		}
	}

	// Fix #3: use crypto/rand for unpredictable event IDs
	event := Event{
		ID:        secureRandomHex(12),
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

	// Sign payload with HMAC-SHA256
	h := hmac.New(sha256.New, []byte(d.secret))
	h.Write(bodyBytes)
	signature := "sha256=" + hex.EncodeToString(h.Sum(nil))

	maxRetries := 3
	backoff := 500 * time.Millisecond

	for attempt := 1; attempt <= maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, webhookURL, bytes.NewReader(bodyBytes))
		if err != nil {
			return
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "ProLead-Meet-Webhook/1.0")
		req.Header.Set("X-ProLead-Event", event.Type)
		req.Header.Set("X-ProLead-Event-ID", event.ID)
		req.Header.Set("X-ProLead-Signature", signature)
		req.Header.Set("X-ProLead-Signature-256", signature)
		req.Header.Set("X-ProLead-Delivery-Attempt", fmt.Sprintf("%d", attempt))
		req.Header.Set("X-ProLead-Timestamp", fmt.Sprintf("%d", event.Timestamp.Unix()))

		resp, err := d.client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				log.Printf("[Webhook] Delivered event %s to %s (Status: %d, attempt %d)", event.Type, webhookURL, resp.StatusCode, attempt)
				return
			}
			log.Printf("[Webhook] Attempt %d failed for %s (Status: %d)", attempt, webhookURL, resp.StatusCode)
		} else {
			log.Printf("[Webhook] Attempt %d error for %s: %v", attempt, webhookURL, err)
		}

		if attempt < maxRetries {
			time.Sleep(backoff)
			backoff *= 2
		}
	}

	log.Printf("[Webhook] Event %s permanently failed delivery to %s after %d attempts", event.Type, webhookURL, maxRetries)

	// Record failed delivery in DLQ
	d.dlqMu.Lock()
	failed := FailedDelivery{
		ID:         fmt.Sprintf("dlq_%d", time.Now().UnixNano()),
		EventID:    event.ID,
		Type:       event.Type,
		WebhookURL: webhookURL,
		Payload:    string(bodyBytes),
		Attempts:   maxRetries,
		FailedAt:   time.Now().UTC(),
	}
	d.dlqEvents = append([]FailedDelivery{failed}, d.dlqEvents...)
	if len(d.dlqEvents) > 100 {
		d.dlqEvents = d.dlqEvents[:100]
	}
	d.dlqMu.Unlock()
}

func (d *asyncDispatcher) GetFailedDeliveries() []FailedDelivery {
	d.dlqMu.RLock()
	defer d.dlqMu.RUnlock()
	res := make([]FailedDelivery, len(d.dlqEvents))
	copy(res, d.dlqEvents)
	return res
}

func (d *asyncDispatcher) ReplayFailedDelivery(id string) (*FailedDelivery, error) {
	d.dlqMu.Lock()
	var target *FailedDelivery
	var targetIdx = -1
	for idx, item := range d.dlqEvents {
		if item.ID == id {
			target = &d.dlqEvents[idx]
			targetIdx = idx
			break
		}
	}
	d.dlqMu.Unlock()

	if target == nil {
		return nil, errors.New("dead letter event not found")
	}

	var event Event
	if err := json.Unmarshal([]byte(target.Payload), &event); err != nil {
		event = Event{
			ID:        target.EventID,
			Type:      target.Type,
			Timestamp: time.Now().UTC(),
			Data:      map[string]string{"raw": target.Payload},
		}
	}

	// Trigger immediate async redispatch
	d.Dispatch(target.WebhookURL, event.Type, event.Data)

	d.dlqMu.Lock()
	if targetIdx >= 0 && targetIdx < len(d.dlqEvents) {
		d.dlqEvents = append(d.dlqEvents[:targetIdx], d.dlqEvents[targetIdx+1:]...)
	}
	d.dlqMu.Unlock()

	return target, nil
}

// secureRandomHex returns n cryptographically random bytes encoded as hex. Fix #3.
func secureRandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// Fallback: time-based (still better than deterministic loop)
		return hex.EncodeToString([]byte(time.Now().String()))[:n*2]
	}
	return hex.EncodeToString(b)
}
