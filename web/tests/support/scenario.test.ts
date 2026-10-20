import { describe, expect, it } from 'vitest'

import {
  parseDetailSmokeManifest, parseSmokeManifest, resolveDetailSmokeManifestPath, resolveScenario, resolveSmokeManifestPath, scenarioGrep, scenarioNames, scenarioTag,
} from './scenario'

describe('resolveScenario', () => {
  it('accepts every scenario the E2E runner manages', () => {
    for (const name of scenarioNames) {
      expect(resolveScenario(name)).toBe(name)
    }
  })

  it('rejects an absent scenario instead of letting the suite assert nothing', () => {
    expect(() => resolveScenario(undefined)).toThrow(/E2E_SCENARIO/)
  })

  it('rejects an unknown scenario instead of skipping every browser assertion', () => {
    expect(() => resolveScenario('redy')).toThrow(/ready, unavailable, smoke/)
  })

  it('rejects an inherited object property that is not a scenario', () => {
    expect(() => resolveScenario('toString')).toThrow(/E2E_SCENARIO/)
  })
})

describe('scenarioGrep', () => {
  // Playwright matches project grep against the title followed by its tags.
  const grepTitle = (title: string, tags: string[]) => [title, ...tags].join(' ')

  it('selects only tests tagged with the running scenario', () => {
    const ready = scenarioGrep('ready')
    expect(ready.test(grepTitle('ready: / opens the catalogue', [scenarioTag('ready')]))).toBe(true)
    expect(ready.test(grepTitle('unavailable: / shows feedback', [scenarioTag('unavailable')]))).toBe(false)
  })

  it('ignores a scenario name that only appears in the title', () => {
    expect(scenarioGrep('unavailable').test(grepTitle('unavailable: / shows feedback', []))).toBe(false)
  })

  it('does not select a tag that merely starts with the scenario name', () => {
    expect(scenarioGrep('ready').test(grepTitle('a test', ['@ready-later']))).toBe(false)
  })
})

describe('resolveSmokeManifestPath', () => {
  const origin = 'http://127.0.0.1:41234'

  it('requires a manifest only for the smoke scenario', () => {
    expect(resolveSmokeManifestPath('ready', undefined, origin)).toBeUndefined()
    expect(resolveSmokeManifestPath('smoke', '/tmp/manifest.json', origin)).toBe('/tmp/manifest.json')
  })

  it('rejects a smoke scenario without its owned manifest', () => {
    expect(() => resolveSmokeManifestPath('smoke', undefined, origin)).toThrow(/E2E_SMOKE_MANIFEST/)
    expect(() => resolveSmokeManifestPath('smoke', 'relative.json', origin)).toThrow(/absolute/)
  })

  it('rejects a manifest outside the smoke scenario or a non-loopback origin', () => {
    expect(() => resolveSmokeManifestPath('ready', '/tmp/manifest.json', origin)).toThrow(/only for the smoke scenario/)
    expect(() => resolveSmokeManifestPath('smoke', '/tmp/manifest.json', 'https://saefora.com')).toThrow(/loopback/)
  })
})

describe('resolveDetailSmokeManifestPath', () => {
  const origin = 'http://127.0.0.1:41234'

  it('requires a manifest only for the detail-smoke scenario', () => {
    expect(resolveDetailSmokeManifestPath('detail-ready', undefined, origin)).toBeUndefined()
    expect(resolveDetailSmokeManifestPath('detail-smoke', '/tmp/detail-manifest.json', origin)).toBe('/tmp/detail-manifest.json')
  })

  it('rejects a detail-smoke scenario without its owned manifest', () => {
    expect(() => resolveDetailSmokeManifestPath('detail-smoke', undefined, origin)).toThrow(/E2E_DETAIL_SMOKE_MANIFEST/)
    expect(() => resolveDetailSmokeManifestPath('detail-smoke', 'relative.json', origin)).toThrow(/absolute/)
  })

  it('rejects a detail manifest outside the detail-smoke scenario or a non-loopback origin', () => {
    expect(() => resolveDetailSmokeManifestPath('detail-ready', '/tmp/detail-manifest.json', origin)).toThrow(/only for the detail-smoke scenario/)
    expect(() => resolveDetailSmokeManifestPath('detail-smoke', '/tmp/detail-manifest.json', 'https://saefora.com')).toThrow(/loopback/)
  })
})

