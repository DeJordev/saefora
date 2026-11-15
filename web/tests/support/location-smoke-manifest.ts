/**
 * Test-only contracts between the Go location browser smoke owner and its
 * Playwright journeys. The public manifest carries the reviewed expectations
 * the browser asserts; the private control file, kept owner-only, carries the
 * per-run token of the owner's loopback control channel. Both are parsed
 * strictly: every field is validated rather than cast, and unknown fields are
 * rejected so that no database URL, signing key or forecast credential can
 * ride along. They are not part of the public API.
 */

/** A WGS84 coordinate in degrees. */
export type SmokeCoordinate = { longitude: number; latitude: number }

/** One variable's effective forecast point. */
export type SmokeEffectivePoint = { variable: string; coordinate: SmokeCoordinate }

/** The selected input, its normalized cell centre and per-variable effective points. */
export type SmokePoint = { selected: SmokeCoordinate; centre: SmokeCoordinate; effective: SmokeEffectivePoint[] }

/** A name search result in source order. */
export type SmokeSearchResult = { source: string; id: string; name: string }

/** The disclosed search and the explicit non-first NGBE result the journey chooses. */
export type SmokeSearch = { text: string; results: SmokeSearchResult[]; choice: { source: string; id: string } }

export type SmokeJourneyId = 'L1-gl' | 'L1-es' | 'L2-gl' | 'L2-es'

/** One browser journey; only L1-gl proves the refresh failure and retry. */
export type SmokeJourney = {
  id: SmokeJourneyId
  locale: 'gl' | 'es'
  entry: 'coordinate' | 'name'
  refreshFailure: boolean
  point: SmokePoint
  search?: SmokeSearch
}

export type SmokeCategory = 'favorable' | 'mixed' | 'unfavorable' | 'incomplete'

/** One expected candidate of the selected day. */
export type SmokeWindow = { start: string; end: string; category: SmokeCategory }

/** The validated public manifest, version 1. */
export type LocationSmokeManifest = {
  version: 1
  run: string
  origin: string
  provenance: { policy: string; model: string; grid: string; modelRun: string }
  day: string
  windows: Record<2 | 4 | 6, SmokeWindow[]>
  cases: SmokeJourney[]
}

/** The validated private control file, version 1. */
export type LocationSmokeControl = { version: 1; run: string; origin: string; token: string }

type Fail = (reason: string) => Error

const manifestError: Fail = (reason) => new Error(`Invalid location smoke manifest: ${reason}.`)
const controlError: Fail = (reason) => new Error(`Invalid location smoke control file: ${reason}.`)

const journeys: Record<SmokeJourneyId, Pick<SmokeJourney, 'locale' | 'entry' | 'refreshFailure'>> = {
  'L1-gl': { locale: 'gl', entry: 'coordinate', refreshFailure: true },
  'L1-es': { locale: 'es', entry: 'coordinate', refreshFailure: false },
  'L2-gl': { locale: 'gl', entry: 'name', refreshFailure: false },
  'L2-es': { locale: 'es', entry: 'name', refreshFailure: false },
}
const variables = ['air_temperature', 'hourly_precipitation', 'wind_speed', 'wind_direction', 'snow_level']
const categories = new Set<string>(['favorable', 'mixed', 'unfavorable', 'incomplete'])
const durations = [2, 4, 6] as const
const loopbackHosts = new Set(['127.0.0.1', '[::1]', 'localhost'])
const runPattern = /^location-smoke-[1-9]\d*$/
const instantPattern = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/
const dayPattern = /^\d{4}-\d{2}-\d{2}$/
// A 500 m cell's centre and effective points stay well within this, in degrees.
const cellReach = 0.01
const hour = 3_600_000
const madridDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Madrid', year: 'numeric', month: '2-digit', day: '2-digit' })

function parseJSON(source: string, fail: Fail): unknown {
  try {
    return JSON.parse(source)
  } catch {
    throw fail('it is not JSON')
  }
}

