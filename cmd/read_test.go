package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadJSONReportsFileSource(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("XENV_FILE_ONLY=file-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "-i", envFile, "read", "--json")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("read failed: %v\nstderr: %s", err, out)
	}

	var payload struct {
		Source string            `json:"source"`
		Keys   map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &payload); err != nil {
		t.Fatalf("failed to parse JSON output: %v\noutput: %s", err, out)
	}

	if payload.Source != envFile {
		t.Errorf("expected source %q, got %q", envFile, payload.Source)
	}
	if got, ok := payload.Keys["XENV_FILE_ONLY"]; !ok || got != "<redacted>" {
		t.Errorf("expected XENV_FILE_ONLY to be <redacted>, got %q (found: %t)", got, ok)
	}
}

func TestReadJSONReportsEnvironmentSource(t *testing.T) {
	t.Setenv("XENV_ENV_ONLY", "env-only")

	cmd := exec.Command(bin, "read", "--json")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("read failed: %v\nstderr: %s", err, out)
	}

	var payload struct {
		Source string            `json:"source"`
		Keys   map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &payload); err != nil {
		t.Fatalf("failed to parse JSON output: %v\noutput: %s", err, out)
	}

	if payload.Source != sourceEnvironment {
		t.Errorf("expected source %q, got %q", sourceEnvironment, payload.Source)
	}
	if got, ok := payload.Keys["XENV_ENV_ONLY"]; !ok || got != "<redacted>" {
		t.Errorf("expected XENV_ENV_ONLY to be <redacted>, got %q (found: %t)", got, ok)
	}
}

func TestReadWarnsWhenInputFileMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	cmd := exec.Command(bin, "-i", missing, "read", "--json")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("read failed: %v\nstderr: %s", err, stderr.String())
	}

	if !strings.Contains(stderr.String(), "Warning") {
		t.Errorf("expected a fallback warning on stderr, got: %s", stderr.String())
	}

	var payload struct {
		Source string `json:"source"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &payload); err != nil {
		t.Fatalf("failed to parse JSON output: %v\noutput: %s", err, out)
	}

	if payload.Source != sourceEnvironment {
		t.Errorf("expected source %q after fallback, got %q", sourceEnvironment, payload.Source)
	}
}

func TestReadPlainOutputNotesSourceOnStderr(t *testing.T) {
	cmd := exec.Command(bin, "read")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("read failed: %v\nstderr: %s", err, stderr.String())
	}

	if !strings.Contains(stderr.String(), "source: "+sourceEnvironment) {
		t.Errorf("expected a source note on stderr, got: %s", stderr.String())
	}
}
