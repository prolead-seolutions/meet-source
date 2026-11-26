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
	"log"
	"net"
	"net/http"
	"os"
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

// NewSafeHTTPClient returns an HTTP client whose DialContext blocks loopback and private network IPs.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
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
				if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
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
