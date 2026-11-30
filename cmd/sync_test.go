package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeEnvFile(t *testing.T, content string) string {
	t.Helper()
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return envFile
}

func TestSyncCommand_HookTarget_PassesKeyAndValueViaEnv(t *testing.T) {
	envFile := writeEnvFile(t, "TEST_TOKEN=super-secret\n")

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync", "TEST_TOKEN",
		"-t", "hook",
		"--command", `[ "$XENV_KEY" = "TEST_TOKEN" ] && [ "$XENV_VALUE" = "super-secret" ] && echo "pushed $XENV_KEY"`,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sync failed: %v\noutput: %s", err, out)
	}
	if !strings.Contains(string(out), "pushed TEST_TOKEN") {
		t.Fatalf("expected hook command to confirm key, got: %s", out)
	}
}

func TestSyncCommand_HookTarget_SyncsAllFileKeys(t *testing.T) {
	envFile := writeEnvFile(t, "FIRST=one\nSECOND=two\n")

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync",
		"-t", "hook",
		"--command", `printf '%s\n' "$XENV_KEY"`,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sync failed: %v\noutput: %s", err, out)
	}
	if !strings.Contains(string(out), "Synced 2 variables") ||
		!strings.Contains(string(out), "FIRST") || !strings.Contains(string(out), "SECOND") {
		t.Fatalf("expected both keys synced, got: %s", out)
	}
}

func TestSyncCommand_NoKeysWithoutInputFileFails(t *testing.T) {
	// Syncing with no keys and no -i file would push the whole process
	// environment; it must be refused.
	cmd := exec.Command(bin, "sync", "-t", "hook", "--command", "true")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected refusal without keys or -i, got success: %s", out)
	}
	if !strings.Contains(string(out), "no keys given") {
		t.Fatalf("error should explain key requirement, got: %s", out)
	}
}

func TestSyncCommand_UnknownTargetFails(t *testing.T) {
	envFile := writeEnvFile(t, "K=v\n")

	cmd := exec.Command(bin, "-i", envFile, "sync", "K", "-t", "s3")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error for unknown target, got success: %s", out)
	}
	if !strings.Contains(string(out), "unknown target") {
		t.Fatalf("error should mention unknown target, got: %s", out)
	}
}

func TestSyncCommand_MissingKeyFails(t *testing.T) {
	envFile := writeEnvFile(t, "EXISTING=ok\n")

	cmd := exec.Command(bin, "-i", envFile, "sync", "MISSING_KEY", "-t", "hook", "--command", "true")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error for missing key, got success: %s", out)
	}
	if !strings.Contains(string(out), "not found") {
		t.Fatalf("error should mention missing key, got: %s", out)
	}
}

func TestSyncCommand_DryRunPushesNothing(t *testing.T) {
	envFile := writeEnvFile(t, "TEST_TOKEN=super-secret\n")

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync", "TEST_TOKEN",
		"-t", "hook",
		"--command", `echo "hook ran for $XENV_KEY"`,
		"--dry-run",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dry-run sync failed: %v\noutput: %s", err, out)
	}
	if !strings.Contains(string(out), "Would sync 1 variables") {
		t.Fatalf("expected dry-run report, got: %s", out)
	}
	if strings.Contains(string(out), "hook ran") {
		t.Fatalf("dry-run must not run the hook, got: %s", out)
	}
}

func TestSyncCommand_PrefixRenamesKeys(t *testing.T) {
	envFile := writeEnvFile(t, "TEST_TOKEN=super-secret\n")

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync", "TEST_TOKEN",
		"-t", "hook",
		"--command", `[ "$XENV_KEY" = "NDK_TEST_TOKEN" ] || exit 1`,
		"--prefix", "NDK_",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sync with prefix failed: %v\noutput: %s", err, out)
	}
}

// codemagicTestServer replays a minimal Codemagic v3 API: group
// listing/creation and bulk import. It records the imported variables and
// auth header for assertions.
type codemagicTestServer struct {
	server    *httptest.Server
	imported  map[string]string
	secure    string
	authToken string
}

