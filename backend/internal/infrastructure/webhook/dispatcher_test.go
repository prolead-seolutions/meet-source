package webhook

import (
	"net/http"
	"os"
	"testing"
	"time"
)

func TestNewSafeHTTPClientBlocksPrivateAndLoopbackTargets(t *testing.T) {
	os.Setenv("PROLEAD_ENV", "production")
	defer os.Unsetenv("PROLEAD_ENV")

	client := NewSafeHTTPClient(2 * time.Second)

	blockedTargets := []string{
		"http://127.0.0.1:8080/hook",
		"http://localhost:8080/hook",
		"http://10.0.0.1/hook",
		"http://192.168.1.1/hook",
	}

	for _, target := range blockedTargets {
		req, err := http.NewRequest(http.MethodPost, target, nil)
		if err != nil {
			t.Fatalf("failed to build request for %s: %v", target, err)
		}
		if _, err := client.Do(req); err == nil {
			t.Errorf("expected SSRF protection error for %s in production, got nil", target)
		}
	}
}
