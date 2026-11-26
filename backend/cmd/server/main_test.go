package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFiles_DoesNotOverrideExistingEnv(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), ".env")
	content := "# comment\nPORT=9090\nTOKEN_SECRET=\"abc123\"\nEXISTING_KEY=from_file\n"
	if err := os.WriteFile(envPath, []byte(content), 0600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	t.Setenv("EXISTING_KEY", "from_os")
	t.Setenv("PORT", "")
	t.Setenv("TOKEN_SECRET", "")

	loadEnvFiles(envPath)

	if got := os.Getenv("PORT"); got != "9090" {
		t.Fatalf("expected PORT=9090, got %q", got)
	}
	if got := os.Getenv("TOKEN_SECRET"); got != "abc123" {
		t.Fatalf("expected TOKEN_SECRET=abc123, got %q", got)
	}
	if got := os.Getenv("EXISTING_KEY"); got != "from_os" {
		t.Fatalf("expected EXISTING_KEY=from_os, got %q", got)
	}
}
