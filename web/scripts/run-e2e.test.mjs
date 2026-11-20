import { execFile } from 'node:child_process'
import assert from 'node:assert/strict'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { startManagedScenario } from './e2e-harness.mjs'
import { runE2E, runGoSmokeOwner, runPlaywrightScenario, verifyGoSmokeOutput, verifyProxiedScenario } from './run-e2e.mjs'

const executeFile = promisify(execFile)
const fakeAPIProgram = new URL('./fixtures/fake-api.mjs', import.meta.url)
const webDirectory = resolve(fileURLToPath(new URL('..', import.meta.url)))

function fakeAPI(status, environment = {}) {
  return {
    command: process.execPath,
    arguments: [fakeAPIProgram.pathname],
    environment: { FAKE_API_STATUS: String(status), ...environment },
  }
}

async function startScenarioServer() {
  const server = createServer((request, response) => {
    if (request.url === '/api/v1/health/ready') {
      response.writeHead(200, { 'content-type': 'application/json' })
      response.end(JSON.stringify({ status: 'ready' }))
      return
    }
    response.writeHead(request.url === '/' || request.url === '/es/' ? 200 : 404).end()
  })
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(0, '127.0.0.1', () => {
      server.off('error', rejectListen)
      resolveListen()
    })
  })
  const address = server.address()
  assert.ok(address && typeof address !== 'string')

  return {
    origin: `http://127.0.0.1:${address.port}`,
    close: () => new Promise((resolveClose, rejectClose) => server.close((error) => (error ? rejectClose(error) : resolveClose()))),
  }
}

const inventory = {
  ready: ['chromium › a.spec.ts › ready: one'],
  unavailable: ['chromium › a.spec.ts › unavailable: two'],
  smoke: ['chromium › a.spec.ts › smoke: three'],
}

const smokeOwnerPassed = async () => 1
const detailPassed = async () => 1
const locationPassed = async () => 4
const locationSmokeOwnerPassed = async () => 4

// Writes a minimal Playwright JSON report in which every identity passed once.
async function writeReport(path, identities, result = { status: 'passed' }) {
  const specs = identities.map((identity) => {
    const [projectName, , title] = identity.split(' › ')
    const failed = result.status !== 'passed'
    return {
      title,
      file: 'a.spec.ts',
      tests: [{ projectName, expectedStatus: 'passed', status: failed ? 'unexpected' : 'expected', results: [result] }],
    }
  })
  await writeFile(path, JSON.stringify({ suites: [{ title: 'a.spec.ts', file: 'a.spec.ts', specs, suites: [] }], errors: [] }))
}

const passingPlaywright = async ({ scenario, reportPath }) => writeReport(reportPath, inventory[scenario])

async function createStaticArtifact() {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-static-artifact-'))
  await writeFile(join(directory, 'index.html'), '<h1>Static route</h1>')
  return directory
}

test('verifies both static routes and readiness through the managed origin', async (t) => {
  const scenario = await startScenarioServer()
  t.after(() => scenario.close())

  await verifyProxiedScenario({ origin: scenario.origin, expectedStatus: 200 })
})

test('reports a static route the managed origin does not serve', async (t) => {
  const server = createServer((request, response) => {
    response.writeHead(request.url === '/' ? 200 : 404).end()
  })
  await new Promise((resolveListen) => server.listen(0, '127.0.0.1', resolveListen))
  t.after(() => new Promise((resolveClose) => server.close(resolveClose)))
  const address = server.address()
  assert.ok(address && typeof address !== 'string')

  await assert.rejects(
    verifyProxiedScenario({ origin: `http://127.0.0.1:${address.port}`, expectedStatus: 200 }),
    /HTTP 404 for \/es\//,
  )
})

test('reports a readiness status that does not match the managed scenario', async (t) => {
  const scenario = await startScenarioServer()
  t.after(() => scenario.close())

  await assert.rejects(
    verifyProxiedScenario({ origin: scenario.origin, expectedStatus: 503 }),
    /returned HTTP 200; expected HTTP 503/,
  )
})