function fields(value: unknown, where: string, fail: Fail, required: string[], optional: string[] = []): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw fail(`${where} is not an object`)
  }
  const record = value as Record<string, unknown>
  const unknown = Object.keys(record).filter((key) => !required.includes(key) && !optional.includes(key))
  const missing = required.filter((key) => record[key] === undefined)
  if (unknown.length > 0 || missing.length > 0) {
    throw fail(`${where} has unknown [${unknown.join(', ')}] or missing [${missing.join(', ')}] fields`)
  }
  return record
}

function text(value: unknown, where: string, fail: Fail): string {
  if (typeof value !== 'string' || value === '') {
    throw fail(`${where} is not a non-empty string`)
  }
  return value
}

function loopbackOrigin(value: unknown, where: string, fail: Fail): string {
  let url: URL
  try {
    url = new URL(text(value, where, fail))
  } catch {
    throw fail(`${where} is not a URL`)
  }
  if (url.protocol !== 'http:' || !loopbackHosts.has(url.hostname) || url.origin !== value) {
    throw fail(`${where} must be a plain http loopback origin`)
  }
  return url.origin
}

function run(value: unknown, fail: Fail): string {
  if (typeof value !== 'string' || !runPattern.test(value)) {
    throw fail('run is not an owned location smoke run')
  }
  return value
}

function instant(value: unknown, where: string): number {
  const parsed = typeof value === 'string' && instantPattern.test(value) ? Date.parse(value) : Number.NaN
  if (!Number.isFinite(parsed) || new Date(parsed).toISOString().slice(0, 19) !== (value as string).slice(0, 19)) {
    throw manifestError(`${where} is not a UTC instant`)
  }
  return parsed
}

function coordinate(value: unknown, where: string): SmokeCoordinate {
  const { longitude, latitude } = fields(value, where, manifestError, ['longitude', 'latitude'])
  if (typeof longitude !== 'number' || typeof latitude !== 'number' || !Number.isFinite(longitude) || !Number.isFinite(latitude) ||
    Math.abs(longitude) > 180 || Math.abs(latitude) > 90) {
    throw manifestError(`${where} is not a valid coordinate`)
  }
  return { longitude, latitude }
}

const near = (a: SmokeCoordinate, b: SmokeCoordinate, reach: number) =>
  Math.abs(a.longitude - b.longitude) <= reach && Math.abs(a.latitude - b.latitude) <= reach

function smokePoint(value: unknown, where: string): SmokePoint {
  const record = fields(value, where, manifestError, ['selected', 'centre', 'effective'])
  const selected = coordinate(record.selected, `${where} selected`)
  const centre = coordinate(record.centre, `${where} centre`)
  if (near(selected, centre, 0)) {
    throw manifestError(`${where} selected point must be off-grid`)
  }
  if (!near(selected, centre, cellReach)) {
    throw manifestError(`${where} centre is not the selected point's cell`)
  }
  if (!Array.isArray(record.effective)) {
    throw manifestError(`${where} effective points are not a list`)
  }
  const effective = record.effective.map((item, index) => {
    const entry = fields(item, `${where} effective point ${index}`, manifestError, ['variable', 'coordinate'])
    const at = coordinate(entry.coordinate, `${where} effective point ${index}`)
    if (!near(at, centre, cellReach)) {
      throw manifestError(`${where} effective point ${index} is far from its centre`)
    }
    return { variable: text(entry.variable, `${where} effective variable`, manifestError), coordinate: at }
  })
  const named = effective.map((entry) => entry.variable).sort()
  if (named.length !== variables.length || new Set(named).size !== variables.length || named.some((variable) => !variables.includes(variable))) {
    throw manifestError(`${where} must bind each canonical variables exactly once`)
  }
  return { selected, centre, effective }
}

