import { execFile } from 'node:child_process'
import { access, mkdtemp, rm } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { chromium } from '@playwright/test'

import { startManagedScenario } from './e2e-harness.mjs'

const executeFile = promisify(execFile)
const scriptDirectory = dirname(fileURLToPath(import.meta.url))
const repositoryDirectory = resolve(scriptDirectory, '../..')
const defaultStaticDirectory = resolve(repositoryDirectory, 'web/.output/public')
const playwrightCLI = resolve(repositoryDirectory, 'web/node_modules/@playwright/test/cli.js')
const defaultDevelopmentDatabaseURL = 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
const readinessTimeoutMs = 10_000
const loopbackDatabaseHosts = new Set(['127.0.0.1', '::1', '[::1]', 'localhost'])

function validateDevelopmentDatabaseURL(databaseURL) {
  let target
  try {
    target = new URL(databaseURL)
  } catch {
    throw new Error('DATABASE_URL must be a valid PostgreSQL URL for the prepared development database.')
  }
  if (target.protocol !== 'postgres:' && target.protocol !== 'postgresql:') {
    throw new Error('DATABASE_URL must be a valid PostgreSQL URL for the prepared development database.')
  }
  if (!loopbackDatabaseHosts.has(target.hostname)) {
    throw new Error('DATABASE_URL must use a loopback host for the prepared development database.')
  }
}

async function reserveUnavailableDatabaseURL() {
  const listener = createServer()
  await new Promise((resolveListen, rejectListen) => {
    listener.once('error', rejectListen)
    listener.listen(0, '127.0.0.1', () => {
      listener.off('error', rejectListen)
      resolveListen()
    })
  })
  const address = listener.address()
  if (!address || typeof address === 'string') {
    listener.close()
    throw new Error('Could not reserve a loopback port for the unavailable database scenario.')
  }
  await new Promise((resolveClose, rejectClose) => listener.close((error) => (error ? rejectClose(error) : resolveClose())))
  return `postgres://saefora:unavailable@127.0.0.1:${address.port}/saefora?sslmode=disable`
}

async function buildAPI(outputPath) {
  await executeFile('go', ['build', '-o', outputPath, './cmd/api'], {
    cwd: repositoryDirectory,
  })
}

async function verifyChromium() {
  try {
    await access(chromium.executablePath())
  } catch {
    throw new Error('Chromium is unavailable. Run make bootstrap first.')
  }
}

/** Verifies the static routes and readiness response exposed by one scenario origin. */
export async function verifyProxiedScenario({ origin, expectedStatus }) {
  for (const route of ['/', '/es/']) {
    const response = await fetch(`${origin}${route}`, {
      signal: AbortSignal.timeout(readinessTimeoutMs),
    })
    if (!response.ok) {
      throw new Error(`Static/proxy origin returned HTTP ${response.status} for ${route}; expected a successful static response.`)
    }
  }

  const response = await fetch(`${origin}/api/v1/health/ready`, {
    signal: AbortSignal.timeout(readinessTimeoutMs),
  })
  if (response.status !== expectedStatus) {
    throw new Error(`Static/proxy origin returned HTTP ${response.status}; expected HTTP ${expectedStatus}.`)
  }
}

/** Runs the browser assertions against one already-managed same-origin scenario. */
export async function runPlaywrightScenario({ origin, scenario, playwrightArguments = [], execute = executeFile }) {
  await execute(process.execPath, [playwrightCLI, 'test', ...playwrightArguments], {
    cwd: resolve(repositoryDirectory, 'web'),
    env: { ...process.env, E2E_BASE_URL: origin, E2E_SCENARIO: scenario },
  })
}

async function runScenario({ name, databaseURL, expectedStatus, staticDirectory, api, startScenario, verifyScenario }) {
  const scenario = await startScenario({
    name,
    staticDirectory,
    databaseURL,
    expectedStatus,
    api,
    readinessTimeoutMs,
  })
  try {
    await verifyScenario({ origin: scenario.origin, expectedStatus })
  } finally {
    await scenario.stop()
  }
}

async function preflightE2E({ staticDirectory, databaseURL, verifyBrowser }) {
  const resolvedStaticDirectory = resolve(staticDirectory)
  const staticIndexPath = resolve(resolvedStaticDirectory, 'index.html')
  try {
    await access(staticIndexPath)
  } catch {
    throw new Error(`Static output is missing: ${staticIndexPath}. Run npm run build first.`)
  }
  if (!databaseURL?.trim()) {
    throw new Error('DATABASE_URL is required. Run make dev-db && make migrate, then set DATABASE_URL before test:e2e.')
  }
  validateDevelopmentDatabaseURL(databaseURL)
  await verifyBrowser()
  return resolvedStaticDirectory
}

/**
 * Runs the managed ready and unavailable API scenarios against the static
 * artifact, including browser assertions for each managed scenario.
 */
export async function runE2E({
  staticDirectory = defaultStaticDirectory,
  databaseURL = process.env.DATABASE_URL ?? defaultDevelopmentDatabaseURL,
  buildAPI: build = buildAPI,
  startScenario = startManagedScenario,
  verifyScenario = verifyProxiedScenario,
  runPlaywright = runPlaywrightScenario,
  verifyBrowser = verifyChromium,
  playwrightArguments = process.argv.slice(2),
} = {}) {
  const resolvedStaticDirectory = await preflightE2E({ staticDirectory, databaseURL, verifyBrowser })
  const temporaryDirectory = await mkdtemp(resolve(tmpdir(), 'saefora-e2e-api-'))
  const api = {
    command: resolve(temporaryDirectory, 'saefora-api'),
    arguments: [],
    environment: {},
  }
  try {
    await build(api.command)
    const scenarios = [
      { name: 'ready', databaseURL, expectedStatus: 200 },
      { name: 'unavailable', databaseURL: await reserveUnavailableDatabaseURL(), expectedStatus: 503 },
    ]
    for (const scenario of scenarios) {
      await runScenario({
        ...scenario,
        staticDirectory: resolvedStaticDirectory,
        api,
        startScenario,
        verifyScenario: async ({ origin, expectedStatus }) => {
          await verifyScenario({ origin, expectedStatus })
          await runPlaywright({ origin, scenario: scenario.name, playwrightArguments })
        },
      })
    }
  } finally {
    await rm(temporaryDirectory, { recursive: true, force: true })
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  runE2E().catch((error) => {
    console.error(error instanceof Error ? error.message : error)
    process.exitCode = 1
  })
}