test('runs a full browser pass without retries and with a JSON report', async () => {
  const origin = 'http://127.0.0.1:41234'

  await runPlaywrightScenario({
    origin,
    scenario: 'ready',
    mode: 'full',
    reportPath: '/tmp/ready-report.json',
    output: { write: () => {} },
    execute: async (command, commandArguments, options) => {
      assert.equal(command, process.execPath)
      assert.deepEqual(commandArguments.slice(1), ['test', '--reporter=list,json', '--retries=0'])
      assert.equal(options.cwd, webDirectory)
      assert.equal(options.env.E2E_BASE_URL, origin)
      assert.equal(options.env.E2E_SCENARIO, 'ready')
      assert.equal(options.env.PLAYWRIGHT_JSON_OUTPUT_FILE, '/tmp/ready-report.json')
      return { stdout: '' }
    },
  })
})

test('lets a focused pass match no test so the other scenario can narrow it', async () => {
  const arguments_ = ['--grep', 'duration']

  await runPlaywrightScenario({
    origin: 'http://127.0.0.1:41234',
    scenario: 'unavailable',
    mode: 'focused',
    reportPath: '/tmp/unavailable-report.json',
    playwrightArguments: arguments_,
    output: { write: () => {} },
    execute: async (command, commandArguments) => {
      assert.deepEqual(
        commandArguments.slice(1),
        ['test', '--reporter=list,json', '--retries=0', '--pass-with-no-tests', ...arguments_],
      )
      return { stdout: '' }
    },
  })
})

test('shows the Playwright output of a failed pass before rethrowing', async () => {
  const written = []
  const failure = Object.assign(new Error('Command failed'), { stdout: '1 failed' })

  await assert.rejects(
    runPlaywrightScenario({
      origin: 'http://127.0.0.1:41234',
      scenario: 'ready',
      mode: 'full',
      reportPath: '/tmp/ready-report.json',
      output: { write: (text) => written.push(text) },
      execute: async () => {
        throw failure
      },
    }),
    failure,
  )
  assert.deepEqual(written, ['1 failed'])
})

test('runs Playwright separately against the ready and unavailable origins', async (t) => {
  const started = []
  const stopped = []
  const playwrightScenarios = []
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await runE2E({
    staticDirectory,
    databaseURL: 'postgres://saefora:development-only@127.0.0.1:5432/saefora?sslmode=disable',
    verifyBrowser: async () => {},
    buildAPI: async () => {},
    startScenario: async ({ name }) => {
      started.push(name)
      return {
        origin: `http://127.0.0.1:${started.length + 41000}`,
        stop: async () => stopped.push(name),
      }
    },
    verifyScenario: async () => {},
    runPlaywright: async (options) => {
      playwrightScenarios.push(options.scenario)
      await passingPlaywright(options)
    },
    dispatchSmoke: smokeOwnerPassed,
    runDetailReady: detailPassed,
    runLocation: locationPassed,
    dispatchDetailSmoke: smokeOwnerPassed,
    dispatchLocationSmoke: locationSmokeOwnerPassed,
    inventory,
  })

  assert.deepEqual(started, ['ready', 'unavailable'])
  assert.deepEqual(playwrightScenarios, ['ready', 'unavailable'])
  assert.deepEqual(stopped, ['ready', 'unavailable'])
})

test('uses the documented development database when no DATABASE_URL is exported', async (t) => {
  const started = []
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await runE2E({
    staticDirectory,
    databaseURL: undefined,
    verifyBrowser: async () => {},
    buildAPI: async () => {},
    startScenario: async ({ name, databaseURL: scenarioDatabaseURL }) => {
      started.push({ name, databaseURL: scenarioDatabaseURL })
      return { origin: 'http://127.0.0.1:41234', stop: async () => {} }
    },
    verifyScenario: async () => {},
    runPlaywright: passingPlaywright,
    dispatchSmoke: smokeOwnerPassed,
    runDetailReady: detailPassed,
    runLocation: locationPassed,
    dispatchDetailSmoke: smokeOwnerPassed,
    dispatchLocationSmoke: locationSmokeOwnerPassed,
    inventory,
  })

  assert.equal(started[0].databaseURL, 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable')
})

test('checks Chromium before building or starting an E2E scenario', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: 'postgres://saefora:development-only@127.0.0.1:5432/saefora?sslmode=disable',
      verifyBrowser: async () => {
        throw new Error('Chromium is unavailable. Run make bootstrap first.')
      },
      buildAPI: async () => assert.fail('the API must not build before Chromium is checked'),
      startScenario: async () => assert.fail('a scenario must not start before Chromium is checked'),
    }),
    /Chromium is unavailable\. Run make bootstrap first/,
  )
})

