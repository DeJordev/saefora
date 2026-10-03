// Package caddytest runs the Caddy version pinned in tools/caddy/go.mod with
// the shared route guard fragment, for tests that prove the guard against a
// stubbed or a real availability check. Every process, temporary directory
// and connection it starts belongs to the calling test and ends at cleanup.
package caddytest

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	startupAttempts  = 120
	siteAddrAttempts = 10
	startupInterval  = 100 * time.Millisecond
	shutdownTimeout  = 10 * time.Second
)

// repoRoot is the repository root, located from this file so that tests in
// any package resolve the pinned tool and the fragment alike.
var repoRoot = func() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}()

// syncBuffer collects Caddy's output, written by exec's copying goroutine while
// a failing test reads it.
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

// PublicationToken derives a deterministic token with the production shape:
// unpadded base64url of a 32-byte digest, 43 characters.
func PublicationToken(seed string) string {
	sum := sha256.Sum256([]byte(seed))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// WriteTree creates files under root from a map of slash-separated relative
// paths to contents.
func WriteTree(t *testing.T, root string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

// caddyBinary resolves the Caddy executable pinned in tools/caddy/go.mod,
// building it into the Go cache when needed. Running the binary directly,
// rather than through `go tool`, lets the test signal Caddy itself.
func caddyBinary(t *testing.T) string {
	t.Helper()

	cmd := exec.Command("go", "tool", "-modfile=tools/caddy/go.mod", "-n", "caddy")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			t.Fatalf("resolve pinned caddy: %v\n%s", err, exitErr.Stderr)
		}
		t.Fatalf("resolve pinned caddy: %v", err)
	}

	return strings.TrimSpace(string(output))
}

// ReserveClosedAddr returns a loopback address that was free a moment ago.
// Another process can take it before Caddy binds; Start then reports the
// exit instead of a timeout.
func ReserveClosedAddr(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve loopback port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release loopback port: %v", err)
	}

	return addr
}

// reserveSiteAddr reserves the site address, never reusing checkAddr: a check
// address reserved and released earlier may be handed out again, and Caddy
// would then ask itself for availability instead of the intended upstream.
func reserveSiteAddr(t *testing.T, checkAddr string) string {
	t.Helper()

	for range siteAddrAttempts {
		if addr := ReserveClosedAddr(t); addr != checkAddr {
			return addr
		}
	}
	t.Fatalf("no site address distinct from %s after %d attempts", checkAddr, siteAddrAttempts)

	return ""
}

// siteConfig is the minimal site the harness wraps around the shared fragment.
// It mirrors what the production site must provide: the import, a fallback
// file server for the public root and error pages with their own root.
const siteConfig = `{
	admin off
	auto_https off
	persist_config off
}

import %[1]s

http://%[2]s {
	root * %[3]s
	import saefora_route_guard %[4]s %[5]s
	handle {
		file_server
	}
	handle_errors {
		root * %[3]s
		@notFound expression {err.status_code} == 404
		handle @notFound {
			rewrite * /404.html
			file_server
		}
		handle {
			respond "{err.status_code}"
		}
	}
}
`

// Start runs the pinned Caddy against the shared fragment and returns the
// site's base URL. The process is owned by the test and stopped at cleanup.
func Start(t *testing.T, checkAddr, siteRoot, artifactRoot string) string {
	t.Helper()

	binary := caddyBinary(t)
	fragment, err := filepath.Abs(filepath.Join(repoRoot, "deploy", "caddy", "route-guard.caddy"))
	if err != nil {
		t.Fatalf("resolve fragment path: %v", err)
	}
	home := t.TempDir()
	siteAddr := reserveSiteAddr(t, checkAddr)
	configPath := filepath.Join(home, "Caddyfile")
	config := fmt.Sprintf(siteConfig, fragment, siteAddr, siteRoot, checkAddr, artifactRoot)
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatalf("write Caddyfile: %v", err)
	}

	cmd := exec.Command(binary, "run", "--config", configPath, "--adapter", "caddyfile")
	cmd.Env = []string{"HOME=" + home, "XDG_CONFIG_HOME=" + home, "XDG_DATA_HOME=" + home}
	output := &syncBuffer{}
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start caddy: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { stopCaddy(t, cmd, exited, output) })

	baseURL := "http://" + siteAddr
	waitForCaddy(t, baseURL, exited, output)

	return baseURL
}

func waitForCaddy(t *testing.T, baseURL string, exited <-chan error, output *syncBuffer) {
	t.Helper()

	client := &http.Client{Timeout: time.Second}
	for range startupAttempts {
		select {
		case err := <-exited:
			t.Fatalf("caddy exited before serving: %v\n%s", err, output)
		default:
		}
		response, err := client.Get(baseURL + "/")
		if err == nil {
			_ = response.Body.Close()
			return
		}
		time.Sleep(startupInterval)
	}
	t.Fatalf("caddy did not serve within %s\n%s", startupAttempts*startupInterval, output)
}

func stopCaddy(t *testing.T, cmd *exec.Cmd, exited <-chan error, output *syncBuffer) {
	t.Helper()

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("signal caddy: %v", err)
	}
	select {
	case <-exited:
	case <-time.After(shutdownTimeout):
		_ = cmd.Process.Kill()
		<-exited
		t.Errorf("caddy did not stop within %s\n%s", shutdownTimeout, output)
	}
}

// Response is the observable part of one exchange with Caddy.
type Response struct {
	Status int
	Header http.Header
	Body   string
}

// Send writes one HTTP/1.1 request with the path verbatim on the wire, so
// encoded and unclean paths reach Caddy exactly as an attacker would Send them;
// net/http would reinterpret a path starting with "//" as an absolute URL.
func Send(t *testing.T, baseURL, method, rawPath string, header http.Header) Response {
	t.Helper()

	host := strings.TrimPrefix(baseURL, "http://")
	conn, err := net.DialTimeout("tcp", host, 5*time.Second)
	if err != nil {
		t.Fatalf("dial caddy: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	request := fmt.Sprintf("%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n", method, rawPath, host)
	for name, values := range header {
		for _, value := range values {
			request += name + ": " + value + "\r\n"
		}
	}
	if _, err := io.WriteString(conn, request+"\r\n"); err != nil {
		t.Fatalf("write %s %s: %v", method, rawPath, err)
	}

	result, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawPath, err)
	}
	defer func() { _ = result.Body.Close() }()
	body, err := io.ReadAll(result.Body)
	if err != nil {
		t.Fatalf("read %s %s: %v", method, rawPath, err)
	}

	return Response{Status: result.StatusCode, Header: result.Header, Body: string(body)}
}
