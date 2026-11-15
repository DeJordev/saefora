/**
 * Required browser test identities of the real location smoke, as
 * "project › file › describe titles › test title", in the shape the shared
 * report verifier in scripts/e2e-execution.mjs expects. Written by hand and
 * never derived from a report. It stays empty until the first smoke journey
 * exists, and the runner refuses an empty inventory, so no smoke run can be
 * reported as acceptance without its registered browser tests.
 */
export const locationSmokeScenario = 'location-smoke'

export const locationSmokeInventory = {
  [locationSmokeScenario]: [],
}