describe('parseSmokeManifest', () => {
  const short = 'b6a1d1b0-0000-4000-8000-000000000001'
  const long = 'a6a1d1b0-0000-4000-8000-000000000002'
  const valid = {
    area: '-7.33,43.435,-7.25,43.48',
    routes: [
      { id: short, intendedDurationMinutes: 220, name: { gl: 'Ruta curta', es: 'Ruta corta' } },
      { id: long, intendedDurationMinutes: 250, name: { gl: 'Ruta longa' } },
    ],
  }

  it('returns the owned routes in served order with their facts', () => {
    const manifest = parseSmokeManifest(JSON.stringify(valid))
    expect(manifest.area).toBe(valid.area)
    expect(manifest.routes.map((route) => route.id)).toEqual([long, short])
    expect(manifest.short.id).toBe(short)
    expect(manifest.long.id).toBe(long)
  })

  it.each([
    ['malformed JSON', '{'],
    ['an invalid area', JSON.stringify({ ...valid, area: '-7.33,43.48,-7.25,43.435' })],
    ['a missing route', JSON.stringify({ ...valid, routes: valid.routes.slice(0, 1) })],
    ['a non-UUID id', JSON.stringify({ ...valid, routes: [{ ...valid.routes[0], id: 'x' }, valid.routes[1]] })],
    ['unexpected durations', JSON.stringify({ ...valid, routes: [valid.routes[0], { ...valid.routes[1], intendedDurationMinutes: 240 }] })],
    ['a missing Galician name', JSON.stringify({ ...valid, routes: [valid.routes[0], { ...valid.routes[1], name: { es: 'x' } }] })],
  ])('rejects %s', (_, text) => {
    expect(() => parseSmokeManifest(text)).toThrow(/smoke manifest/)
  })
})

describe('detail scenarios', () => {
  it('selects the deterministic and real detail passes by their own tags', () => {
    expect(resolveScenario('detail-ready')).toBe('detail-ready')
    expect(resolveScenario('detail-smoke')).toBe('detail-smoke')
    expect(scenarioGrep('ready').test('a test @detail-ready')).toBe(false)
    expect(scenarioGrep('smoke').test('a test @detail-smoke')).toBe(false)
    expect(scenarioGrep('detail-ready').test('a test @detail-ready')).toBe(true)
  })

  it('keeps the catalogue smoke manifest out of the detail passes', () => {
    expect(() => resolveSmokeManifestPath('detail-smoke', '/tmp/manifest.json', 'http://127.0.0.1:1')).toThrow(/only for the smoke scenario/)
  })
})

