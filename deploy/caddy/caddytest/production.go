package caddytest

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// ProductionSite holds the live endpoints and captured process output of
// deploy/caddy/Caddyfile running against local test directories.
type ProductionSite struct {
	Site
	WWWBaseURL string
}

// ProductionTLSSite is deploy/caddy/Caddyfile serving HTTPS on loopback with
// its production TLS policy and certificates from Caddy's local CA, which
// lives in the test's temporary directory and is never installed in a
// system trust store. Addr and WWWAddr name the host "localhost" because
// Caddy applies a site's TLS policy by SNI, which clients omit for IP
// addresses.
type ProductionTLSSite struct {
	Addr    string
	WWWAddr string
	RootCAs *x509.CertPool
	Output  *Output
}

func reserveDistinctAddrs(t *testing.T, busyAddr string) (string, string) {
	t.Helper()

	first := reserveSiteAddr(t, busyAddr)
	for range siteAddrAttempts {
		second := ReserveClosedAddr(t)
		if second != busyAddr && second != first {
			return first, second
		}
	}
	t.Fatalf("no second site address distinct from %s and %s after %d attempts", busyAddr, first, siteAddrAttempts)
	return "", ""
}

// ValidateProduction validates deploy/caddy/Caddyfile with its default
// production placeholders using the pinned Caddy binary.
func ValidateProduction(t *testing.T) error {
	t.Helper()

	binary := caddyBinary(t)
	home := t.TempDir()
	cmd := exec.Command(binary, "validate", "--config", productionCaddyfile(), "--adapter", "caddyfile")
	cmd.Env = homeEnv(home)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("validate production Caddyfile: %w\n%s", err, output)
	}
	return nil
}

// StartProduction runs deploy/caddy/Caddyfile with plain HTTP loopback
// addresses, upstream apiAddr, static releaseDir, and canonicalHost for www
// redirects. Plain HTTP sites cannot carry a TLS policy, so it selects the
// Caddyfile's plain_http TLS snippet.
func StartProduction(t *testing.T, apiAddr, releaseDir, canonicalHost string) (ProductionSite, error) {
	t.Helper()

	siteAddr, wwwAddr := reserveDistinctAddrs(t, apiAddr)
	home := t.TempDir()
	env := append(homeEnv(home),
		"SAEFORA_TLS_POLICY=plain_http",
		"SAEFORA_SITE_ADDRESS=http://"+siteAddr,
		"SAEFORA_WWW_ADDRESS=http://"+wwwAddr,
		"SAEFORA_CANONICAL_HOST="+canonicalHost,
		"SAEFORA_API_UPSTREAM="+apiAddr,
		"SAEFORA_WEB_RELEASE_DIR="+releaseDir,
	)
	if dir := os.Getenv("SAEFORA_INDEXNOW_DIR"); dir != "" {
		env = append(env, "SAEFORA_INDEXNOW_DIR="+dir)
	}
	site := ProductionSite{
		Site:       Site{BaseURL: "http://" + siteAddr},
		WWWBaseURL: "http://" + wwwAddr,
	}
	var err error
	site.Output, err = startCaddy(t, env, httpReady(site.BaseURL), "--config", productionCaddyfile(), "--adapter", "caddyfile")
	return site, err
}

// StartProductionTLS runs deploy/caddy/Caddyfile with https loopback
// addresses and its default TLS policy. The Caddyfile is adapted with the
// production adapter; only the adapted copy disables trust-store installation
// and the port-80 redirect listener, which a test cannot bind or must not touch.
func StartProductionTLS(t *testing.T, apiAddr, releaseDir, canonicalHost string) (ProductionTLSSite, error) {
	t.Helper()

	siteAddr, wwwAddr := reserveDistinctAddrs(t, apiAddr)
	siteAddr, wwwAddr = localhostAddr(t, siteAddr), localhostAddr(t, wwwAddr)
	home := t.TempDir()
	env := append(homeEnv(home),
		"SAEFORA_SITE_ADDRESS=https://"+siteAddr,
		"SAEFORA_WWW_ADDRESS=https://"+wwwAddr,
		"SAEFORA_CANONICAL_HOST="+canonicalHost,
		"SAEFORA_API_UPSTREAM="+apiAddr,
		"SAEFORA_WEB_RELEASE_DIR="+releaseDir,
	)
	configPath := writeLocalTLSConfig(t, env, home)
	site := ProductionTLSSite{Addr: siteAddr, WWWAddr: wwwAddr}
	rootPath := filepath.Join(home, "caddy", "pki", "authorities", "local", "root.crt")
	ready := func() error {
		roots, err := loadRoots(rootPath)
		if err != nil {
			return err
		}
		conn, err := tls.Dial("tcp", siteAddr, &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13})
		if err != nil {
			return err
		}
		site.RootCAs = roots
		return conn.Close()
	}
	var err error
	site.Output, err = startCaddy(t, env, ready, "--config", configPath)
	return site, err
}

// writeLocalTLSConfig adapts the production Caddyfile under env and writes the
// JSON with the two test-only adjustments, returning its path.
func writeLocalTLSConfig(t *testing.T, env []string, dir string) string {
	t.Helper()

	cmd := exec.Command(caddyBinary(t), "adapt", "--config", productionCaddyfile(), "--adapter", "caddyfile")
	cmd.Env = env
	adapted, err := cmd.Output()
	if err != nil {
		t.Fatalf("adapt production Caddyfile: %v\n%s", err, adapted)
	}
	var root map[string]any
	if err := json.Unmarshal(adapted, &root); err != nil {
		t.Fatalf("decode adapted config: %v", err)
	}
	apps, _ := root["apps"].(map[string]any)
	httpApp, _ := apps["http"].(map[string]any)
	servers, _ := httpApp["servers"].(map[string]any)
	if len(servers) == 0 {
		t.Fatalf("adapted config has no HTTP servers:\n%s", adapted)
	}
	for _, server := range servers {
		server.(map[string]any)["automatic_https"] = map[string]any{"disable_redirects": true}
	}
	apps["pki"] = map[string]any{"certificate_authorities": map[string]any{"local": map[string]any{"install_trust": false}}}
	encoded, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("encode local TLS config: %v", err)
	}
	path := filepath.Join(dir, "caddy.json")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatalf("write local TLS config: %v", err)
	}
	return path
}

func localhostAddr(t *testing.T, addr string) string {
	t.Helper()

	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %s: %v", addr, err)
	}
	return net.JoinHostPort("localhost", port)
}

func loadRoots(path string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no certificate in %s", path)
	}
	return roots, nil
}

func productionCaddyfile() string {
	return filepath.Join(repoRoot, "deploy", "caddy", "Caddyfile")
}

func homeEnv(home string) []string {
	return []string{"HOME=" + home, "XDG_CONFIG_HOME=" + home, "XDG_DATA_HOME=" + home}
}