test('stops the ready scenario when its Playwright assertion fails', async (t) => {
  const stopped = []
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: 'postgres://saefora:development-only@127.0.0.1:5432/saefora?sslmode=disable',
      verifyBrowser: async () => {},
      buildAPI: async () => {},
      startScenario: async ({ name }) => ({
        origin: 'http://127.0.0.1:41234',
        stop: async () => stopped.push(name),
      }),
      verifyScenario: async () => {},
      runPlaywright: async () => {
        throw new Error('browser assertion failed')
      },
    }),
    /browser assertion failed/,
  )

  assert.deepEqual(stopped, ['ready'])
})

test('cleans up the real static proxy and API process after a Playwright failure', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const pidFile = join(staticDirectory, 'api.pid')
  let origin
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))
  await mkdir(join(staticDirectory, 'es'))
  await writeFile(join(staticDirectory, 'es/index.html'), '<h1>Spanish route</h1>')

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: 'postgres://saefora:development-only@127.0.0.1:5432/saefora?sslmode=disable',
      verifyBrowser: async () => {},
      buildAPI: async () => {},
      startScenario: async (options) =>
        startManagedScenario({
          ...options,
          api: fakeAPI(200, { FAKE_PID_FILE: pidFile }),
        }),
      runPlaywright: async ({ origin: scenarioOrigin }) => {
        origin = scenarioOrigin
        throw new Error('browser assertion failed')
      },
    }),
    /browser assertion failed/,
  )

  assert.ok(origin)
  await assert.rejects(fetch(origin))
  const pid = Number(await readFile(pidFile, 'utf8'))
  assert.throws(() => process.kill(pid, 0), { code: 'ESRCH' })
})

async function runWithFakeScenarios(t, overrides) {
  const stopped = []
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))
  const run = runE2E({
    staticDirectory,
    databaseURL: 'postgres://saefora:development-only@127.0.0.1:5432/saefora?sslmode=disable',
    verifyBrowser: async () => {},
    buildAPI: async () => {},
    startScenario: async ({ name }) => ({ origin: 'http://127.0.0.1:41234', stop: async () => stopped.push(name) }),
    verifyScenario: async () => {},
    playwrightArguments: [],
    dispatchSmoke: smokeOwnerPassed,
    runDetailReady: detailPassed,
    runLocation: locationPassed,
    dispatchDetailSmoke: smokeOwnerPassed,
    dispatchLocationSmoke: locationSmokeOwnerPassed,
    inventory,
    ...overrides,
  })
  return { run, stopped }
}

test('reports a verified full run with its executed counts per scenario', async (t) => {
  const { run } = await runWithFakeScenarios(t, { runPlaywright: passingPlaywright })

  assert.equal(
    await run,
    'Full browser run verified: ready 1 tests, unavailable 1 tests, detail-ready 1 tests, location 4 tests, smoke 1 tests, detail-smoke 1 tests, location-smoke 4 tests.',
  )
})

test('fails a full run that did not execute a required test, naming scenario and test', async (t) => {
  const { run, stopped } = await runWithFakeScenarios(t, {
    runPlaywright: async ({ scenario, reportPath }) => writeReport(reportPath, scenario === 'ready' ? [] : inventory.unavailable),
  })

  await assert.rejects(run, /Scenario ready executed no browser tests/)
  assert.deepEqual(stopped, ['ready'])
})

