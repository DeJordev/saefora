import { describe, expect, it } from 'vitest'

import { parseLocationSmokeControl, parseLocationSmokeManifest } from './location-smoke-manifest'

const hour = 3_600_000

// Drafts are deliberately untyped JSON: each test corrupts an arbitrary field.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Draft = any
const variables = ['air_temperature', 'hourly_precipitation', 'wind_speed', 'wind_direction', 'snow_level']

// Hourly windows starting at every UTC hour of one Europe/Madrid day.
function windows(firstStart: string, count: number, hours: number) {
  const first = Date.parse(firstStart)
  return Array.from({ length: count }, (_, index) => ({
    start: new Date(first + index * hour).toISOString().replace('.000', ''),
    end: new Date(first + (index + hours) * hour).toISOString().replace('.000', ''),
    category: index === 13 ? 'mixed' : 'favorable',
  }))
}

function point(longitude: number, latitude: number) {
  const centre = { longitude: longitude + 0.0001, latitude: latitude + 0.001 }
  return {
    selected: { longitude, latitude },
    centre,
    effective: variables.map((variable, index) => ({ variable, coordinate: { longitude: centre.longitude + index * 0.0005, latitude: centre.latitude } })),
  }
}

const search = {
  text: 'Serra Proba',
  results: [
    { source: 'cartociudad_population', id: '150000123', name: 'Serra de Proba' },
    { source: 'ngbe', id: '910001', name: 'Monte Proba Norte' },
    { source: 'ngbe', id: '910002', name: 'Pena Proba Sur' },
  ],
  choice: { source: 'ngbe', id: '910002' },
}

// A complete version 1 manifest for 2026-11-17 (CET); every call is a fresh copy.
function manifest(): Draft {
  const coordinate = point(-8.04813, 42.87734)
  const named = point(-7.57717, 42.61237)
  return {
    version: 1,
    run: 'location-smoke-42',
    origin: 'http://127.0.0.1:41234',
    provenance: { policy: 'hiking-v1', model: 'WRF', grid: '1km', modelRun: '2026-11-15T09:00:00Z' },
    day: '2026-11-17',
    windows: { 2: windows('2026-11-16T23:00:00Z', 24, 2), 4: windows('2026-11-16T23:00:00Z', 24, 4), 6: windows('2026-11-16T23:00:00Z', 24, 6) },
    cases: [
      { id: 'L1-gl', locale: 'gl', entry: 'coordinate', refreshFailure: true, point: coordinate },
      { id: 'L1-es', locale: 'es', entry: 'coordinate', refreshFailure: false, point: structuredClone(coordinate) },
      { id: 'L2-gl', locale: 'gl', entry: 'name', refreshFailure: false, point: named, search: structuredClone(search) },
      { id: 'L2-es', locale: 'es', entry: 'name', refreshFailure: false, point: structuredClone(named), search: structuredClone(search) },
    ],
  }
}

function parse(value: unknown) {
  return parseLocationSmokeManifest(JSON.stringify(value))
}

function rejects(change: (value: Draft) => void, reason: RegExp) {
  const value = manifest()
  change(value)
  expect(() => parse(value)).toThrow(reason)
}

