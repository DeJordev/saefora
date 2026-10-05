/**
 * The API scenarios the E2E runner starts, in the order it asserts them.
 * `smoke` runs against routes a Go integration test published and owns.
 */
export const scenarioNames = ['ready', 'unavailable', 'smoke'] as const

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

const loopbackHosts = new Set(['127.0.0.1', '[::1]', 'localhost'])

/**
 * Resolves the owned smoke manifest path. Only the smoke scenario, against a
 * loopback origin, may carry one, and it must carry one; the manifest is a
 * test-only input that never reaches the generated site.
 */
export function resolveSmokeManifestPath(scenario: ScenarioName, path: string | undefined, origin: string): string | undefined {
  if (scenario !== 'smoke') {
    if (path !== undefined) {
      throw new Error('E2E_SMOKE_MANIFEST is accepted only for the smoke scenario.')
    }
    return undefined
  }
  if (path === undefined || path === '') {
    throw new Error('The smoke scenario requires E2E_SMOKE_MANIFEST, written by TestRouteExperienceCatalogueBrowserSmoke.')
  }
  if (!path.startsWith('/')) {
    throw new Error('E2E_SMOKE_MANIFEST must be an absolute path.')
  }
  if (!loopbackHosts.has(new URL(origin).hostname)) {
    throw new Error('The smoke scenario runs only against a loopback origin.')
  }
  return path
}

/** A route the smoke's Go owner published, with the facts the browser shows. */
export type SmokeRoute = { id: string; intendedDurationMinutes: number; name: { gl: string; es?: string } }

/** The validated smoke manifest; routes are in the catalogue's id order. */
export type SmokeManifest = { area: string; routes: SmokeRoute[]; short: SmokeRoute; long: SmokeRoute }

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

function invalid(reason: string): Error {
  return new Error(`Invalid smoke manifest: ${reason}.`)
}

function validArea(area: unknown): area is string {
  if (typeof area !== 'string') {
    return false
  }
  const [west, south, east, north, ...rest] = area.split(',').map(Number)
  return rest.length === 0 && [west, south, east, north].every(Number.isFinite) && west! < east! && south! < north!
}

function smokeRoute(value: unknown): SmokeRoute {
  const route = value as Partial<SmokeRoute> | null
  if (typeof route?.id !== 'string' || !uuidPattern.test(route.id)) {
    throw invalid('a route id is not a UUID')
  }
  if (typeof route.name?.gl !== 'string' || route.name.gl === '') {
    throw invalid(`route ${route.id} has no Galician name`)
  }
  return { id: route.id, intendedDurationMinutes: Number(route.intendedDurationMinutes), name: route.name }
}

/**
 * Parses the manifest the Go owner wrote: an area and exactly a 220-minute
 * and a 250-minute route, which a four-hour maximum separates.
 */
export function parseSmokeManifest(text: string): SmokeManifest {
  let value: { area?: unknown; routes?: unknown }
  try {
    value = JSON.parse(text)
  } catch {
    throw invalid('it is not JSON')
  }
  if (!validArea(value.area)) {
    throw invalid('the area is not west,south,east,north')
  }
  if (!Array.isArray(value.routes) || value.routes.length !== 2) {
    throw invalid('it must name exactly two routes')
  }
  const routes = value.routes.map(smokeRoute)
  const short = routes.find((route) => route.intendedDurationMinutes === 220)
  const long = routes.find((route) => route.intendedDurationMinutes === 250)
  if (short === undefined || long === undefined) {
    throw invalid('the routes must last 220 and 250 minutes')
  }
  return { area: value.area, routes: routes.toSorted((a, b) => (a.id < b.id ? -1 : 1)), short, long }
}