test('names the failed test when Playwright fails and its report explains why', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: async ({ reportPath }) => {
      await writeReport(reportPath, inventory.ready, { status: 'failed' })
      throw new Error('Command failed')
    },
  })

  await assert.rejects(run, /Scenario ready did not satisfy.*did not pass exactly once:\n  chromium › a.spec.ts › ready: one/s)
})

test('names the scenario when Playwright fails without writing a report', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: async () => {
      throw new Error('Command failed: config error')
    },
  })

  await assert.rejects(run, /Scenario ready produced no Playwright JSON report.*Command failed: config error/s)
})

test('fails when Playwright exits unsuccessfully although every test passed', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: async (options) => {
      await passingPlaywright(options)
      throw new Error('Command failed: teardown error')
    },
  })

  await assert.rejects(run, /Scenario ready: Playwright exited unsuccessfully.*teardown error/s)
})

test('labels a filtered run as focused rather than full acceptance', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    playwrightArguments: ['--grep', 'one'],
    runPlaywright: async ({ scenario, reportPath, mode }) => {
      assert.equal(mode, 'focused')
      await writeReport(reportPath, scenario === 'ready' ? inventory.ready : [])
    },
    runLocation: async () => 0,
  })

  assert.equal(
    await run,
    'Focused browser run: 2 tests executed (ready 1, unavailable 0, detail-ready 1, location 0). This is not full browser acceptance.',
  )
})

test('fails a focused run whose filters executed no test in any scenario', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    playwrightArguments: ['--grep', 'nothing'],
    runPlaywright: async ({ reportPath }) => writeReport(reportPath, []),
    runDetailReady: async () => 0,
    runLocation: async ({ playwrightArguments }) => {
      assert.deepEqual(playwrightArguments, ['--grep', 'nothing'])
      return 0
    },
  })

  await assert.rejects(run, /Focused browser run executed no tests/)
})

test('runs the detail pass and then each Go smoke owner exactly once after both scenarios of a full run', async (t) => {
  const events = []
  const databaseURL = 'postgres://saefora:development-only@127.0.0.1:5432/saefora?sslmode=disable'
  const runPlaywright = async (options) => {
    events.push(options.scenario)
    await passingPlaywright(options)
  }
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright,
    runDetailReady: async (options) => {
      events.push(`detail-ready ${JSON.stringify(options.playwrightArguments)}`)
      assert.ok(options.reports.startsWith(tmpdir()))
      assert.equal(options.runPlaywright, runPlaywright)
      return 144
    },
    runLocation: async (options) => {
      events.push(`location ${JSON.stringify(options.playwrightArguments)}`)
      assert.ok(options.reports.startsWith(tmpdir()))
      assert.equal(options.runPlaywright, runPlaywright)
      assert.equal(Object.hasOwn(options, 'inventory'), false, 'the location pass verifies its own inventory')
      return 4
    },
    dispatchSmoke: async (options) => {
      events.push(`smoke owner ${options.databaseURL}`)
      return 2
    },
    dispatchDetailSmoke: async (options) => {
      events.push(`detail smoke owner ${options.databaseURL}`)
      return 2
    },
    dispatchLocationSmoke: async (options) => {
      events.push(`location smoke owner ${options.databaseURL}`)
      return 4
    },
  })

  assert.equal(
    await run,
    'Full browser run verified: ready 1 tests, unavailable 1 tests, detail-ready 144 tests, location 4 tests, smoke 2 tests, detail-smoke 2 tests, location-smoke 4 tests.',
  )
  assert.deepEqual(events, [
    'ready',
    'unavailable',
    'detail-ready []',
    'location []',
    `smoke owner ${databaseURL}`,
    `detail smoke owner ${databaseURL}`,
    `location smoke owner ${databaseURL}`,
  ])
})

