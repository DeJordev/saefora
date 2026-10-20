import assert from 'node:assert/strict'
import { access, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'

import { allRoutes, FORECAST_SENTINELS, staticRoute, tokens } from '../tests/e2e/route-detail-evaluation-fixtures.mjs'
import { detailFixtureAPI, runDetailE2E, runDetailReadyPass } from './run-detail-e2e.mjs'

const inventory = {
  'detail-ready': ['chromium › a.spec.ts › detail-ready: one', 'chromium › a.spec.ts › detail-ready: two'],
  'detail-smoke': ['chromium › a.spec.ts › detail-smoke: three'],
}

const quiet = { write: () => {} }

// Writes a minimal Playwright JSON report in which every identity passed once.
async function writeReport(path, identities, status = 'passed') {
  const specs = identities.map((identity) => {
    const [projectName, , title] = identity.split(' › ')
    return {
      title,
      file: 'a.spec.ts',
      tests: [{ projectName, expectedStatus: 'passed', status: status === 'passed' ? 'expected' : 'unexpected', results: [{ status }] }],
    }
  })
  await writeFile(path, JSON.stringify({ suites: [{ title: 'a.spec.ts', file: 'a.spec.ts', specs, suites: [] }], errors: [] }))
}

async function listen(handler) {
  const server = createServer(handler)
  await new Promise((resolveListen) => server.listen(0, '127.0.0.1', resolveListen))
  return {
    origin: `http://127.0.0.1:${server.address().port}`,
    close: () => new Promise((resolveClose) => {
      server.closeAllConnections()
      server.close(resolveClose)
    }),
  }
}

// A harness double that serves the fixture API it was given, like the real
// one, and records how it was started and stopped.
function harnessDouble() {
  const double = { started: [], stopped: 0 }
  double.start = async (options) => {
    double.started.push(options)
    options.onGenerated()
    const api = await listen(options.handleAPI)
    double.apiOrigin = api.origin
    return {
      origin: 'http://127.0.0.1:41000',
      apiOrigin: api.origin,
      stop: async () => {
        double.stopped += 1
        await api.close()
      },
    }
  }
  return double
}

function playwrightDouble(behaviour = async ({ scenario, reportPath }) => writeReport(reportPath, inventory[scenario])) {
  const calls = []
  const run = async (options) => {
    calls.push(options)
    await behaviour(options)
  }
  return { calls, run }
}

async function exists(path) {
  return access(path).then(() => true, () => false)
}

test('runs the deterministic detail pass against its own generated release', async () => {
  const harness = harnessDouble()
  const playwright = playwrightDouble()

  const summary = await runDetailE2E({ playwrightArguments: [], startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet })

  assert.equal(summary, 'Detail browser run verified: detail-ready 2 tests.')
  assert.equal(harness.started.length, 1)
  assert.deepEqual(harness.started[0].forecastSentinels, FORECAST_SENTINELS)
  assert.equal(playwright.calls.length, 1)
  const [call] = playwright.calls
  assert.equal(call.origin, 'http://127.0.0.1:41000')
  assert.equal(call.scenario, 'detail-ready')
  assert.equal(call.mode, 'full')
  assert.deepEqual(call.playwrightArguments, [])
  assert.equal(call.environment.E2E_DETAIL_SMOKE_MANIFEST, undefined)
  assert.equal(harness.stopped, 1)
  assert.equal(await exists(dirname(call.reportPath)), false)
})

test('returns the verified count into the caller-owned report directory for the default command', async (t) => {
  const reports = await mkdtemp(join(tmpdir(), 'saefora-detail-pass-'))
  t.after(() => rm(reports, { recursive: true, force: true }))
  const harness = harnessDouble()
  const playwright = playwrightDouble()

  const executed = await runDetailReadyPass({ playwrightArguments: [], reports, startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet })

  assert.equal(executed, 2)
  assert.equal(dirname(playwright.calls[0].reportPath), reports)
  assert.equal(await exists(reports), true)
  assert.equal(harness.stopped, 1)
})

test('lets a focused detail pass of the default command execute nothing so the combined run decides', async (t) => {
  const reports = await mkdtemp(join(tmpdir(), 'saefora-detail-pass-'))
  t.after(() => rm(reports, { recursive: true, force: true }))
  const harness = harnessDouble()
  const playwright = playwrightDouble(async ({ reportPath }) => writeReport(reportPath, []))

  const executed = await runDetailReadyPass({
    playwrightArguments: ['--grep', 'catalogue'], reports, startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet,
  })

  assert.equal(executed, 0)
  assert.equal(playwright.calls[0].mode, 'focused')
  assert.equal(harness.stopped, 1)
})

test('reports a focused detail run without claiming acceptance', async () => {
  const harness = harnessDouble()
  const playwright = playwrightDouble(async ({ reportPath }) => writeReport(reportPath, inventory['detail-ready'].slice(0, 1)))

  const summary = await runDetailE2E({
    playwrightArguments: ['--grep', 'one'], startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet,
  })

  assert.equal(summary, 'Focused detail browser run: 1 tests executed. This is not full browser acceptance.')
  assert.equal(playwright.calls[0].mode, 'focused')
  assert.deepEqual(playwright.calls[0].playwrightArguments, ['--grep', 'one'])
})

test('rejects a focused detail run whose filters executed nothing', async () => {
  const harness = harnessDouble()
  const playwright = playwrightDouble(async ({ reportPath }) => writeReport(reportPath, []))

  await assert.rejects(
    runDetailE2E({ playwrightArguments: ['--grep', 'nothing'], startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet }),
    /executed no tests/,
  )
  assert.equal(harness.stopped, 1)
})

test('refuses to start before any detail browser identity is registered', async () => {
  const harness = harnessDouble()
  const playwright = playwrightDouble()

  await assert.rejects(
    runDetailE2E({ playwrightArguments: [], startHarness: harness.start, runPlaywright: playwright.run, inventory: { ready: [] }, output: quiet }),
    /no registered detail-ready browser tests/,
  )
  assert.equal(harness.started.length, 0)
  assert.equal(playwright.calls.length, 0)
})

test('fails a deterministic pass with a missing identity and still stops the harness', async () => {
  const harness = harnessDouble()
  const playwright = playwrightDouble(async ({ reportPath }) => writeReport(reportPath, inventory['detail-ready'].slice(1)))

  await assert.rejects(
    runDetailE2E({ playwrightArguments: [], startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet }),
    /missing identities:\n {2}chromium › a.spec.ts › detail-ready: one/,
  )
  assert.equal(harness.stopped, 1)
  assert.equal(await exists(dirname(playwright.calls[0].reportPath)), false)
})

test('fails when Playwright fails without a report', async () => {
  const harness = harnessDouble()
  const playwright = playwrightDouble(async () => {
    throw new Error('Executable doesn’t exist; run npx playwright install')
  })

  await assert.rejects(
    runDetailE2E({ playwrightArguments: [], startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet }),
    (error) => /produced no Playwright JSON report/.test(error.message) && /playwright install/.test(error.message),
  )
  assert.equal(harness.stopped, 1)
})

test('fails a passing report when a request reached the fixture API unexpectedly', async () => {
  const harness = harnessDouble()
  const playwright = playwrightDouble(async ({ scenario, reportPath }) => {
    await fetch(`${harness.apiOrigin}/api/v1/routes/${staticRoute.id}/evaluation`)
    await writeReport(reportPath, inventory[scenario])
  })

  await assert.rejects(
    runDetailE2E({ playwrightArguments: [], startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet }),
    new RegExp(`unexpected fixture API requests:\\n {2}GET /api/v1/routes/${staticRoute.id}/evaluation`),
  )
  assert.equal(harness.stopped, 1)
})

test('reports both a failed pass and a failed harness stop', async () => {
  const harness = harnessDouble()
  const start = harness.start
  harness.start = async (options) => {
    const started = await start(options)
    return { ...started, stop: async () => { await started.stop(); throw new Error('caddy did not stop') } }
  }
  const playwright = playwrightDouble(async ({ reportPath }) => writeReport(reportPath, inventory['detail-ready'].slice(1)))

  await assert.rejects(
    runDetailE2E({ playwrightArguments: [], startHarness: harness.start, runPlaywright: playwright.run, inventory, output: quiet }),
    (error) => /missing identities/.test(error.message) && /cleanup failed: caddy did not stop/.test(error.message),
  )
})

test('stops the harness and names the interruption when aborted', async () => {
  const harness = harnessDouble()
  const controller = new AbortController()
  const playwright = playwrightDouble(async ({ signal }) => {
    controller.abort()
    signal.throwIfAborted()
  })

  await assert.rejects(
    runDetailE2E({ playwrightArguments: [], startHarness: harness.start, runPlaywright: playwright.run, inventory, signal: controller.signal, output: quiet }),
    /detail browser run was interrupted; its managed processes were stopped/,
  )
  assert.equal(harness.started[0].signal, controller.signal)
  assert.equal(harness.stopped, 1)
})

async function writeManifest(t, origin, change = (manifest) => manifest) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-detail-manifest-test-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const manifest = {
    version: 1,
    origin,
    area: '-7.33,43.435,-7.25,43.48',
    route: {
      id: 'b6a1d1b0-0000-4000-8000-000000000001',
      name: { gl: 'Ruta da proba' },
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
  const path = join(directory, 'detail-smoke-manifest.json')
  await writeFile(path, JSON.stringify(change(manifest)))
  return path
}

// The smoke path must neither start a harness nor dispatch any owner.
const forbiddenHarness = async () => assert.fail('the smoke path started a harness')

test('runs only the real detail smoke against the origin its owner serves', async (t) => {
  const owner = await listen((request, response) => response.end('release'))
  t.after(() => owner.close())
  const manifestPath = await writeManifest(t, owner.origin)
  const playwright = playwrightDouble()

  const summary = await runDetailE2E({
    smokeManifest: manifestPath, playwrightArguments: [], startHarness: forbiddenHarness, runPlaywright: playwright.run, inventory, output: quiet,
  })

  assert.equal(summary, 'Detail smoke browser run verified: detail-smoke 1 tests.')
  assert.equal(playwright.calls.length, 1)
  const [call] = playwright.calls
  assert.equal(call.origin, owner.origin)
  assert.equal(call.scenario, 'detail-smoke')
  assert.equal(call.mode, 'full')
  assert.deepEqual(call.playwrightArguments, [])
  assert.deepEqual(call.environment, { E2E_DETAIL_SMOKE_MANIFEST: manifestPath })
})

test('rejects every invalid smoke invocation before dispatching the browser', async (t) => {
  const owner = await listen((request, response) => response.end('release'))
  t.after(() => owner.close())
  const unreachable = await listen(() => {})
  await unreachable.close()
  const cases = [
    ['a detail smoke manifest in the deterministic pass', { env: { E2E_DETAIL_SMOKE_MANIFEST: '/tmp/detail-smoke-manifest.json' } }, /only for the detail-smoke scenario/],
    ['a relative manifest path', { smokeManifest: 'detail-smoke-manifest.json' }, /must be absolute/],
    ['Playwright filters', { smokeManifest: await writeManifest(t, owner.origin), playwrightArguments: ['--grep', 'x'] }, /accepts no Playwright arguments/],
    ['a missing manifest', { smokeManifest: '/nonexistent/detail-smoke-manifest.json' }, /could not be read/],
    ['a non-loopback origin', { smokeManifest: await writeManifest(t, 'http://192.168.1.4:8080') }, /plain http loopback origin/],
    ['an unknown version', { smokeManifest: await writeManifest(t, owner.origin, (m) => ({ ...m, version: 2 })) }, /only version 1/],
    ['an origin that does not serve', { smokeManifest: await writeManifest(t, unreachable.origin) }, /does not serve/],
    ['an unregistered smoke inventory', { smokeManifest: await writeManifest(t, owner.origin), inventory: { 'detail-ready': inventory['detail-ready'] } }, /no registered detail-smoke browser tests/],
  ]
  for (const [name, options, message] of cases) {
    const playwright = playwrightDouble()
    await assert.rejects(
      runDetailE2E({ playwrightArguments: [], startHarness: forbiddenHarness, runPlaywright: playwright.run, inventory, output: quiet, ...options }),
      message, name,
    )
    assert.equal(playwright.calls.length, 0, name)
  }
})

test('serves generation and the route guard, then records any other fixture API request', async (t) => {
  const fixture = detailFixtureAPI()
  const api = await listen(fixture.handle)
  t.after(() => api.close())
  const generated = allRoutes.find((route) => route.id === staticRoute.id)

  const list = await fetch(`${api.origin}/api/v1/routes?limit=50`).then((answer) => answer.json())
  assert.ok(list.items.some((item) => item.id === generated.id))
  assert.equal((await fetch(`${api.origin}/api/v1/routes/${generated.id}/evaluation`)).status, 200)

  fixture.serve()
  const guard = await fetch(`${api.origin}/internal/route-availability?route=${generated.id}`)
  assert.equal(guard.status, 204)
  assert.equal(guard.headers.get('x-saefora-publication-token'), tokens[generated.id])
  assert.equal((await fetch(`${api.origin}/internal/route-availability?route=00000000-0000-4000-8000-000000000000`)).status, 404)
  assert.equal((await fetch(`${api.origin}/api/v1/routes/${generated.id}/evaluation`)).status, 500)
  assert.equal((await fetch(`${api.origin}/api/v1/routes?limit=50`)).status, 500)
  assert.equal((await fetch(`${api.origin}/api/v1/routes`, { method: 'POST' })).status, 500)
  assert.deepEqual(fixture.unexpected, [`GET /api/v1/routes/${generated.id}/evaluation`, 'GET /api/v1/routes', 'POST /api/v1/routes'])
})
