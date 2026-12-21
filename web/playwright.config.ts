import { defineConfig, devices } from '@playwright/test'

import { resolveDetailSmokeManifestPath, resolveScenario, resolveSmokeManifestPath, scenarioGrep } from './tests/support/scenario'

// Both values come from the managed scenario the runner starts. Validating them
// here fails the run before any worker starts, so a misconfigured suite cannot
// report success without asserting anything. The scenario grep selects tagged
// tests before they run; developer --grep filters still apply on top of it.
const scenario = resolveScenario(process.env.E2E_SCENARIO)
const baseURL = process.env.E2E_BASE_URL
if (!baseURL) {
  throw new Error('E2E_BASE_URL must name the managed loopback origin. Run npm run test:e2e, which sets it per scenario.')
}
resolveSmokeManifestPath(scenario, process.env.E2E_SMOKE_MANIFEST, baseURL)
resolveDetailSmokeManifestPath(scenario, process.env.E2E_DETAIL_SMOKE_MANIFEST, baseURL)

export default defineConfig({
  testDir: './tests/e2e',
  // Explicit names keep executable harness modules in this directory out of
  // discovery; each new browser spec is added here deliberately.
  testMatch: ['**/foundation.spec.ts', '**/route-catalogue.spec.ts', '**/route-catalogue-map.spec.ts', '**/route-catalogue-smoke.spec.ts',
    '**/route-detail.spec.ts', '**/route-detail-states.spec.ts',
    '**/route-detail-navigation.spec.ts', '**/route-detail-refresh.spec.ts',
    '**/route-detail-map.spec.ts', '**/route-detail-smoke.spec.ts', '**/trust-and-methodology.spec.ts',
    '**/visual-system.spec.ts', '**/locales.spec.ts'],
  grep: scenarioGrep(scenario),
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
