/**
 * The API scenarios the E2E runners start, in the order they assert them.
 * `smoke` and `detail-smoke` run against routes a Go integration test
 * published and owns; `detail-ready` runs against a generated release served
 * from deterministic fixtures.
 */
export const scenarioNames = ['ready', 'unavailable', 'smoke', 'detail-ready', 'detail-smoke'] as const

export type ScenarioName = (typeof scenarioNames)[number]

/**
 * Resolves the scenario whose browser assertions must run.
 *
 * An absent or unknown value is a configuration defect rather than an empty
 * run: the configuration selects tests by scenario tag, so an unrecognized
 * value would select no assertion and still report success.
 */
export function resolveScenario(value: string | undefined): ScenarioName {
  if (value !== undefined && (scenarioNames as readonly string[]).includes(value)) {
    return value as ScenarioName
  }
  throw new Error(`E2E_SCENARIO must be one of: ${scenarioNames.join(', ')}. Run npm run test:e2e, which sets it per managed scenario.`)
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
const madridDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Madrid', year: 'numeric', month: '2-digit', day: '2-digit' })

function manifestPath(
  scenario: ScenarioName, expected: 'smoke' | 'detail-smoke', variable: string, owner: string, path: string | undefined, origin: string,
): string | undefined {
  if (scenario !== expected) {
    if (path !== undefined) throw new Error(`${variable} is accepted only for the ${expected} scenario.`)
    return undefined
  }
  if (!path) throw new Error(`The ${expected} scenario requires ${variable}, written by ${owner}.`)
  if (!path.startsWith('/')) throw new Error(`${variable} must be an absolute path.`)
  if (!loopbackHosts.has(new URL(origin).hostname)) throw new Error(`The ${expected} scenario runs only against a loopback origin.`)
  return path
}

/**
 * Resolves the owned smoke manifest path. Only the smoke scenario, against a
 * loopback origin, may carry one, and it must carry one; the manifest is a
 * test-only input that never reaches the generated site.
 */
export function resolveSmokeManifestPath(scenario: ScenarioName, path: string | undefined, origin: string): string | undefined {
  return manifestPath(scenario, 'smoke', 'E2E_SMOKE_MANIFEST', 'TestRouteExperienceCatalogueBrowserSmoke', path, origin)
}

/**
 * Resolves the owned detail smoke manifest path. Only the detail-smoke
 * scenario, against a loopback origin, may carry one, and it must carry one.
 */
export function resolveDetailSmokeManifestPath(scenario: ScenarioName, path: string | undefined, origin: string): string | undefined {
  return manifestPath(scenario, 'detail-smoke', 'E2E_DETAIL_SMOKE_MANIFEST', 'TestRouteExperienceDetailBrowserSmoke', path, origin)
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

/** The facts the detail smoke expects of its owned published route. */
export type DetailSmokeRoute = {
  id: string
  name: { gl: string; es?: string }
  intendedDurationMinutes: number
  distanceMeters: number
  ascentMeters: number
}

/** A candidate window the real evaluation of the owned route returns. */
export type DetailSmokeCandidate = { start: string; end: string; category: 'favorable' | 'mixed' | 'unfavorable' | 'incomplete' }

/**
 * The validated detail smoke manifest, version 1. The Go owner writes it from
 * verified fixture expectations; it names the loopback origin it serves and
 * nothing private such as signing keys or internal targets.
 */
export type DetailSmokeManifest = {
  version: 1
  origin: string
  area: string
  route: DetailSmokeRoute
  evaluation: {
    evaluationDurationHours: number
    policyVersion: string
    forecast: { model: string; referenceTime: string }
    consultedAt: string
    candidates: DetailSmokeCandidate[]
  }
}

const categories = new Set(['favorable', 'mixed', 'unfavorable', 'incomplete'])
const utcInstantPattern = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/

function invalidDetail(reason: string): Error {
  return new Error(`Invalid detail smoke manifest: ${reason}.`)
}

// Rejects missing and unknown fields, so a private value cannot ride along.
function fields(value: unknown, where: string, required: string[], optional: string[] = []): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw invalidDetail(`${where} is not an object`)
  }
  const record = value as Record<string, unknown>
  const unknown = Object.keys(record).filter((key) => !required.includes(key) && !optional.includes(key))
  const missing = required.filter((key) => record[key] === undefined)
  if (unknown.length > 0 || missing.length > 0) {
    throw invalidDetail(`${where} has unknown [${unknown.join(', ')}] or missing [${missing.join(', ')}] fields`)
  }
  return record
}

function text(value: unknown, where: string): string {
  if (typeof value !== 'string' || value === '') {
    throw invalidDetail(`${where} is not a non-empty string`)
  }
  return value
}