test('fails a full run whose detail pass fails before any Go smoke owner runs', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: passingPlaywright,
    runDetailReady: async () => {
      throw new Error('Scenario detail-ready did not satisfy its inventory')
    },
    dispatchSmoke: async () => assert.fail('a failed detail pass must not dispatch a smoke owner'),
    dispatchDetailSmoke: async () => assert.fail('a failed detail pass must not dispatch a smoke owner'),
    dispatchLocationSmoke: async () => assert.fail('a failed detail pass must not dispatch a smoke owner'),
  })

  await assert.rejects(run, /Scenario detail-ready did not satisfy/)
})

test('fails a full run whose location pass fails before any Go smoke owner runs', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: passingPlaywright,
    runLocation: async () => {
      throw new Error('Scenario location did not satisfy its inventory')
    },
    dispatchSmoke: async () => assert.fail('a failed location pass must not dispatch a smoke owner'),
    dispatchDetailSmoke: async () => assert.fail('a failed location pass must not dispatch a smoke owner'),
    dispatchLocationSmoke: async () => assert.fail('a failed location pass must not dispatch a smoke owner'),
  })

  await assert.rejects(run, /Scenario location did not satisfy/)
})

test('serves the location pass from the checked static artifact with the run signal', async (t) => {
  const controller = new AbortController()
  const received = []
  const { run } = await runWithFakeScenarios(t, {
    signal: controller.signal,
    runPlaywright: passingPlaywright,
    runLocation: async ({ staticDirectory, signal }) => {
      received.push({ staticDirectory, signal })
      return 4
    },
  })

  await run
  assert.equal(received.length, 1)
  assert.ok(received[0].staticDirectory.startsWith(tmpdir()))
  assert.equal(received[0].signal, controller.signal)
})

test('reports an interruption during the location pass without dispatching an owner', async (t) => {
  const controller = new AbortController()
  const { run } = await runWithFakeScenarios(t, {
    signal: controller.signal,
    runPlaywright: passingPlaywright,
    runLocation: async ({ signal }) => {
      controller.abort()
      signal.throwIfAborted()
    },
    dispatchSmoke: async () => assert.fail('no smoke owner may run after the location pass aborted'),
    dispatchDetailSmoke: async () => assert.fail('no smoke owner may run after the location pass aborted'),
    dispatchLocationSmoke: async () => assert.fail('no smoke owner may run after the location pass aborted'),
  })

  await assert.rejects(run, /interrupted/i)
})

test('accepts a focused run whose filters execute only location tests', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    playwrightArguments: ['--grep', 'es:'],
    runPlaywright: async ({ reportPath }) => writeReport(reportPath, []),
    runDetailReady: async () => 0,
    runLocation: async ({ playwrightArguments }) => {
      assert.deepEqual(playwrightArguments, ['--grep', 'es:'])
      return 2
    },
  })

  assert.equal(
    await run,
    'Focused browser run: 2 tests executed (ready 0, unavailable 0, detail-ready 0, location 2). This is not full browser acceptance.',
  )
})

test('fails a full run whose Go detail smoke owner fails', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: passingPlaywright,
    dispatchDetailSmoke: async () => {
      throw new Error('TestRouteExperienceDetailBrowserSmoke failed')
    },
    dispatchLocationSmoke: async () => assert.fail('a failed detail smoke owner must not dispatch the location smoke owner'),
  })

  await assert.rejects(run, /TestRouteExperienceDetailBrowserSmoke failed/)
})

test('passes focused filters to the detail pass and counts its tests', async (t) => {
  const detailArguments = []
  const { run } = await runWithFakeScenarios(t, {
    playwrightArguments: ['tests/e2e/route-detail.spec.ts'],
    runPlaywright: async ({ reportPath }) => writeReport(reportPath, []),
    runDetailReady: async ({ playwrightArguments }) => {
      detailArguments.push(playwrightArguments)
      return 8
    },
    runLocation: async () => 0,
    dispatchSmoke: async () => assert.fail('a focused run must not dispatch the smoke owner'),
    dispatchDetailSmoke: async () => assert.fail('a focused run must not dispatch the detail smoke owner'),
  })

  assert.equal(
    await run,
    'Focused browser run: 8 tests executed (ready 0, unavailable 0, detail-ready 8, location 0). This is not full browser acceptance.',
  )
  assert.deepEqual(detailArguments, [['tests/e2e/route-detail.spec.ts']])
})

