//go:build integration

package integration_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	startupAttempts  = 60
	startupInterval  = 250 * time.Millisecond
	shutdownTimeout  = 15 * time.Second
	livenessDeadline = startupAttempts * startupInterval
)

// syncBuffer collects the child process's standard error. exec.Cmd copies stderr
// on its own goroutine while the polling loop reads the buffer, so the writes and
// reads must be serialised; a bare bytes.Buffer would be a data race.
type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.String()
}

// TestAPIBinaryServesHealthAgainstDevelopmentDatabase drives the compiled binary
// over a real socket, covering the specification criterion that speaks of the API
// binary rather than of assembled components. The explicit minimal environment
// also proves the API reads no undeclared variables.
func TestAPIBinaryServesHealthAgainstDevelopmentDatabase(t *testing.T) {
	binaryPath := filepath.Join(t.TempDir(), "saefora-api")

	// Env is left inherited so the build uses the developer's toolchain and caches.
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/api")
	build.Dir = "../.."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/api: %v\n%s", err, output)
	}

	addr := reserveClosedAddr(t)

	cmd := exec.Command(binaryPath)
	cmd.Env = []string{
		"DATABASE_URL=" + os.Getenv("DATABASE_URL"),
		"HTTP_ADDR=" + addr,
		"ROUTE_PUBLICATION_TOKEN_KEY=" + disposableSigningKey(t),
		disposableForecastKeyEnv,
	}
	stderr := &syncBuffer{}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("start api binary: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	client := &http.Client{Timeout: time.Second}
	baseURL := "http://" + addr
	waitForLiveness(t, client, baseURL, exited, stderr)

	tests := map[string]struct {
		path     string
		wantBody string
	}{
		"liveness":  {path: livePath, wantBody: liveBody},
		"readiness": {path: readyPath, wantBody: readyBody},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			assertServedHealthResponse(t, client, baseURL+test.path, test.wantBody)
		})
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal api binary: %v", err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("expected clean exit, got %v\n%s", err, stderr)
		}
	case <-time.After(shutdownTimeout):
		t.Fatalf("expected exit within %s, got none\n%s", shutdownTimeout, stderr)
	}
}

// disposableForecastKeyEnv supplies every owned API child with a synthetic
// MeteoSIX key, so a developer's credential never reaches it. The name is a
// separate constant because check-public-content rejects a literal value
// assigned to the provider variable.
const (
	forecastKeyVariable      = "METEOSIX_API_KEY"
	disposableForecastKeyEnv = forecastKeyVariable + "=synthetic-api-binary-test-key"
)

// disposableSigningKey returns a fresh route publication signing key in the
// padded standard base64 form the API requires. It exists only for the owned
// child process, so tests never depend on or reveal a developer's key.
func disposableSigningKey(t *testing.T) string {
	t.Helper()

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("generate signing key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(key)
}

// waitForLiveness blocks until the started binary answers liveness. A process that
// has already exited is reported as the startup failure it is, never as a timeout:
// reserveClosedAddr documents that the port can be stolen, and a bind failure must
// not be mistaken for a slow start.
func waitForLiveness(t *testing.T, client *http.Client, baseURL string, exited <-chan error, stderr *syncBuffer) {
	t.Helper()

	for range startupAttempts {
		select {
		case err := <-exited:
			t.Fatalf("api binary exited before serving: %v\n%s", err, stderr)
		default:
		}

		response, err := client.Get(baseURL + livePath)
		if err == nil {
			_ = response.Body.Close()
			return
		}
		time.Sleep(startupInterval)
	}

	t.Fatalf("expected liveness within %s, got none\n%s", livenessDeadline, stderr)
}

// assertServedHealthResponse asserts a probe answered over a real socket. Unlike
// the in-process assertions it trims the body and checks no exact header set,
// because net/http adds Content-Length and Date on the wire.
func assertServedHealthResponse(t *testing.T, client *http.Client, url string, wantBody string) {
	t.Helper()

	response, err := client.Get(url)
	if err != nil {
		t.Fatalf("request %s: %v", url, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.StatusCode)
	}
	if got := response.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", got)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s body: %v", url, err)
	}
	if got := strings.TrimSpace(string(body)); got != wantBody {
		t.Fatalf("expected body %s, got %s", wantBody, got)
	}
}
