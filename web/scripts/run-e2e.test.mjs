import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { runE2E, runPlaywrightScenario, verifyProxiedScenario } from './run-e2e.mjs'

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

test('verifies both static routes and readiness through the managed origin', async (t) => {
  const scenario = await startScenarioServer()
  t.after(() => scenario.close())

  await verifyProxiedScenario({ origin: scenario.origin, expectedStatus: 200 })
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
      assert.equal(options.cwd, process.cwd())
      assert.equal(options.env.E2E_BASE_URL, origin)
      assert.equal(options.env.E2E_SCENARIO, 'ready')
    },
  })
})

test('runs Playwright separately against the ready and unavailable origins', async () => {
  const started = []
  const stopped = []
  const playwrightScenarios = []

  await runE2E({
    staticDirectory: process.cwd(),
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

test('checks Chromium before building or starting an E2E scenario', async () => {
  await assert.rejects(
    runE2E({
      staticDirectory: process.cwd(),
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

test('stops the ready scenario when its Playwright assertion fails', async () => {
  const stopped = []

  await assert.rejects(
    runE2E({
      staticDirectory: process.cwd(),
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

test('requires the documented prepared database before building an API process', async () => {
  await assert.rejects(
    runE2E({
      staticDirectory: process.cwd(),
      databaseURL: '',
      buildAPI: async () => assert.fail('the API must not build without the database prerequisite'),
    }),
    /DATABASE_URL is required\. Run make dev-db && make migrate/,
  )
})