test('reports an interruption during the detail pass without dispatching an owner', async (t) => {
  const controller = new AbortController()
  const { run } = await runWithFakeScenarios(t, {
    signal: controller.signal,
    runPlaywright: passingPlaywright,
    runDetailReady: async ({ signal }) => {
      controller.abort()
      signal.throwIfAborted()
    },
    dispatchSmoke: async () => assert.fail('no smoke owner may run after the detail pass aborted'),
  })

  await assert.rejects(run, /interrupted/i)
})

test('fails a full run whose Go smoke owner fails', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: passingPlaywright,
    dispatchSmoke: async () => {
      throw new Error('TestRouteExperienceCatalogueBrowserSmoke failed')
    },
  })

  await assert.rejects(run, /TestRouteExperienceCatalogueBrowserSmoke failed/)
})

test('fails a full run whose Go location smoke owner fails', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    runPlaywright: passingPlaywright,
    dispatchLocationSmoke: async () => {
      throw new Error('Location owner exited unsuccessfully (1)')
    },
  })

  await assert.rejects(run, /Location owner exited unsuccessfully/)
})

test('passes the run signal to the location smoke owner and reports its interruption', async (t) => {
  const controller = new AbortController()
  const received = []
  const { run } = await runWithFakeScenarios(t, {
    signal: controller.signal,
    runPlaywright: passingPlaywright,
    dispatchLocationSmoke: async ({ signal }) => {
      received.push(signal)
      controller.abort()
      throw new Error('Location owner interrupted; it exited after its own cleanup, inspect its diagnostics.')
    },
  })

  await assert.rejects(run, /^Error: The browser run was interrupted\. Location owner interrupted/)
  assert.deepEqual(received, [controller.signal])
})

test('does not dispatch the Go smoke owner in a focused run', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    playwrightArguments: ['--grep', 'one'],
    runPlaywright: async ({ scenario, reportPath }) => writeReport(reportPath, scenario === 'ready' ? inventory.ready : []),
    dispatchSmoke: async () => assert.fail('a focused run must not dispatch the smoke owner'),
    dispatchDetailSmoke: async () => assert.fail('a focused run must not dispatch the detail smoke owner'),
    dispatchLocationSmoke: async () => assert.fail('a focused run must not dispatch the location smoke owner'),
  })

  assert.match(await run, /^Focused browser run/)
})

test('runs only the smoke scenario with its manifest and never dispatches Go', async (t) => {
  const started = []
  const environments = []
  const { run } = await runWithFakeScenarios(t, {
    smokeManifest: '/tmp/owned-manifest.json',
    startScenario: async ({ name }) => {
      started.push(name)
      return { origin: 'http://127.0.0.1:41234', stop: async () => {} }
    },
    runPlaywright: async (options) => {
      environments.push(options.environment)
      assert.equal(options.mode, 'full')
      await passingPlaywright(options)
    },
    dispatchSmoke: async () => assert.fail('the smoke path must not dispatch Go again'),
    runDetailReady: async () => assert.fail('the smoke path must not run the detail pass'),
    runLocation: async () => assert.fail('the smoke path must not run the location pass'),
    dispatchDetailSmoke: async () => assert.fail('the smoke path must not dispatch Go again'),
    dispatchLocationSmoke: async () => assert.fail('the smoke path must not dispatch Go again'),
  })

  assert.equal(await run, 'Smoke browser run verified: smoke 1 tests.')
  assert.deepEqual(started, ['smoke'])
  assert.deepEqual(environments, [{ E2E_SMOKE_MANIFEST: '/tmp/owned-manifest.json' }])
})

test('rejects a smoke run with a relative manifest or Playwright filters', async (t) => {
  const relative = await runWithFakeScenarios(t, { smokeManifest: 'manifest.json' })
  await assert.rejects(relative.run, /absolute/)
  const filtered = await runWithFakeScenarios(t, { smokeManifest: '/tmp/m.json', playwrightArguments: ['--grep', 'x'] })
  await assert.rejects(filtered.run, /accepts no Playwright arguments/)
})

