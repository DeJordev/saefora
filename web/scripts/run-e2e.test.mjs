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
import { runE2E, runPlaywrightScenario, verifyProxiedScenario } from './run-e2e.mjs'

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
}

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
    inventory,
    ...overrides,
  })
  return { run, stopped }
}

test('reports a verified full run with its executed counts per scenario', async (t) => {
  const { run } = await runWithFakeScenarios(t, { runPlaywright: passingPlaywright })

  assert.equal(await run, 'Full browser run verified: ready 1 tests, unavailable 1 tests.')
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
  })

  assert.equal(await run, 'Focused browser run: 1 tests executed (ready 1, unavailable 0). This is not full browser acceptance.')
})

test('fails a focused run whose filters executed no test in any scenario', async (t) => {
  const { run } = await runWithFakeScenarios(t, {
    playwrightArguments: ['--grep', 'nothing'],
    runPlaywright: async ({ reportPath }) => writeReport(reportPath, []),
  })

  await assert.rejects(run, /Focused browser run executed no tests/)
})