function smokeSearch(value: unknown, where: string): SmokeSearch {
  const record = fields(value, where, manifestError, ['text', 'results', 'choice'])
  const searched = text(record.text, `${where} search text`, manifestError)
  if (!Array.isArray(record.results) || record.results.length < 2) {
    throw manifestError(`${where} must offer several results`)
  }
  const results = record.results.map((item, index) => {
    const result = fields(item, `${where} result ${index}`, manifestError, ['source', 'id', 'name'])
    const at = `${where} result ${index}`
    return { source: text(result.source, `${at} source`, manifestError), id: text(result.id, `${at} id`, manifestError), name: text(result.name, `${at} name`, manifestError) }
  })
  const keys = results.map((result) => `${result.source}:${result.id}`)
  if (new Set(keys).size !== keys.length) {
    throw manifestError(`${where} has duplicate results`)
  }
  const choice = fields(record.choice, `${where} choice`, manifestError, ['source', 'id'])
  const choiceId = text(choice.id, `${where} choice id`, manifestError)
  const chosen = keys.indexOf(`${choice.source}:${choiceId}`)
  if (chosen < 1 || choice.source !== 'ngbe') {
    throw manifestError(`${where} must choose an offered non-first NGBE result`)
  }
  return { text: searched, results, choice: { source: choice.source, id: choiceId } }
}

function journey(value: unknown, index: number): SmokeJourney {
  const record = fields(value, `case ${index}`, manifestError, ['id', 'locale', 'entry', 'refreshFailure', 'point'], ['search'])
  const id = record.id as SmokeJourneyId
  const expected = Object.hasOwn(journeys, String(id)) ? journeys[id] : undefined
  if (expected === undefined) {
    throw manifestError('cases must be exactly the four journeys L1-gl, L1-es, L2-gl and L2-es')
  }
  if (record.locale !== expected.locale || record.entry !== expected.entry) {
    throw manifestError(`${id} must be the ${expected.entry} journey in ${expected.locale}`)
  }
  if (record.refreshFailure !== expected.refreshFailure) {
    throw manifestError(`only L1-gl proves the refresh failure, so ${id} must not disagree`)
  }
  if ((record.search === undefined) === (expected.entry === 'name')) {
    throw manifestError(expected.entry === 'name' ? `${id} must carry its search` : `${id} is a coordinate journey without a search`)
  }
  return {
    id, ...expected, point: smokePoint(record.point, `${id} point`),
    ...(record.search === undefined ? {} : { search: smokeSearch(record.search, `${id} search`) }),
  }
}

function journeysOf(value: unknown): SmokeJourney[] {
  if (!Array.isArray(value)) {
    throw manifestError('cases are not a list')
  }
  const cases = value.map(journey)
  const ids = new Set(cases.map((item) => item.id))
  if (cases.length !== 4 || ids.size !== 4) {
    throw manifestError('cases must be exactly the four journeys L1-gl, L1-es, L2-gl and L2-es')
  }
  const point = (id: SmokeJourneyId) => cases.find((item) => item.id === id)!.point
  for (const [gl, es] of [['L1-gl', 'L1-es'], ['L2-gl', 'L2-es']] as const) {
    if (JSON.stringify(point(gl)) !== JSON.stringify(point(es))) {
      throw manifestError(`${gl} and ${es} must consult the same point`)
    }
  }
  if (near(point('L1-gl').centre, point('L2-gl').centre, 0)) {
    throw manifestError('coordinate and name journeys must use distinct cells')
  }
  return cases
}

