package caddytest

import (
	"fmt"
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
	configPath := filepath.Join(repoRoot, "deploy", "caddy", "Caddyfile")
	cmd := exec.Command(binary, "validate", "--config", configPath, "--adapter", "caddyfile")
	cmd.Env = []string{"HOME=" + home, "XDG_CONFIG_HOME=" + home, "XDG_DATA_HOME=" + home}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("validate production Caddyfile: %w\n%s", err, output)
	}
	return nil
}

// StartProduction runs deploy/caddy/Caddyfile with loopback test addresses,
// upstream apiAddr, static releaseDir, and canonicalHost for www redirects.
func StartProduction(t *testing.T, apiAddr, releaseDir, canonicalHost string) (ProductionSite, error) {
	t.Helper()

	siteAddr, wwwAddr := reserveDistinctAddrs(t, apiAddr)
	binary := caddyBinary(t)
	home := t.TempDir()
	configPath := filepath.Join(repoRoot, "deploy", "caddy", "Caddyfile")

	cmd := exec.Command(binary, "run", "--config", configPath, "--adapter", "caddyfile")
	cmd.Env = []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + home,
		"XDG_DATA_HOME=" + home,
		"SAEFORA_SITE_ADDRESS=http://" + siteAddr,
		"SAEFORA_WWW_ADDRESS=http://" + wwwAddr,
		"SAEFORA_CANONICAL_HOST=" + canonicalHost,
		"SAEFORA_API_UPSTREAM=" + apiAddr,
		"SAEFORA_WEB_RELEASE_DIR=" + releaseDir,
	}
	output := &Output{}
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start production caddy: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { stopCaddy(t, cmd, exited, output) })

	site := ProductionSite{
		Site:       Site{BaseURL: "http://" + siteAddr, Output: output},
		WWWBaseURL: "http://" + wwwAddr,
	}
	return site, waitForCaddy(site.BaseURL, exited, output)
}
