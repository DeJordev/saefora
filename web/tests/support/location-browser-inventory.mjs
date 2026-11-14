/**
 * Required browser test identities of the location pass, as
 * "project › file › describe titles › test title", in the shape the shared
 * report verifier in scripts/e2e-execution.mjs expects. Written by hand and
 * never derived from a report: adding, renaming or removing a location
 * browser test requires changing this list in the same commit.
 */
export const locationScenario = 'location'

export const locationInventory = {
  [locationScenario]: [
    'chromium › location-fixtures.spec.ts › desktop › gl: /localizacions/ confirms a scripted coordinate and loads only local cartography',
    'chromium › location-fixtures.spec.ts › desktop › es: /es/localizaciones/ confirms a scripted coordinate and loads only local cartography',
    'chromium › location-fixtures.spec.ts › 375 px › gl: /localizacions/ confirms a scripted coordinate and loads only local cartography',
    'chromium › location-fixtures.spec.ts › 375 px › es: /es/localizaciones/ confirms a scripted coordinate and loads only local cartography',
  ],
}