test('stops the managed scenario and reports an interruption', async (t) => {
  const stopped = []
  const controller = new AbortController()
  const { run } = await runWithFakeScenarios(t, {
    signal: controller.signal,
    startScenario: async ({ name }) => ({ origin: 'http://127.0.0.1:41234', stop: async () => stopped.push(name) }),
    runPlaywright: async ({ signal }) => {
      controller.abort()
      signal.throwIfAborted()
    },
  })

  await assert.rejects(run, /interrupted/i)
  assert.deepEqual(stopped, ['ready'])
})

test('reads the verified smoke count from the Go owner output', () => {
  const passed = [
    '=== RUN   TestRouteExperienceCatalogueBrowserSmoke',
    '    route_experience_catalogue_browser_fixture_test.go:1: Smoke browser run verified: smoke 2 tests.',
    '--- PASS: TestRouteExperienceCatalogueBrowserSmoke (30.1s)',
    'ok  \tgithub.com/DeJordev/saefora/tests/integration\t31.0s',
  ].join('\n')

  assert.equal(verifyGoSmokeOutput(passed), 2)
  assert.throws(() => verifyGoSmokeOutput('ok  \tgithub.com/DeJordev/saefora/tests/integration\t0.1s [no tests to run]'), /did not run/)
  assert.throws(
    () => verifyGoSmokeOutput('--- PASS: TestRouteExperienceCatalogueBrowserSmoke (1s)'),
    /did not report a verified browser smoke/,
  )
  assert.throws(() => verifyGoSmokeOutput(`${passed}\n${passed}`), /exactly once/)
})