// The windows start at every UTC hour of the selected Madrid day, so a
// daylight-saving day has 23 or 25, and each lasts exactly its duration.
function dayWindows(value: unknown, hours: number, day: string): SmokeWindow[] {
  const where = `${hours} h windows`
  if (!Array.isArray(value) || value.length === 0) {
    throw manifestError(`${where} are empty`)
  }
  const starts: number[] = []
  const windows = value.map((item, index) => {
    const window = fields(item, `${where} ${index}`, manifestError, ['start', 'end', 'category'])
    const start = instant(window.start, `${where} ${index} start`)
    if (instant(window.end, `${where} ${index} end`) - start !== hours * hour) {
      throw manifestError(`${where} ${index} does not last ${hours} h`)
    }
    if (typeof window.category !== 'string' || !categories.has(window.category)) {
      throw manifestError(`${where} ${index} has an unknown category`)
    }
    starts.push(start)
    return { start: window.start as string, end: window.end as string, category: window.category as SmokeCategory }
  })
  if (starts.some((start, index) => start % hour !== 0 || (index > 0 && start - starts[index - 1]! !== hour))) {
    throw manifestError(`${where} are not hourly and chronological`)
  }
  const first = starts[0]!
  const last = starts.at(-1)!
  if (madridDay.format(first) !== day || madridDay.format(first - hour) === day || madridDay.format(last) !== day || madridDay.format(last + hour) === day) {
    throw manifestError(`${where} do not cover the whole selected day`)
  }
  return windows
}

function selectedDay(value: unknown): string {
  const valid = typeof value === 'string' && dayPattern.test(value) &&
    new Date(`${value}T00:00:00Z`).toISOString().slice(0, 10) === value
  if (!valid) {
    throw manifestError('day is not a calendar date')
  }
  return value
}

/** Parses the public manifest the Go owner wrote from its reviewed expectations. */
export function parseLocationSmokeManifest(source: string): LocationSmokeManifest {
  const manifest = fields(parseJSON(source, manifestError), 'manifest', manifestError, ['version', 'run', 'origin', 'provenance', 'day', 'windows', 'cases'])
  if (manifest.version !== 1) {
    throw manifestError('only version 1 is supported')
  }
  const provenance = fields(manifest.provenance, 'provenance', manifestError, ['policy', 'model', 'grid', 'modelRun'])
  const day = selectedDay(manifest.day)
  const windowRecord = fields(manifest.windows, 'windows', manifestError, durations.map(String))
  const windows = Object.fromEntries(durations.map((hours) => [hours, dayWindows(windowRecord[hours], hours, day)])) as LocationSmokeManifest['windows']
  if (instant(provenance.modelRun, 'model run') >= Date.parse(windows[2][0]!.start)) {
    throw manifestError('the model run must precede the selected day')
  }
  return {
    version: 1,
    run: run(manifest.run, manifestError),
    origin: loopbackOrigin(manifest.origin, 'origin', manifestError),
    provenance: {
      policy: text(provenance.policy, 'policy', manifestError),
      model: text(provenance.model, 'model', manifestError),
      grid: text(provenance.grid, 'grid', manifestError),
      modelRun: provenance.modelRun as string,
    },
    day,
    windows,
    cases: journeysOf(manifest.cases),
  }
}

/**
 * Parses the owner-only control file of the manifest's run. Its origin is
 * the owner's separate loopback control listener, never the page origin; a
 * rejected token is never echoed.
 */
export function parseLocationSmokeControl(source: string, manifest: LocationSmokeManifest): LocationSmokeControl {
  const control = fields(parseJSON(source, controlError), 'control', controlError, ['version', 'run', 'origin', 'token'])
  if (control.version !== 1) {
    throw controlError('only version 1 is supported')
  }
  if (run(control.run, controlError) !== manifest.run) {
    throw controlError('it belongs to another run')
  }
  const origin = loopbackOrigin(control.origin, 'control origin', controlError)
  if (origin === manifest.origin) {
    throw controlError('the control origin must be a separate listener from the page origin')
  }
  if (typeof control.token !== 'string' || !/^[0-9a-f]{64}$/.test(control.token)) {
    throw controlError('the token is not 32 bytes of lowercase hex')
  }
  return { version: 1, run: control.run as string, origin, token: control.token }
}
