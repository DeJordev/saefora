/** The API scenarios the E2E runner starts, in the order it asserts them. */
export const scenarioNames = ['ready', 'unavailable'] as const

export type ScenarioName = (typeof scenarioNames)[number]

/**
 * Resolves the scenario whose browser assertions must run.
 *
 * An absent or unknown value is a configuration defect rather than an empty
 * run: each browser test skips itself when it belongs to the other scenario, so
 * an unrecognized value would skip every assertion and still report success.
 */
export function resolveScenario(value: string | undefined): ScenarioName {
  const known: readonly string[] = scenarioNames
  if (value !== undefined && known.includes(value)) {
    return value as ScenarioName
  }

  throw new Error(
    `E2E_SCENARIO must be one of: ${scenarioNames.join(', ')}. Run npm run test:e2e, which sets it per managed scenario.`,
  )
}
