/**
 * Required browser test identities of the real location smoke, as
 * "project › file › describe titles › test title", in the shape the shared
 * report verifier in scripts/e2e-execution.mjs expects. Written by hand and
 * never derived from a report. The runner refuses an empty inventory, so no
 * smoke run can be reported as acceptance without its registered browser
 * tests; adding, renaming or removing one requires changing this list.
 */
export const locationSmokeScenario = 'location-smoke'

export const locationSmokeInventory = {
  [locationSmokeScenario]: [
    'chromium › location-smoke-coordinate.spec.ts › desktop › L1 gl: /localizacions/ consults a typed coordinate through the real API and database for 2, 4 and 6 hours and updates it from the cache',
    'chromium › location-smoke-coordinate.spec.ts › desktop › L1 es: /es/localizaciones/ consults a typed coordinate through the real API and database for 2, 4 and 6 hours and updates it from the cache',
    'chromium › location-smoke-name.spec.ts › desktop › L2 gl: /localizacions/ consults a chosen search result through the real API and database for 2, 4 and 6 hours and updates it from the cache',
    'chromium › location-smoke-name.spec.ts › desktop › L2 es: /es/localizaciones/ consults a chosen search result through the real API and database for 2, 4 and 6 hours and updates it from the cache',
  ],
}