describe('parseLocationSmokeManifest', () => {
  it('accepts the four journeys with their reviewed expectations', () => {
    const parsed = parse(manifest())
    expect(parsed.run).toBe('location-smoke-42')
    expect(parsed.cases.map((journey) => journey.id)).toEqual(['L1-gl', 'L1-es', 'L2-gl', 'L2-es'])
    expect(parsed.cases[2]?.search?.choice).toEqual({ source: 'ngbe', id: '910002' })
    expect(parsed.windows[6]).toHaveLength(24)
    expect(parsed.windows[6][13]).toEqual({ start: '2026-11-17T12:00:00Z', end: '2026-11-17T18:00:00Z', category: 'mixed' })
  })

  it('accepts the 23 windows of a spring daylight-saving day', () => {
    const value = manifest()
    value.provenance.modelRun = '2026-03-27T09:00:00Z'
    value.day = '2026-03-29'
    value.windows = { 2: windows('2026-03-28T23:00:00Z', 23, 2), 4: windows('2026-03-28T23:00:00Z', 23, 4), 6: windows('2026-03-28T23:00:00Z', 23, 6) }
    expect(parse(value).windows[2]).toHaveLength(23)
  })

  it('rejects text that is not JSON or a version it does not know', () => {
    expect(() => parseLocationSmokeManifest('{')).toThrow(/not JSON/)
    rejects((value) => { value.version = 2 }, /version 1/)
  })

  it('rejects unknown fields so a private value cannot ride along', () => {
    rejects((value) => { value.token = 'a'.repeat(64) }, /unknown \[token\]/)
    rejects((value) => { value.provenance.databaseUrl = 'postgres://localhost/saefora' }, /unknown \[databaseUrl\]/)
    rejects((value) => { value.cases[0].point.forecastKey = 'secret' }, /unknown \[forecastKey\]/)
  })

  it('rejects missing fields', () => {
    rejects((value) => { delete value.day }, /missing \[day\]/)
    rejects((value) => { delete value.cases[1].refreshFailure }, /missing \[refreshFailure\]/)
    rejects((value) => { delete value.cases[2].search }, /must carry its search/)
  })

  it('rejects malformed, non-loopback or non-origin addresses', () => {
    rejects((value) => { value.origin = 'not a url' }, /origin/)
    rejects((value) => { value.origin = 'https://saefora.com' }, /loopback/)
    rejects((value) => { value.origin = 'https://127.0.0.1:41234' }, /loopback/)
    rejects((value) => { value.origin = 'http://127.0.0.1:41234/es/' }, /loopback/)
  })

  it('rejects a run that is not an owned location smoke run', () => {
    rejects((value) => { value.run = 'location-smoke-' }, /run/)
    rejects((value) => { value.run = 'smoke-42' }, /run/)
  })

  it('rejects invalid coordinates', () => {
    rejects((value) => { value.cases[0].point.selected.latitude = 91 }, /coordinate/)
    rejects((value) => { value.cases[0].point.selected.longitude = '-8.04' }, /coordinate/)
    rejects((value) => { value.cases[0].point.selected = { ...value.cases[0].point.centre } }, /off-grid/)
    rejects((value) => { value.cases[0].point.centre.latitude += 0.02 }, /cell/)
    rejects((value) => { value.cases[0].point.effective[4].coordinate.longitude += 0.02 }, /effective/)
  })

  it('requires each canonical variable exactly once', () => {
    rejects((value) => { value.cases[0].point.effective.pop() }, /variables/)
    rejects((value) => { value.cases[0].point.effective[3].variable = 'wind_speed' }, /variables/)
    rejects((value) => { value.cases[0].point.effective[4].variable = 'humidity' }, /variables/)
  })

  it('rejects concatenated variable names masquerading as all bindings', () => {
    rejects((value) => {
      for (const journey of value.cases.slice(0, 2)) {
        journey.point.effective = [{
          variable: [...variables].sort().join(','),
          coordinate: journey.point.centre,
        }]
      }
    }, /variables/)
  })

  it('rejects hourly windows shifted off the UTC hour', () => {
    rejects((value) => {
      for (const duration of [2, 4, 6]) {
        for (const window of value.windows[duration]) {
          window.start = new Date(Date.parse(window.start) + hour / 2).toISOString().replace('.000', '')
          window.end = new Date(Date.parse(window.end) + hour / 2).toISOString().replace('.000', '')
        }
      }
    }, /hourly/)
  })

  it('rejects non-string search choice identifiers without coercing them', () => {
    for (const id of [910002, ['910002']]) {
      rejects((value) => { value.cases[2].search.choice.id = id }, /choice id/)
    }
  })

  it('rejects durations other than exactly 2, 4 and 6 hours', () => {
    rejects((value) => { delete value.windows[4] }, /missing \[4\]/)
    rejects((value) => { value.windows[3] = value.windows[2] }, /unknown \[3\]/)
  })

  it('rejects unknown categories and malformed instants', () => {
    rejects((value) => { value.windows[2][0].category = 'good' }, /category/)
    rejects((value) => { value.windows[2][0].start = '2026-11-16T23:00:00+00:00' }, /UTC instant/)
    rejects((value) => { value.windows[2][0].start = '2026-11-16T25:00:00Z' }, /UTC instant/)
    rejects((value) => { value.provenance.modelRun = 'yesterday' }, /UTC instant/)
    rejects((value) => { value.day = '2026-02-30' }, /day/)
  })

  it('rejects windows whose length or order is inconsistent', () => {
    rejects((value) => { value.windows[4][5].end = value.windows[2][5].end }, /4 h/)
    rejects((value) => { value.windows[2].reverse() }, /hourly/)
    rejects((value) => { value.windows[2].splice(7, 1) }, /hourly/)
    rejects((value) => { value.windows[6] = [] }, /empty/)
  })

  it('rejects windows that do not cover exactly the selected local day', () => {
    rejects((value) => { value.windows[2].pop() }, /whole selected day/)
    rejects((value) => { value.windows[2].shift() }, /whole selected day/)
    rejects((value) => { value.day = '2026-11-18' }, /whole selected day/)
  })

  it('rejects a run that is not older than the selected day', () => {
    rejects((value) => { value.provenance.modelRun = '2026-11-17T00:00:00Z' }, /precede/)
  })

  it('rejects missing, duplicate or unknown journeys', () => {
    rejects((value) => { value.cases.pop() }, /exactly the four journeys/)
    rejects((value) => { value.cases[1] = structuredClone(value.cases[0]) }, /exactly the four journeys/)
    rejects((value) => { value.cases[3].id = 'L3-es' }, /exactly the four journeys/)
  })

  it('rejects a journey whose locale, entry or failure role does not match its identity', () => {
    rejects((value) => { value.cases[1].locale = 'gl' }, /L1-es/)
    rejects((value) => { value.cases[0].entry = 'name' }, /L1-gl/)
    rejects((value) => { value.cases[0].refreshFailure = false }, /refresh failure/)
    rejects((value) => { value.cases[3].refreshFailure = true }, /refresh failure/)
    rejects((value) => { value.cases[0].search = structuredClone(search) }, /coordinate journey/)
  })

  it('requires both locales of an entry to share one cell, distinct from the other entry', () => {
    rejects((value) => { value.cases[1].point.selected.latitude += 0.0001 }, /same point/)
    rejects((value) => { for (const journey of value.cases.slice(2)) journey.point = structuredClone(value.cases[0].point) }, /distinct cells/)
  })

  it('requires an explicit, non-first NGBE choice among distinct results', () => {
    rejects((value) => { value.cases[2].search.choice = { source: 'cartociudad_population', id: '150000123' } }, /non-first NGBE/)
    rejects((value) => { value.cases[2].search.results.reverse() }, /non-first NGBE/)
    rejects((value) => { value.cases[2].search.choice = { source: 'ngbe', id: '999' } }, /non-first NGBE/)
    rejects((value) => { value.cases[2].search.results[1] = { ...value.cases[2].search.results[2] } }, /duplicate/)
    rejects((value) => { value.cases[2].search.text = '' }, /search text/)
  })
})

