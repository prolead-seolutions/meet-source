package logger

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Level represents log severity matching Prolead Logger schema
type Level string

const (
	LevelTrace Level = "TRACE"
	LevelDebug Level = "DEBUG"
	LevelInfo  Level = "INFO"
	LevelWarn  Level = "WARN"
	LevelError Level = "ERROR"
	LevelFatal Level = "FATAL"
)

// HTTPMetadata contains HTTP request context
type HTTPMetadata struct {
	Method     string `json:"method,omitempty"`
	Path       string `json:"path,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
	ClientIP   string `json:"client_ip,omitempty"`
	UserAgent  string `json:"user_agent,omitempty"`
}

// LogPayload represents a single structured log entry for Prolead Logger
type LogPayload struct {
	AppID       string                 `json:"app_id,omitempty"`
	Timestamp   *time.Time             `json:"timestamp,omitempty"`
	Level       string                 `json:"level"`
	Service     string                 `json:"service,omitempty"`
	Environment string                 `json:"environment,omitempty"`
	Message     string                 `json:"message"`
	TraceID     string                 `json:"trace_id,omitempty"`
	SpanID      string                 `json:"span_id,omitempty"`
	HTTP        *HTTPMetadata          `json:"http,omitempty"`
	Context     map[string]interface{} `json:"context,omitempty"`
	StackTrace  string                 `json:"stack_trace,omitempty"`
	Tags        []string               `json:"tags,omitempty"`
}

// Config defines SDK options
type Config struct {
	ServerURL     string        // Default: "http://localhost:8090"
	APIKey        string        // Optional API key
	Service       string        // e.g. "prolead-meet"
	Environment   string        // e.g. "development"
	BatchSize     int           // Default: 25
	FlushInterval time.Duration // Default: 1 second
	HTTPClient    *http.Client
}

// Client handles background batching and sending to Prolead Logger
type Client struct {
	cfg        Config
	bufferCh   chan *LogPayload
	wg         sync.WaitGroup
	ctx        context.Context
	cancel     context.CancelFunc
	httpClient *http.Client
}

var (
	defaultClient *Client
	once          sync.Once
)

// Default returns the singleton Prolead Logger client instance for ProLead Meet
func Default() *Client {
	once.Do(func() {
		serverURL := os.Getenv("PROLEAD_LOGGER_URL")
		if serverURL == "" {
			serverURL = "http://localhost:8090"
		}
		service := os.Getenv("PROLEAD_LOGGER_SERVICE")
		if service == "" {
			service = "prolead-meet"
		}
		apiKey := os.Getenv("PROLEAD_LOGGER_API_KEY")
		if apiKey == "" {
			apiKey = "pl_live_e15feddd8fa93667fc56e30d0eea81fb"
		}
		env := os.Getenv("PROLEAD_ENV")
		if env == "" {
			env = "development"
		}

		defaultClient = NewClient(Config{
			ServerURL:     serverURL,
			APIKey:        apiKey,
			Service:       service,
			Environment:   env,
			BatchSize:     25,
			FlushInterval: 1 * time.Second,
		})
	})
	return defaultClient
}

// NewClient initializes a new Prolead Logger client
func NewClient(cfg Config) *Client {
	if cfg.ServerURL == "" {
		cfg.ServerURL = "http://localhost:8090"
	}
	if cfg.Service == "" {
		cfg.Service = "prolead-meet"
	}
	if cfg.Environment == "" {
		cfg.Environment = "development"
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 25
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 1 * time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 3 * time.Second}
	}

	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		cfg:        cfg,
		bufferCh:   make(chan *LogPayload, 5000),
		ctx:        ctx,
		cancel:     cancel,
		httpClient: cfg.HTTPClient,
	}

	c.wg.Add(1)
	go c.batchFlusher()
	return c
}

// Log queues a log payload asynchronously without blocking the caller
func (c *Client) Log(payload *LogPayload) {
	if payload == nil {
		return
	}
	if payload.Service == "" {
		payload.Service = c.cfg.Service
	}
	if payload.Environment == "" {
		payload.Environment = c.cfg.Environment
	}
	if payload.Timestamp == nil {
		now := time.Now().UTC()
		payload.Timestamp = &now
	}

	select {
	case c.bufferCh <- payload:
	default:
		// Saturated buffer: drop to avoid slowing real-time media engine
	}
}

// Info logs an informational message
func (c *Client) Info(msg string, ctxData map[string]interface{}) {
	c.Log(&LogPayload{Level: string(LevelInfo), Message: msg, Context: ctxData})
}

// Warn logs a warning message
func (c *Client) Warn(msg string, ctxData map[string]interface{}) {
	c.Log(&LogPayload{Level: string(LevelWarn), Message: msg, Context: ctxData})
}

// Error logs an error message
func (c *Client) Error(msg string, stackTrace string, ctxData map[string]interface{}) {
	c.Log(&LogPayload{Level: string(LevelError), Message: msg, StackTrace: stackTrace, Context: ctxData})
}

// Close flushes remaining logs and cleanly stops workers
func (c *Client) Close() {
	if c.cancel != nil {
		c.cancel()
		c.wg.Wait()
	}
}

func (c *Client) batchFlusher() {
	defer c.wg.Done()
	ticker := time.NewTicker(c.cfg.FlushInterval)
	defer ticker.Stop()

	batch := make([]*LogPayload, 0, c.cfg.BatchSize)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		toSend := make([]*LogPayload, len(batch))
		copy(toSend, batch)
		batch = batch[:0]
		go c.sendBatch(toSend)
	}

	for {
		select {
		case <-c.ctx.Done():
			for {
				select {
				case item := <-c.bufferCh:
					batch = append(batch, item)
					if len(batch) >= c.cfg.BatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		case item := <-c.bufferCh:
			batch = append(batch, item)
			if len(batch) >= c.cfg.BatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (c *Client) sendBatch(batch []*LogPayload) {
	data, err := json.Marshal(batch)
	if err != nil {
		return
	}

	endpoint := fmt.Sprintf("%s/api/v1/ingest", strings.TrimRight(c.cfg.ServerURL, "/"))
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return
	}

	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("X-API-Key", c.cfg.APIKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
}

type statusWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *statusWriter) WriteHeader(status int) {
	w.statusCode = status
	w.ResponseWriter.WriteHeader(status)
}

// Hijack delegates to the underlying http.Hijacker so WebSocket upgrades succeed.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("underlying ResponseWriter does not implement http.Hijacker")
	}
	return hj.Hijack()
}

// Flush delegates to the underlying http.Flusher for streaming responses.
func (w *statusWriter) Flush() {
	if fl, ok := w.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

// Unwrap returns the underlying http.ResponseWriter for http.ResponseController.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// Middleware returns an HTTP middleware that streams all requests to Prolead Logger
func Middleware(serviceName ...string) func(http.Handler) http.Handler {
	svc := "prolead-meet"
	if len(serviceName) > 0 && serviceName[0] != "" {
		svc = serviceName[0]
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, statusCode: http.StatusOK}

			traceID := r.Header.Get("X-Trace-ID")
			if traceID == "" {
				traceID = r.Header.Get("traceparent")
			}

			next.ServeHTTP(sw, r)

			// Skip polling health checks
			if r.URL.Path == "/health" || r.URL.Path == "/metrics" || r.URL.Path == "/favicon.ico" {
				return
			}

			duration := time.Since(start).Milliseconds()
			lvl := LevelInfo
			if sw.statusCode >= 500 {
				lvl = LevelError
			} else if sw.statusCode >= 400 {
				lvl = LevelWarn
			}

			client := Default()
			client.Log(&LogPayload{
				Service: svc,
				Level:   string(lvl),
				Message: fmt.Sprintf("[%s] %s %s -> %d (%dms)", svc, r.Method, r.URL.Path, sw.statusCode, duration),
				TraceID: traceID,
				HTTP: &HTTPMetadata{
					Method:     r.Method,
					Path:       r.URL.Path,
					StatusCode: sw.statusCode,
					DurationMs: duration,
					ClientIP:   r.RemoteAddr,
					UserAgent:  r.UserAgent(),
				},
				Context: map[string]interface{}{
					"room_code": r.URL.Query().Get("roomCode"),
				},
			})
		})
	}
}
