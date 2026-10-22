//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
)

const keyVariable = "ROUTE_PUBLICATION_TOKEN_KEY"

func TestRouteExperienceEvaluationBinary_RefusesInvalidKeysBeforeListening(t *testing.T) {
	binary := buildAPIBinary(t)
	valid := disposableSigningKey(t)
	for name, key := range map[string]*string{
		"absent":       nil,
		"blank":        ptr(""),
		"malformed":    ptr("not-a-key!"),
		"unpadded":     ptr(strings.TrimRight(valid, "=")),
		"surrounded":   ptr(" " + valid + " "),
		"31 bytes":     ptr(randomKey(t, 31)),
		"33 bytes":     ptr(randomKey(t, 33)),
		"URL alphabet": ptr(strings.NewReplacer("+", "-", "/", "_").Replace(randomKeyWithURLRunes(t))),
	} {
		assertRefusedKey(t, binary, name, key)
	}
}

// assertRefusedKey starts binary with key, or without the variable when key
// is nil, and requires the configuration exit status before anything listens,
// naming the variable but never its value.
func assertRefusedKey(t *testing.T, binary, name string, key *string) {
	t.Helper()
	addr := reserveClosedAddr(t)
	env := []string{"DATABASE_URL=" + os.Getenv("DATABASE_URL"), "HTTP_ADDR=" + addr, disposableForecastKeyEnv}
	if key != nil {
		env = append(env, keyVariable+"="+*key)
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary)
	cmd.Env = env
	output, err := cmd.CombinedOutput()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Errorf("%s: exit %v, want configuration status 2\n%s", name, err, output)
	}
	if !strings.Contains(string(output), keyVariable) {
		t.Errorf("%s: output does not name the variable:\n%s", name, output)
	}
	if key != nil && strings.TrimSpace(*key) != "" && strings.Contains(string(output), strings.TrimSpace(*key)) {
		t.Errorf("%s: output reveals the key:\n%s", name, output)
	}
	if response, err := (&http.Client{Timeout: time.Second}).Get("http://" + addr + livePath); err == nil {
		_ = response.Body.Close()
		t.Errorf("%s: something listens on the refused API address", name)
	}
}

func TestRouteExperienceEvaluationBinary_ServesHealthWithoutDatabase(t *testing.T) {
	binary := buildAPIBinary(t)
	key := disposableSigningKey(t)
	api := startAPIBinary(t, binary, unreachableDatabaseURL(t), key)

	assertBinaryStatus(t, api, livePath, http.StatusOK)
	assertBinaryStatus(t, api, readyPath, http.StatusServiceUnavailable)
	if status, _ := api.evaluation(t, uuid.New()); status != http.StatusInternalServerError {
		t.Errorf("evaluation without a database = %d, want the generic 500", status)
	}
	if logs := api.stop(t); strings.Contains(logs, key) {
		t.Errorf("API output reveals the signing key:\n%s", logs)
	}
}

func TestRouteExperienceEvaluationBinary_SignsStableTokensAcrossRestarts(t *testing.T) {
	f := newStagingFixture(t)
	routeID, _ := f.publishEvaluatedRoute(t, 3, 180)
	binary := buildAPIBinary(t)
	key, other := disposableSigningKey(t), disposableSigningKey(t)

	first := servedToken(t, binary, key, routeID)
	if again := servedToken(t, binary, key, routeID); again != first {
		t.Errorf("token after restart = %q, want %q", again, first)
	}
	if rotated := servedToken(t, binary, other, routeID); rotated == first {
		t.Errorf("token %q survived a key rotation", rotated)
	}
}

