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

test('runs the browser suite against the managed ready origin', async () => {
  const origin = 'http://127.0.0.1:41234'
  const arguments_ = ['--grep', 'ready']

  await runPlaywrightScenario({
    origin,
    scenario: 'ready',
    playwrightArguments: arguments_,
    execute: async (command, commandArguments, options) => {
      assert.equal(command, process.execPath)
      assert.deepEqual(commandArguments.slice(1), ['test', ...arguments_])
      assert.equal(options.cwd, webDirectory)
      assert.equal(options.env.E2E_BASE_URL, origin)
      assert.equal(options.env.E2E_SCENARIO, 'ready')
    },
  })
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
    buildAPI: async () => {},
    startScenario: async ({ name }) => {
      started.push(name)
      return {
        origin: `http://127.0.0.1:${started.length + 41000}`,
        stop: async () => stopped.push(name),
      }
    },
    verifyScenario: async () => {},
    runPlaywright: async ({ scenario }) => playwrightScenarios.push(scenario),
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
    runPlaywright: async () => {},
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

test('fails before building or starting a process when static output is absent', async (t) => {
  const missingDirectory = await mkdtemp(join(tmpdir(), 'saefora-missing-static-'))
  await rm(missingDirectory, { recursive: true })
  t.after(() => rm(missingDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory: missingDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      buildAPI: async () => assert.fail('the API must not build before static output is checked'),
    }),
    new RegExp(`Static output is missing: ${missingDirectory}`),
  )
})

test('fails before building or starting a process when the static index is absent', async (t) => {
  const incompleteDirectory = await mkdtemp(join(tmpdir(), 'saefora-incomplete-static-'))
  t.after(() => rm(incompleteDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory: incompleteDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      buildAPI: async () => assert.fail('the API must not build before the static index is checked'),
    }),
    new RegExp(`Static output is missing: ${join(incompleteDirectory, 'index.html')}`),
  )
})

test('requires the documented prepared database before building an API process', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: '',
      buildAPI: async () => assert.fail('the API must not build without the database prerequisite'),
    }),
    /DATABASE_URL is required\. Run make dev-db && make migrate/,
  )
})

test('rejects an unrecognized scenario instead of skipping every browser assertion', async () => {
  const playwrightCLI = new URL('../node_modules/@playwright/test/cli.js', import.meta.url).pathname

  await assert.rejects(
    executeFile(process.execPath, [playwrightCLI, 'test'], {
      cwd: webDirectory,
      env: { ...process.env, E2E_SCENARIO: 'redy', E2E_BASE_URL: 'http://127.0.0.1:41234' },
    }),
    (error) => {
      assert.match(error.stderr, /E2E_SCENARIO must be one of: ready, unavailable/)
      return true
    },
  )
})

test('rejects a browser run that was given no managed origin', async () => {
  const playwrightCLI = new URL('../node_modules/@playwright/test/cli.js', import.meta.url).pathname
  const { E2E_BASE_URL: _unset, ...environmentWithoutOrigin } = process.env

  await assert.rejects(
    executeFile(process.execPath, [playwrightCLI, 'test'], {
      cwd: webDirectory,
      env: { ...environmentWithoutOrigin, E2E_SCENARIO: 'ready' },
    }),
    (error) => {
      assert.match(error.stderr, /E2E_BASE_URL must name the managed loopback origin/)
      return true
    },
  )
})