describe('parseDetailSmokeManifest', () => {
  const valid = {
    version: 1,
    origin: 'http://127.0.0.1:41234',
    area: '-7.33,43.435,-7.25,43.48',
    route: {
      id: 'b6a1d1b0-0000-4000-8000-000000000001',
      name: { gl: 'Ruta da proba', es: 'Ruta de la prueba' },
      intendedDurationMinutes: 220,
      distanceMeters: 9100,
      ascentMeters: 420,
    },
    evaluation: {
      evaluationDurationHours: 4,
      policyVersion: 'hiking-v1',
      forecast: { model: 'WRF', referenceTime: '2031-03-10T00:00:00Z' },
      consultedAt: '2031-03-10T06:00:00Z',
      candidates: [
        { start: '2031-03-10T08:00:00Z', end: '2031-03-10T12:00:00Z', category: 'favorable' },
        { start: '2031-03-11T08:00:00Z', end: '2031-03-11T12:00:00Z', category: 'mixed' },
      ],
    },
  }
  const text = (change: (manifest: typeof valid) => unknown) => JSON.stringify(change(structuredClone(valid)))

  it('returns the owned origin, route facts and expected evaluation', () => {
    expect(parseDetailSmokeManifest(JSON.stringify(valid))).toEqual(valid)
  })

  it('accepts a Galician-only route name and the IPv6 loopback', () => {
    const manifest = parseDetailSmokeManifest(text((m) => ({ ...m, origin: 'http://[::1]:41234', route: { ...m.route, name: { gl: 'Ruta' } } })))
    expect(manifest.origin).toBe('http://[::1]:41234')
    expect(manifest.route.name).toEqual({ gl: 'Ruta' })
  })

  it.each([
    ['malformed JSON', '{'],
    ['an unknown version', text((m) => ({ ...m, version: 2 }))],
    ['a missing version', text((m) => ({ ...m, version: undefined }))],
    ['an unexpected field', text((m) => ({ ...m, signingKey: 'secret' }))],
    ['an unexpected route field', text((m) => ({ ...m, route: { ...m.route, revision: 3 } }))],
    ['a non-loopback origin', text((m) => ({ ...m, origin: 'http://192.168.1.4:41234' }))],
    ['an HTTPS origin', text((m) => ({ ...m, origin: 'https://127.0.0.1:41234' }))],
    ['an origin with a path', text((m) => ({ ...m, origin: 'http://127.0.0.1:41234/rutas/' }))],
    ['an origin with a query', text((m) => ({ ...m, origin: 'http://127.0.0.1:41234?token=x' }))],
    ['an origin with credentials', text((m) => ({ ...m, origin: 'http://user:pass@127.0.0.1:41234' }))],
    ['an invalid area', text((m) => ({ ...m, area: '-7.25,43.435,-7.33,43.48' }))],
    ['a non-UUID route id', text((m) => ({ ...m, route: { ...m.route, id: 'route-1' } }))],
    ['a missing Galician name', text((m) => ({ ...m, route: { ...m.route, name: { es: 'Ruta' } } }))],
    ['a fractional intended duration', text((m) => ({ ...m, route: { ...m.route, intendedDurationMinutes: 220.5 } }))],
    ['a negative distance', text((m) => ({ ...m, route: { ...m.route, distanceMeters: -1 } }))],
    ['a missing ascent', text((m) => ({ ...m, route: { ...m.route, ascentMeters: undefined } }))],
    ['a rounded duration that does not match the route', text((m) => ({ ...m, evaluation: { ...m.evaluation, evaluationDurationHours: 3 } }))],
    ['an empty policy version', text((m) => ({ ...m, evaluation: { ...m.evaluation, policyVersion: '' } }))],
    ['a missing model', text((m) => ({ ...m, evaluation: { ...m.evaluation, forecast: { referenceTime: m.evaluation.forecast.referenceTime } } }))],
    ['a run time without UTC designator', text((m) => ({ ...m, evaluation: { ...m.evaluation, forecast: { ...m.evaluation.forecast, referenceTime: '2031-03-10T00:00:00' } } }))],
    ['an invalid consultation time', text((m) => ({ ...m, evaluation: { ...m.evaluation, consultedAt: '2031-13-40T00:00:00Z' } }))],
    ['a consultation before the run', text((m) => ({ ...m, evaluation: { ...m.evaluation, consultedAt: '2031-03-09T23:00:00Z' } }))],
    ['no candidates', text((m) => ({ ...m, evaluation: { ...m.evaluation, candidates: [] } }))],
    ['an unknown category', text((m) => ({ ...m, evaluation: { ...m.evaluation, candidates: [{ ...m.evaluation.candidates[0], category: 'good' }, m.evaluation.candidates[1]] } }))],
    ['a candidate ending before it starts', text((m) => ({ ...m, evaluation: { ...m.evaluation, candidates: [{ ...m.evaluation.candidates[0], end: '2031-03-10T07:00:00Z' }, m.evaluation.candidates[1]] } }))],
    ['candidates out of order', text((m) => ({ ...m, evaluation: { ...m.evaluation, candidates: m.evaluation.candidates.toReversed() } }))],
    ['candidates on a single local day', text((m) => ({ ...m, evaluation: { ...m.evaluation, candidates: [m.evaluation.candidates[0], { ...m.evaluation.candidates[0], start: '2031-03-10T22:30:00Z', end: '2031-03-11T02:30:00Z' }] } }))],
  ])('rejects %s', (_, manifest) => {
    expect(() => parseDetailSmokeManifest(manifest)).toThrow(/Invalid detail smoke manifest/)
  })

  it('groups candidate days in Europe/Madrid, not UTC', () => {
    // 23:30 UTC on 10 March is already 11 March in Madrid.
    const crossing = text((m) => ({ ...m, evaluation: { ...m.evaluation, candidates: [m.evaluation.candidates[0], { ...m.evaluation.candidates[0], start: '2031-03-10T23:30:00Z', end: '2031-03-11T03:30:00Z' }] } }))
    expect(parseDetailSmokeManifest(crossing).evaluation.candidates).toHaveLength(2)
  })
})