describe('parseLocationSmokeControl', () => {
  const owned = parse(manifest())
  const control = { version: 1, run: 'location-smoke-42', origin: 'http://127.0.0.1:41999', token: 'ab'.repeat(32) }

  it('accepts the private control channel of the manifest run', () => {
    expect(parseLocationSmokeControl(JSON.stringify(control), owned)).toEqual(control)
  })

  it('rejects a control file of another run', () => {
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, run: 'location-smoke-43' }), owned)).toThrow(/another run/)
  })

  it('rejects a control origin that is not a separate loopback listener', () => {
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, origin: owned.origin }), owned)).toThrow(/separate/)
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, origin: 'http://192.168.1.2:41999' }), owned)).toThrow(/loopback/)
  })

  it('rejects malformed tokens and unknown or missing fields', () => {
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, token: 'AB'.repeat(32) }), owned)).toThrow(/token/)
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, token: 'ab' }), owned)).toThrow(/token/)
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, databaseUrl: 'postgres://x' }), owned)).toThrow(/unknown \[databaseUrl\]/)
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, version: undefined }), owned)).toThrow(/missing \[version\]/)
    expect(() => parseLocationSmokeControl('[]', owned)).toThrow(/not an object/)
  })

  it('never echoes a rejected token', () => {
    const token = 'zz'.repeat(32)
    expect(() => parseLocationSmokeControl(JSON.stringify({ ...control, token }), owned)).toThrow(expect.objectContaining({ message: expect.not.stringContaining(token) }))
  })
})