function measure(value: unknown, where: string, { integer = false } = {}): number {
  if (typeof value !== 'number' || !Number.isFinite(value) || value < 0 || (integer && (!Number.isInteger(value) || value < 1))) {
    throw invalidDetail(`${where} is not a valid ${integer ? 'positive integer' : 'non-negative number'}`)
  }
  return value
}

function instant(value: unknown, where: string): number {
  const parsed = typeof value === 'string' && utcInstantPattern.test(value) ? Date.parse(value) : Number.NaN
  if (!Number.isFinite(parsed) || new Date(parsed).toISOString().slice(0, 19) !== (value as string).slice(0, 19)) {
    throw invalidDetail(`${where} is not a UTC instant`)
  }
  return parsed
}

function loopbackOrigin(value: unknown): string {
  let url: URL
  try {
    url = new URL(text(value, 'origin'))
  } catch {
    throw invalidDetail('origin is not a URL')
  }
  if (url.protocol !== 'http:' || !loopbackHosts.has(url.hostname) || url.origin !== value) {
    throw invalidDetail('origin must be a plain http loopback origin')
  }
  return url.origin
}

function detailRoute(value: unknown): DetailSmokeRoute {
  const route = fields(value, 'route', ['id', 'name', 'intendedDurationMinutes', 'distanceMeters', 'ascentMeters'])
  if (typeof route.id !== 'string' || !uuidPattern.test(route.id)) {
    throw invalidDetail('route id is not a UUID')
  }
  const name = fields(route.name, 'route name', ['gl'], ['es'])
  return {
    id: route.id,
    name: { gl: text(name.gl, 'Galician name'), ...(name.es === undefined ? {} : { es: text(name.es, 'Spanish name') }) },
    intendedDurationMinutes: measure(route.intendedDurationMinutes, 'intended duration', { integer: true }),
    distanceMeters: measure(route.distanceMeters, 'distance'),
    ascentMeters: measure(route.ascentMeters, 'ascent'),
  }
}

// Candidates must be chronological and span two Europe/Madrid days, because
// the smoke changes the selected day.
function detailCandidates(value: unknown): DetailSmokeCandidate[] {
  if (!Array.isArray(value) || value.length === 0) {
    throw invalidDetail('evaluation has no candidates')
  }
  let previous = Number.NEGATIVE_INFINITY
  const days = new Set<string>()
  const candidates = value.map((item, index) => {
    const candidate = fields(item, `candidate ${index}`, ['start', 'end', 'category'])
    const start = instant(candidate.start, `candidate ${index} start`)
    if (instant(candidate.end, `candidate ${index} end`) <= start || start <= previous) {
      throw invalidDetail(`candidate ${index} is not a chronological window`)
    }
    if (typeof candidate.category !== 'string' || !categories.has(candidate.category)) {
      throw invalidDetail(`candidate ${index} has an unknown category`)
    }
    previous = start
    days.add(madridDay.format(start))
    return { start: candidate.start, end: candidate.end, category: candidate.category } as DetailSmokeCandidate
  })
  if (days.size < 2) {
    throw invalidDetail('candidates must span at least two local days')
  }
  return candidates
}

/**
 * Parses and validates the detail smoke manifest the Go owner wrote. Every
 * field is required unless named optional, unknown fields are rejected, and
 * the rounded evaluation duration must agree with the route's facts.
 */
export function parseDetailSmokeManifest(source: string): DetailSmokeManifest {
  let value: unknown
  try {
    value = JSON.parse(source)
  } catch {
    throw invalidDetail('it is not JSON')
  }
  const manifest = fields(value, 'manifest', ['version', 'origin', 'area', 'route', 'evaluation'])
  if (manifest.version !== 1) {
    throw invalidDetail('only version 1 is supported')
  }
  if (!validArea(manifest.area)) {
    throw invalidDetail('the area is not west,south,east,north')
  }
  const route = detailRoute(manifest.route)
  const evaluation = fields(manifest.evaluation, 'evaluation', ['evaluationDurationHours', 'policyVersion', 'forecast', 'consultedAt', 'candidates'])
  if (evaluation.evaluationDurationHours !== Math.ceil(route.intendedDurationMinutes / 60)) {
    throw invalidDetail('the evaluation duration is not the route duration rounded up to hours')
  }
  const forecast = fields(evaluation.forecast, 'forecast', ['model', 'referenceTime'])
  if (instant(evaluation.consultedAt, 'consultation') < instant(forecast.referenceTime, 'run reference time')) {
    throw invalidDetail('the consultation precedes the run')
  }
  return {
    version: 1,
    origin: loopbackOrigin(manifest.origin),
    area: manifest.area,
    route,
    evaluation: {
      evaluationDurationHours: evaluation.evaluationDurationHours,
      policyVersion: text(evaluation.policyVersion, 'policy version'),
      forecast: { model: text(forecast.model, 'model'), referenceTime: forecast.referenceTime as string },
      consultedAt: evaluation.consultedAt as string,
      candidates: detailCandidates(evaluation.candidates),
    },
  }
}
