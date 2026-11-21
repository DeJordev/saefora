import { defineConfig, devices } from '@playwright/test'

// The location pass runs only under scripts/run-location-e2e.mjs, which owns
// the loopback static origin and verifies the report against the location
// inventory. Validating both values here fails the run before any worker
// starts. Route scenarios, filters and discovery stay in playwright.config.ts.
if (process.env.E2E_SCENARIO !== 'location') {
  throw new Error('playwright.location.config.ts serves only the location scenario. Run node web/scripts/run-location-e2e.mjs.')
}
const baseURL = process.env.E2E_BASE_URL ?? ''
const { hostname, protocol } = new URL(baseURL || 'invalid:')
if (protocol !== 'http:' || !['127.0.0.1', '[::1]', 'localhost'].includes(hostname)) {
  throw new Error('E2E_BASE_URL must name the loopback origin of the location browser owner.')
}

export default defineConfig({
  testDir: './tests/e2e',
  // Explicit names keep the route specs and executable modules out of this pass.
  testMatch: ['**/location-fixtures.spec.ts', '**/location-coordinate.spec.ts', '**/location-availability.spec.ts', '**/location-calendar.spec.ts', '**/location-concurrency.spec.ts', '**/location-navigation.spec.ts', '**/location-accessibility.spec.ts', '**/location-search.spec.ts', '**/location-search-failures.spec.ts', '**/location-name-concurrency.spec.ts', '**/location-map.spec.ts', '**/location-map-transitions.spec.ts', '**/location-map-failures.spec.ts', '**/location-map-focus.spec.ts', '**/location-name-accessibility.spec.ts'],
  forbidOnly: true,
  retries: 0,
  // Bounds of browser execution: each test, and the whole pass.
  timeout: 30_000,
  globalTimeout: 180_000,
  use: {
    ...devices['Desktop Chrome'],
    baseURL,
    // A service worker could answer requests outside the context interception.
    serviceWorkers: 'block',
  },
  projects: [{ name: 'chromium' }],
})
