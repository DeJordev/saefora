import { isAbsolute } from 'node:path'

import { defineConfig, devices } from '@playwright/test'

// The real location smoke runs only under scripts/run-location-smoke-e2e.mjs,
// which its Go owner invokes with the owner's manifests after verifying the
// served origin; the runner verifies the report against the location smoke
// inventory. Validating the environment here fails the run before any worker
// starts. The deterministic location pass stays in playwright.location.config.ts.
if (process.env.E2E_SCENARIO !== 'location-smoke') {
  throw new Error('playwright.location-smoke.config.ts serves only the location-smoke scenario. Run it through its Go owner.')
}
const baseURL = process.env.E2E_BASE_URL ?? ''
const { hostname, protocol } = new URL(baseURL || 'invalid:')
if (protocol !== 'http:' || !['127.0.0.1', '[::1]', 'localhost'].includes(hostname)) {
  throw new Error('E2E_BASE_URL must name the loopback origin of the location smoke owner.')
}
for (const name of ['E2E_LOCATION_SMOKE_MANIFEST', 'E2E_LOCATION_SMOKE_CONTROL']) {
  if (!isAbsolute(process.env[name] ?? '')) {
    throw new Error(`${name} must name the absolute path the location smoke owner wrote.`)
  }
}

export default defineConfig({
  testDir: './tests/e2e',
  // Explicit names keep every other spec and executable module out of this pass.
  testMatch: ['**/location-smoke-coordinate.spec.ts', '**/location-smoke-name.spec.ts'],
  forbidOnly: true,
  retries: 0,
  // The journeys share one owned database run, so they never run in parallel.
  workers: 1,
  fullyParallel: false,
  // Bounds of browser execution: each journey, and the whole pass.
  timeout: 90_000,
  globalTimeout: 480_000,
  use: {
    ...devices['Desktop Chrome'],
    viewport: { width: 1280, height: 800 },
    baseURL,
    // A service worker could answer requests outside the context observation.
    serviceWorkers: 'block',
  },
  projects: [{ name: 'chromium' }],
})