func newCodemagicTestServer(t *testing.T) *codemagicTestServer {
	t.Helper()
	cs := &codemagicTestServer{}
	groupCreated := false
	cs.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/variable-groups"):
			cs.authToken = r.Header.Get("x-auth-token")
			if groupCreated {
				_, _ = w.Write([]byte(`[{"id":"g1","name":"deploy"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/variable-groups"):
			body, _ := io.ReadAll(r.Body)
			var payload struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(body, &payload)
			if payload.Name != "deploy" {
				t.Errorf("unexpected group name in create request: %q", payload.Name)
			}
			groupCreated = true
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"g1","name":"deploy"}`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/variable-groups/g1/variables"):
			if r.Header.Get("x-auth-token") == "" {
				t.Error("missing x-auth-token header on import request")
			}
			body, _ := io.ReadAll(r.Body)
			var payload struct {
				Secure    bool `json:"secure"`
				Variables []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"variables"`
			}
			_ = json.Unmarshal(body, &payload)
			cs.imported = map[string]string{}
			for _, v := range payload.Variables {
				cs.imported[v.Name] = v.Value
			}
			cs.secure = strconv.FormatBool(payload.Secure)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(cs.server.Close)
	return cs
}

func TestSyncCommand_CodemagicTarget_CreatesGroupAndImports(t *testing.T) {
	envFile := writeEnvFile(t, "API_KEY=abc123\n")
	cs := newCodemagicTestServer(t)

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync", "API_KEY",
		"-t", "codemagic",
		"--app-id", "app123",
		"--group", "deploy",
		"--api-url", cs.server.URL,
	)
	cmd.Env = append(os.Environ(), "CODEMAGIC_API_TOKEN=test-token")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sync failed: %v\noutput: %s", err, out)
	}

	if cs.imported["API_KEY"] != "abc123" {
		t.Fatalf("API_KEY not imported correctly: %v", cs.imported)
	}
	if cs.secure != "true" {
		t.Fatalf("variables should default to secure, got: %s", cs.secure)
	}
	if cs.authToken != "test-token" {
		t.Fatalf("expected x-auth-token from env, got %q", cs.authToken)
	}

	// Status output carries key names only, never values.
	if strings.Contains(string(out), "abc123") {
		t.Fatalf("value must not be printed, got: %s", out)
	}
	if !strings.Contains(string(out), "Synced 1 variables") {
		t.Fatalf("expected sync report, got: %s", out)
	}
}

func TestSyncCommand_CodemagicTarget_TokenFromSources(t *testing.T) {
	envFile := writeEnvFile(t, "API_KEY=abc123\nCODEMAGIC_TOKEN=file-token\n")
	var lastToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/variable-groups"):
			lastToken = r.Header.Get("x-auth-token")
			_, _ = w.Write([]byte(`[{"id":"g1","name":"deploy"}]`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/variable-groups/g1/variables"):
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync", "API_KEY",
		"-t", "codemagic",
		"--app-id", "app123",
		"--group", "deploy",
		"--token-key", "CODEMAGIC_TOKEN",
		"--api-url", server.URL,
	)
	// No CODEMAGIC_API_TOKEN in the environment; the token must come from
	// the secret file.
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sync failed: %v\noutput: %s", err, out)
	}
	if lastToken != "file-token" {
		t.Fatalf("expected token from secret file, got %q", lastToken)
	}
	if strings.Contains(string(out), "file-token") {
		t.Fatalf("token must not be printed, got: %s", out)
	}
}

func TestSyncCommand_CodemagicTarget_MissingTokenFails(t *testing.T) {
	envFile := writeEnvFile(t, "API_KEY=abc123\n")

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync", "API_KEY",
		"-t", "codemagic",
		"--app-id", "app123",
		"--group", "deploy",
	)
	// Explicitly strip CODEMAGIC_API_TOKEN.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error for missing token, got success: %s", out)
	}
	if !strings.Contains(string(out), "no API token") {
		t.Fatalf("error should mention missing token, got: %s", out)
	}
}

func TestSyncCommand_CodemagicTarget_APIErrorFails(t *testing.T) {
	envFile := writeEnvFile(t, "API_KEY=abc123\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	cmd := exec.Command(bin,
		"-i", envFile,
		"sync", "API_KEY",
		"-t", "codemagic",
		"--app-id", "app123",
		"--group", "deploy",
		"--api-url", server.URL,
	)
	cmd.Env = append(os.Environ(), "CODEMAGIC_API_TOKEN=bad-token")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error for API failure, got success: %s", out)
	}
	if !strings.Contains(string(out), "status 401") {
		t.Fatalf("error should report status, got: %s", out)
	}
}

func TestSyncCommand_CodemagicTarget_RequiresAppIDAndGroup(t *testing.T) {
	envFile := writeEnvFile(t, "API_KEY=abc123\n")

	cmd := exec.Command(bin, "-i", envFile, "sync", "API_KEY", "-t", "codemagic")
	cmd.Env = append(os.Environ(), "CODEMAGIC_API_TOKEN=test-token")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error for missing --app-id/--group, got success: %s", out)
	}
	if !strings.Contains(string(out), "--app-id") {
		t.Fatalf("error should mention --app-id, got: %s", out)
	}
}