// servedToken starts the compiled API with key, returns the publication token
// of routeID's evaluation and checks an absent route is a 404, then stops it.
func servedToken(t *testing.T, binary, key string, routeID uuid.UUID) string {
	t.Helper()
	api := startAPIBinary(t, binary, os.Getenv("DATABASE_URL"), key)
	status, body := api.evaluation(t, routeID)
	token, _ := body["publicationToken"].(string)
	if status != http.StatusOK || len(token) != 43 {
		t.Fatalf("evaluation = %d %v, want 200 with a token", status, body)
	}
	if status, _ := api.evaluation(t, uuid.New()); status != http.StatusNotFound {
		t.Errorf("absent route = %d, want 404", status)
	}
	if logs := api.stop(t); strings.Contains(logs, key) || strings.Contains(logs, routeID.String()) {
		t.Errorf("API output reveals the key or the route:\n%s", logs)
	}
	return token
}

// apiProcess is a started compiled API owned by one test.
type apiProcess struct {
	baseURL string
	client  *http.Client
	stderr  *syncBuffer
	cmd     *exec.Cmd
	exited  <-chan error
}

func buildAPIBinary(t *testing.T) string {
	t.Helper()
	binaryPath := filepath.Join(t.TempDir(), "saefora-api")
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/api")
	build.Dir = "../.."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/api: %v\n%s", err, output)
	}
	return binaryPath
}

// startAPIBinary starts binary with only the declared environment and waits
// for liveness. Cleanup kills a process the test did not stop.
func startAPIBinary(t *testing.T, binary, databaseURL, key string) *apiProcess {
	t.Helper()
	addr := reserveClosedAddr(t)
	cmd := exec.Command(binary)
	cmd.Env = []string{"DATABASE_URL=" + databaseURL, "HTTP_ADDR=" + addr, keyVariable + "=" + key, disposableForecastKeyEnv}
	stderr := &syncBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start api binary: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	api := &apiProcess{baseURL: "http://" + addr, client: &http.Client{Timeout: 10 * time.Second}, stderr: stderr, cmd: cmd, exited: exited}
	waitForLiveness(t, api.client, api.baseURL, exited, stderr)
	return api
}

// evaluation requests routeID's evaluation over the socket and checks the
// delivered response against the contract.
func (a *apiProcess) evaluation(t *testing.T, routeID uuid.UUID) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, a.baseURL+"/api/v1/routes/"+routeID.String()+"/evaluation", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := a.client.Do(request)
	if err != nil {
		t.Fatalf("request evaluation: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read evaluation: %v", err)
	}
	// The contract router resolves paths, not absolute client URLs.
	validateEvaluationResponse(t, httptest.NewRequest(http.MethodGet, request.URL.Path, nil), response.StatusCode, response.Header, raw)
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode evaluation: %v", err)
	}
	return response.StatusCode, body
}

// stop terminates the process, requires a clean exit and returns its output.
func (a *apiProcess) stop(t *testing.T) string {
	t.Helper()
	if err := a.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal api binary: %v", err)
	}
	select {
	case err := <-a.exited:
		if err != nil {
			t.Fatalf("expected clean exit, got %v\n%s", err, a.stderr)
		}
	case <-time.After(shutdownTimeout):
		t.Fatalf("expected exit within %s\n%s", shutdownTimeout, a.stderr)
	}
	return a.stderr.String()
}

func assertBinaryStatus(t *testing.T, api *apiProcess, path string, want int) {
	t.Helper()
	response, err := api.client.Get(api.baseURL + path)
	if err != nil {
		t.Fatalf("request %s: %v", path, err)
	}
	_ = response.Body.Close()
	if response.StatusCode != want {
		t.Errorf("%s = %d, want %d", path, response.StatusCode, want)
	}
}

func randomKey(t *testing.T, size int) string {
	t.Helper()
	key := make([]byte, size)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(key)
}

// randomKeyWithURLRunes returns a valid 32-byte key whose encoding contains
// '+' or '/', so its URL-alphabet spelling differs from the canonical one.
func randomKeyWithURLRunes(t *testing.T) string {
	t.Helper()
	for {
		if key := randomKey(t, 32); strings.ContainsAny(key, "+/") {
			return key
		}
	}
}
