package caddytest

import (
	"fmt"
	"path/filepath"
	"testing"
)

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

// releaseConfig is the site a generated route page release needs: the guard
// over the release's public and artifact roots, the public API proxied to the
// same API that answers the guard, as a browser on the site requests it, and
// the shared error fragment serving the release's localized error documents.
const releaseConfig = `{
	admin off
	auto_https off
	persist_config off
}

import %[1]s
import %[6]s

http://%[2]s {
	root * %[3]s/public
	import saefora_route_guard %[4]s %[5]s/artifacts
	handle /api/* {
		reverse_proxy %[4]s
	}
	handle {
		file_server
	}
	import saefora_route_errors %[5]s/errors %[3]s/public
}
`

func fragmentPath(t *testing.T, name string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join(repoRoot, "deploy", "caddy", name))
	if err != nil {
		t.Fatalf("resolve fragment path: %v", err)
	}

	return path
}

// Start runs the pinned Caddy against the shared fragment and returns the
// site's base URL. The process is owned by the test and stopped at cleanup.
func Start(t *testing.T, checkAddr, siteRoot, artifactRoot string) string {
	t.Helper()

	siteAddr := reserveSiteAddr(t, checkAddr)
	config := fmt.Sprintf(siteConfig, fragmentPath(t, "route-guard.caddy"), siteAddr, siteRoot, checkAddr, artifactRoot)

	return run(t, siteAddr, config)
}

// StartRelease runs the pinned Caddy serving a route page release directory
// (public, artifacts and errors) with the shared guard and error fragments,
// proxies /api/* to checkAddr, and returns the site's base URL.
func StartRelease(t *testing.T, checkAddr, release string) string {
	t.Helper()

	siteAddr := reserveSiteAddr(t, checkAddr)
	config := fmt.Sprintf(releaseConfig, fragmentPath(t, "route-guard.caddy"), siteAddr, release, checkAddr, release,
		fragmentPath(t, "route-errors.caddy"))

	return run(t, siteAddr, config)
}
