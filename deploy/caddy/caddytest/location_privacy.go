package caddytest

import (
	"fmt"
	"testing"
)

// locationPrivacyConfig is a local test site, not deployment configuration:
// the generated public pages and the public API proxied to the application,
// as a browser on the site requests them. It enables no access log and adds
// no response header the generated application does not set itself, so a
// privacy proof observes emitted logs directly. Runtime error events retain
// their status and cause but omit the request object, which includes private
// query strings and visitor identity. This is a local policy, not deployment proof.
const locationPrivacyConfig = `{
	admin off
	auto_https off
	persist_config off
	log default {
		format filter {
			wrap json
			fields {
				request delete
			}
		}
	}
}

http://%[1]s {
	root * %[2]s
	handle /api/* {
		reverse_proxy %[3]s
	}
	handle {
		file_server
	}
}
`

// StartLocationPrivacy runs the pinned Caddy serving publicRoot and proxying
// /api/* to apiAddr, and returns the site with its captured output. Unlike
// the route launchers it reports a failed startup as an error, so a caller can
// prove that failure too releases the process; cleanup stops Caddy either way.
func StartLocationPrivacy(t *testing.T, apiAddr, publicRoot string) (Site, error) {
	t.Helper()

	siteAddr := reserveSiteAddr(t, apiAddr)

	return launch(t, siteAddr, fmt.Sprintf(locationPrivacyConfig, siteAddr, publicRoot, apiAddr))
}
