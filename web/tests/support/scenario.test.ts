import { describe, expect, it } from 'vitest'

import { parseSmokeManifest, resolveScenario, resolveSmokeManifestPath, scenarioGrep, scenarioNames, scenarioTag } from './scenario'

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
