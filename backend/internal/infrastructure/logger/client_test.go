package logger

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type hijackableRecorder struct {
	*httptest.ResponseRecorder
	hijacked bool
}

func (h *hijackableRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h.hijacked = true
	return nil, nil, nil
}

func TestStatusWriterImplementsHijackerAndFlusher(t *testing.T) {
	rec := &hijackableRecorder{ResponseRecorder: httptest.NewRecorder()}
	var sw http.ResponseWriter = &statusWriter{ResponseWriter: rec, statusCode: http.StatusOK}

	hj, ok := sw.(http.Hijacker)
	if !ok {
		t.Fatal("statusWriter must implement http.Hijacker for WebSocket upgrades")
	}
	if _, _, err := hj.Hijack(); err != nil {
		t.Fatalf("Hijack returned unexpected error: %v", err)
	}
	if !rec.hijacked {
		t.Fatal("expected Hijack to delegate to underlying ResponseWriter")
	}

	if _, ok := sw.(http.Flusher); !ok {
		t.Fatal("statusWriter must implement http.Flusher")
	}
}
