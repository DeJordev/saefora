import assert from 'node:assert/strict'
import { access, chmod, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'

import { locationSmokeInventory } from '../tests/support/location-smoke-inventory.mjs'
import { parseLocationSmokeArguments, runLocationSmokeE2E } from './run-location-smoke-e2e.mjs'

const origin = 'http://127.0.0.1:41234'
const quiet = { write: () => {} }
const ready = async () => {}
const hour = 3_600_000
// Synthetic identities: the registered inventory stays empty until LE-31e.
const identities = [
  'chromium › location-smoke-coordinate.spec.ts › desktop › L1 gl: synthetic',
  'chromium › location-smoke-coordinate.spec.ts › desktop › L1 es: synthetic',
]
const inventory = { 'location-smoke': identities }

function windows(hours) {
  const first = Date.parse('2026-11-16T23:00:00Z')
  return Array.from({ length: 24 }, (_, index) => ({
    start: new Date(first + index * hour).toISOString().replace('.000', ''),
    end: new Date(first + (index + hours) * hour).toISOString().replace('.000', ''),
    category: 'favorable',
  }))
}

function point(longitude, latitude) {
  const centre = { longitude: longitude + 0.0001, latitude: latitude + 0.001 }
  const variables = ['air_temperature', 'hourly_precipitation', 'wind_speed', 'wind_direction', 'snow_level']
  return { selected: { longitude, latitude }, centre, effective: variables.map((variable) => ({ variable, coordinate: centre })) }
}

// A complete version 1 manifest, as parsed by location-smoke-manifest.ts.
function manifest() {
  const coordinate = point(-8.04813, 42.87734)
  const named = point(-7.57717, 42.61237)
  const search = {
    text: 'Serra Proba',
    results: [{ source: 'ngbe', id: '910001', name: 'Monte Proba Norte' }, { source: 'ngbe', id: '910002', name: 'Pena Proba Sur' }],
    choice: { source: 'ngbe', id: '910002' },
  }
  return {
    version: 1,
    run: 'location-smoke-42',
    origin,
    provenance: { policy: 'hiking-v1', model: 'WRF', grid: '1km', modelRun: '2026-11-15T09:00:00Z' },
    day: '2026-11-17',
    windows: { 2: windows(2), 4: windows(4), 6: windows(6) },
    cases: [
      { id: 'L1-gl', locale: 'gl', entry: 'coordinate', refreshFailure: true, point: coordinate },
      { id: 'L1-es', locale: 'es', entry: 'coordinate', refreshFailure: false, point: coordinate },
      { id: 'L2-gl', locale: 'gl', entry: 'name', refreshFailure: false, point: named, search },
      { id: 'L2-es', locale: 'es', entry: 'name', refreshFailure: false, point: named, search },
    ],
  }
}

const control = (overrides = {}) => ({ version: 1, run: 'location-smoke-42', origin: 'http://127.0.0.1:41235', token: 'a'.repeat(64), ...overrides })

// Writes the owner's two files with the modes the Go owner uses.
async function ownerFiles(t, { manifestValue = manifest(), controlValue = control(), controlMode = 0o600 } = {}) {
  const directory = await mkdtemp(join(tmpdir(), 'location-smoke-runner-test-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const manifestPath = join(directory, 'manifest.json')
  const controlPath = join(directory, 'control.json')
  await writeFile(manifestPath, JSON.stringify(manifestValue))
  await writeFile(controlPath, JSON.stringify(controlValue))
  await chmod(controlPath, controlMode)
  return { manifestPath, controlPath }
}

// Serves both localized location pages unless a path is overridden.
function pages(overrides = {}) {
  const requested = []
  const fetchPage = async (url, init) => {
    requested.push({ url, redirect: init.redirect })
    const { pathname } = new URL(url)
    const lang = pathname === '/localizacions/' ? 'gl' : 'es'
    const answer = overrides[pathname] ?? { status: 200, body: `<!doctype html><html lang="${lang}"><body></body></html>` }
    return new Response(answer.body, { status: answer.status, headers: { 'content-type': 'text/html' } })
  }
  return { requested, fetchPage }
}

function report(entries) {
  const suites = new Map()
  for (const { identity, results = [{ status: 'passed' }], status = 'expected' } of entries) {
    const [projectName, file, ...titles] = identity.split(' › ')
    if (!suites.has(file)) suites.set(file, { title: file, specs: [], suites: [] })
    suites.get(file).specs.push({ title: titles.join(' › '), file, tests: [{ projectName, expectedStatus: 'passed', status, results }] })
  }
  return JSON.stringify({ suites: [...suites.values()], errors: [] })
}

function playwrightDouble(text = report(identities.map((identity) => ({ identity }))), after = async () => {}) {
  const calls = []
  const run = async (options) => {
    calls.push(options)
    if (text !== null) await writeFile(options.reportPath, text)
    await after(options)
  }
  return { calls, run }
}

function run(files, options = {}) {
  return runLocationSmokeE2E({
    ...files, inventory, verifyBrowser: ready, fetchPage: pages().fetchPage, output: quiet, ...options,
  })
}

const exists = (path) => access(path).then(() => true, () => false)

test('the registered inventory is empty and the runner refuses it before reading anything', async () => {
  assert.deepEqual(locationSmokeInventory, { 'location-smoke': [] })
  const playwright = playwrightDouble()
  const browser = { checked: 0 }
  await assert.rejects(
    runLocationSmokeE2E({
      manifestPath: '/missing/manifest.json',
      controlPath: '/missing/control.json',
      verifyBrowser: async () => { browser.checked += 1 },
      runPlaywright: playwright.run,
      output: quiet,
    }),
    /no registered location-smoke browser tests/,
  )
  assert.equal(browser.checked, 0)
  assert.equal(playwright.calls.length, 0)
})

test('runs the registered identities once against the manifest origin with its own configuration', async (t) => {
  const files = await ownerFiles(t)
  const served = pages()
  const playwright = playwrightDouble()

  const summary = await run(files, { fetchPage: served.fetchPage, runPlaywright: playwright.run })

  assert.equal(summary, 'Location smoke browser run verified: location-smoke 2 tests.')
  assert.deepEqual(served.requested, [
    { url: `${origin}/localizacions/`, redirect: 'manual' },
    { url: `${origin}/es/localizaciones/`, redirect: 'manual' },
  ])
  assert.equal(playwright.calls.length, 1)
  const [call] = playwright.calls
  assert.equal(call.origin, origin)
  assert.equal(call.scenario, 'location-smoke')
  assert.equal(call.mode, 'full')
  assert.deepEqual(call.playwrightArguments, ['--config', 'playwright.location-smoke.config.ts'])
  assert.deepEqual(call.environment, { E2E_LOCATION_SMOKE_MANIFEST: files.manifestPath, E2E_LOCATION_SMOKE_CONTROL: files.controlPath })
  assert.equal(await exists(dirname(call.reportPath)), false)
})

test('a report that misses, repeats or retries an identity is never acceptance', async (t) => {
  const files = await ownerFiles(t)
  const [first, second] = identities
  const reports = {
    'executed no browser tests': report([]),
    'missing identities': report([{ identity: first }]),
    'duplicate identities': report([{ identity: first }, { identity: first }, { identity: second }]),
    'did not pass exactly once': report([{ identity: first }, { identity: second, status: 'flaky', results: [{ status: 'failed' }, { status: 'passed' }] }]),
  }
  for (const [reason, text] of Object.entries(reports)) {
    await assert.rejects(run(files, { runPlaywright: playwrightDouble(text).run }), new RegExp(reason))
  }
})

test('the command line accepts only the two absolute owner paths', () => {
  assert.deepEqual(
    parseLocationSmokeArguments(['--manifest', '/run/manifest.json', '--control', '/run/control.json']),
    { manifestPath: '/run/manifest.json', controlPath: '/run/control.json' },
  )
  const refused = {
    'exactly --manifest <path> --control <path>': [
      [],
      ['--manifest', '/run/manifest.json'],
      ['--control', '/run/control.json', '--manifest', '/run/manifest.json'],
      ['--manifest', '/run/manifest.json', '--control', '/run/control.json', '--retries=2'],
      ['--manifest', '/run/manifest.json', '--control', '/run/control.json', '--config', 'playwright.config.ts'],
      ['--manifest', '/run/manifest.json', '--control', '/run/control.json', '--grep', 'L1'],
    ],
    'must be absolute': [['--manifest', 'manifest.json', '--control', '/run/control.json'], ['--manifest', '/run/manifest.json', '--control', 'control.json']],
    'must be different files': [['--manifest', '/run/smoke.json', '--control', '/run/smoke.json']],
  }
  for (const [reason, argumentLists] of Object.entries(refused)) {
    for (const argv of argumentLists) {
      assert.throws(() => parseLocationSmokeArguments(argv), new RegExp(reason), argv.join(' '))
    }
  }
})

test('refuses unreadable, malformed or cross-run owner files before any browser starts', async (t) => {
  const cases = {
    'could not be read': async () => ({ ...(await ownerFiles(t)), manifestPath: '/missing/location-smoke-manifest.json' }),
    'Invalid location smoke manifest': () => ownerFiles(t, { manifestValue: { ...manifest(), database: 'postgres://owner' } }),
    'belongs to another run': () => ownerFiles(t, { controlValue: control({ run: 'location-smoke-43' }) }),
    'separate listener': () => ownerFiles(t, { controlValue: control({ origin }) }),
    'readable only by its owner': () => ownerFiles(t, { controlMode: 0o644 }),
  }
  for (const [reason, prepare] of Object.entries(cases)) {
    const playwright = playwrightDouble()
    await assert.rejects(run(await prepare(), { runPlaywright: playwright.run }), new RegExp(reason))
    assert.equal(playwright.calls.length, 0, reason)
  }
})

test('the control token never appears in a refusal', async (t) => {
  const token = 'b'.repeat(64)
  const files = await ownerFiles(t, { controlValue: control({ token, run: 'location-smoke-43' }) })
  await assert.rejects(run(files, { runPlaywright: playwrightDouble().run }), (error) => !error.message.includes(token))
})

test('refuses an origin that does not serve both localized location pages', async (t) => {
  const files = await ownerFiles(t)
  const cases = {
    'did not answer 200': { '/es/localizaciones/': { status: 404, body: '' } },
    'answered a redirect': { '/localizacions/': { status: 308, body: '' } },
    'must declare lang="gl"': { '/localizacions/': { status: 200, body: '<html lang="es"></html>' } },
  }
  for (const [reason, overrides] of Object.entries(cases)) {
    const playwright = playwrightDouble()
    await assert.rejects(run(files, { fetchPage: pages(overrides).fetchPage, runPlaywright: playwright.run }), new RegExp(reason))
    assert.equal(playwright.calls.length, 0, reason)
  }
  const unreachable = async () => { throw new TypeError('fetch failed') }
  await assert.rejects(run(files, { fetchPage: unreachable }), /is not reachable/)
})

test('bounds the page checks and the browser pass by their stated timeouts', async (t) => {
  const files = await ownerFiles(t)
  const signals = []
  const fetchPage = async (url, init) => {
    signals.push(init.signal)
    return pages().fetchPage(url, init)
  }
  const playwright = playwrightDouble()
  await run(files, { fetchPage, runPlaywright: playwright.run })
  assert.equal(signals.length, 2)
  assert.ok(signals.every((signal) => signal instanceof AbortSignal && !signal.aborted))
  assert.ok(playwright.calls[0].signal instanceof AbortSignal)

  const held = playwrightDouble(null, ({ signal }) => new Promise((resolve, reject) => {
    signal.addEventListener('abort', () => reject(signal.reason), { once: true })
  }))
  await assert.rejects(run(files, { runPlaywright: held.run, passTimeoutMs: 20 }), /did not finish within its 20 ms bound/)
})

test('an interruption stops the browser pass and is reported as such', async (t) => {
  const files = await ownerFiles(t)
  const interruption = new AbortController()
  const held = playwrightDouble(null, ({ signal }) => new Promise((resolve, reject) => {
    signal.addEventListener('abort', () => reject(signal.reason), { once: true })
    interruption.abort()
  }))
  await assert.rejects(run(files, { runPlaywright: held.run, signal: interruption.signal }), /location smoke browser run was interrupted/)
})

test('an interruption cancels a held page check before browser startup', async (t) => {
  const files = await ownerFiles(t)
  const interruption = new AbortController()
  const entered = Promise.withResolvers()
  const pending = Promise.withResolvers()
  const playwright = playwrightDouble()
  const fetchPage = async (url, { signal }) => {
    signal.addEventListener('abort', () => pending.reject(signal.reason), { once: true })
    entered.resolve(signal)
    return pending.promise
  }
  const result = assert.rejects(run(files, { fetchPage, runPlaywright: playwright.run, signal: interruption.signal }), /was interrupted/)
  t.after(async () => {
    pending.reject(new Error('release the held page after an assertion failure'))
    await result
  })
  const pageSignal = await entered.promise
  interruption.abort()
  assert.equal(pageSignal.aborted, true, 'the in-flight page request must be cancelled immediately')
  await result
  assert.equal(playwright.calls.length, 0)
})