test('runs the single named Go smoke test against the development database', async () => {
  const written = []
  const output = [
    '    x_test.go:1: Smoke browser run verified: smoke 2 tests.',
    '--- PASS: TestRouteExperienceCatalogueBrowserSmoke (1s)',
  ].join('\n')

  const executed = await runGoSmokeOwner({
    databaseURL: 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable',
    output: { write: (text) => written.push(text) },
    execute: async (command, commandArguments, options) => {
      assert.equal(command, 'go')
      assert.deepEqual(commandArguments, [
        'test', '-v', '-count=1', '-tags=integration', '-timeout', '10m',
        '-run', '^TestRouteExperienceCatalogueBrowserSmoke$', './tests/integration/',
      ])
      assert.equal(options.env.DATABASE_URL, 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable')
      return { stdout: output }
    },
  })

  assert.equal(executed, 2)
  assert.deepEqual(written, [output])
})

test('reads the verified detail smoke count only from the detail owner output', () => {
  const passed = [
    '=== RUN   TestRouteExperienceDetailBrowserSmoke',
    '    route_experience_catalogue_browser_fixture_test.go:211: run-detail-e2e.mjs browser smoke output:',
    '        Detail smoke browser run verified: detail-smoke 2 tests.',
    '--- PASS: TestRouteExperienceDetailBrowserSmoke (20.1s)',
  ].join('\n')

  assert.equal(verifyGoSmokeOutput(passed, 'detail-smoke'), 2)
  assert.throws(() => verifyGoSmokeOutput(passed), /TestRouteExperienceCatalogueBrowserSmoke did not run/)
  assert.throws(
    () => verifyGoSmokeOutput(passed.replace('Detail smoke browser run verified: detail-smoke', 'Smoke browser run verified: smoke'), 'detail-smoke'),
    /TestRouteExperienceDetailBrowserSmoke did not report a verified browser smoke/,
  )
})

test('accepts only one anchored location owner pass with one verified four-case browser run', () => {
  const passed = [
    '=== RUN   TestLocationExperienceBrowserSmoke',
    '    location_browser_owner_test.go:383: location smoke browser output:',
    '        Location smoke browser run verified: location-smoke 4 tests.',
    '--- PASS: TestLocationExperienceBrowserSmoke (61.2s)',
  ].join('\n')

  assert.equal(verifyGoSmokeOutput(passed, 'location-smoke'), 4)
  assert.throws(() => verifyGoSmokeOutput(passed, 'detail-smoke'), /TestRouteExperienceDetailBrowserSmoke did not run/)
  assert.throws(
    () => verifyGoSmokeOutput(passed.replace('PASS: TestLocationExperienceBrowserSmoke ', 'PASS: TestLocationExperienceBrowserSmokeExtra '), 'location-smoke'),
    /TestLocationExperienceBrowserSmoke did not run and pass/,
  )
  assert.throws(
    () => verifyGoSmokeOutput('--- PASS: TestLocationExperienceBrowserSmoke (1s)', 'location-smoke'),
    /TestLocationExperienceBrowserSmoke did not report a verified browser smoke/,
  )
  assert.throws(() => verifyGoSmokeOutput(`${passed}\n${passed}`, 'location-smoke'), /exactly once/)
  assert.throws(
    () => verifyGoSmokeOutput(passed.replace('location-smoke 4 tests', 'location-smoke 3 tests'), 'location-smoke'),
    /TestLocationExperienceBrowserSmoke verified 3 browser tests; its inventory requires 4/,
  )
  assert.throws(
    () => verifyGoSmokeOutput(passed.replace('--- PASS: TestLocationExperienceBrowserSmoke', '--- FAIL: TestLocationExperienceBrowserSmoke'), 'location-smoke'),
    /did not run and pass/,
  )
})

test('requires the location smoke summary on its own line', () => {
  const summary = 'Location smoke browser run verified: location-smoke 4 tests.'
  const pass = '--- PASS: TestLocationExperienceBrowserSmoke (1s)'

  for (const diagnostic of [`    expected ${summary}`, `    ${summary} (expected)`]) {
    assert.throws(
      () => verifyGoSmokeOutput(`${diagnostic}\n${pass}`, 'location-smoke'),
      /TestLocationExperienceBrowserSmoke did not report a verified browser smoke/,
    )
  }
})

test('runs the location smoke owner directly from the repository with the run database and signal', async () => {
  const controller = new AbortController()
  const output = [
    '        Location smoke browser run verified: location-smoke 4 tests.',
    '--- PASS: TestLocationExperienceBrowserSmoke (1s)',
  ].join('\n')
  const calls = []

  const executed = await runGoSmokeOwner({
    pass: 'location-smoke',
    databaseURL: 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable',
    signal: controller.signal,
    output: { write: () => {} },
    executeLocation: async ({ repository, env, signal }) => {
      calls.push({ repository, databaseURL: env.DATABASE_URL, signal })
      return { stdout: output }
    },
  })

  assert.equal(executed, 4)
  assert.deepEqual(calls, [{
    repository: resolve(webDirectory, '..'),
    databaseURL: 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable',
    signal: controller.signal,
  }])
})

test('rejects a location owner that exits cleanly without verifying its browser run', async () => {
  await assert.rejects(
    runGoSmokeOwner({
      pass: 'location-smoke',
      databaseURL: 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable',
      output: { write: () => {} },
      executeLocation: async () => ({ stdout: 'ok  \tgithub.com/DeJordev/saefora/internal/platform/app\t0.1s [no tests to run]' }),
    }),
    /TestLocationExperienceBrowserSmoke did not run and pass/,
  )
})

test('runs the single named Go detail smoke test', async () => {
  const output = [
    'Detail smoke browser run verified: detail-smoke 2 tests.',
    '--- PASS: TestRouteExperienceDetailBrowserSmoke (1s)',
  ].join('\n')

  const executed = await runGoSmokeOwner({
    pass: 'detail-smoke',
    databaseURL: 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable',
    output: { write: () => {} },
    executeDetail: async ({ cwd, env }) => {
      assert.ok(cwd.endsWith('tests/integration'))
      assert.equal(env.DATABASE_URL, 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable')
      return { stdout: output }
    },
  })

  assert.equal(executed, 2)
})
