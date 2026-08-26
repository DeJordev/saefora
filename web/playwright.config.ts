import { defineConfig, devices } from '@playwright/test'

import { resolveScenario } from './tests/support/scenario'

// Both values come from the managed scenario the runner starts. Validating them
// here fails the run before any worker starts, so a misconfigured suite cannot
// report success without asserting anything.
resolveScenario(process.env.E2E_SCENARIO)
const baseURL = process.env.E2E_BASE_URL
if (!baseURL) {
  throw new Error('E2E_BASE_URL must name the managed loopback origin. Run npm run test:e2e, which sets it per scenario.')
}

export default defineConfig({
  testDir: './tests/e2e',
  testMatch: '**/foundation.spec.ts',
  use: {
    baseURL,
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
})
