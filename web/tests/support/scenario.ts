/** The API scenarios the E2E runner starts, in the order it asserts them. */
export const scenarioNames = ['ready', 'unavailable'] as const

export type ScenarioName = (typeof scenarioNames)[number]

/**
 * Resolves the scenario whose browser assertions must run.
 *
 * An absent or unknown value is a configuration defect rather than an empty
 * run: the configuration selects tests by scenario tag, so an unrecognized
 * value would select no assertion and still report success.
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

/** Returns the Playwright tag that assigns a browser test to one scenario. */
export function scenarioTag(name: ScenarioName): `@${ScenarioName}` {
  return `@${name}`
}

/**
 * Returns the grep that selects a scenario's tagged tests before they run, so
 * tests belonging to another scenario are never reported as skipped.
 */
export function scenarioGrep(name: ScenarioName): RegExp {
  return new RegExp(`(^|\\s)${scenarioTag(name)}(\\s|$)`)
}
