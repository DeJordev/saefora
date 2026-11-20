import { execFile } from 'node:child_process'
import { access, mkdtemp, rm } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { chromium } from '@playwright/test'

import { readExecutionReport, requiredInventory, verifyFocusedRun, verifyScenarioReport } from './e2e-execution.mjs'
import { startManagedScenario } from './e2e-harness.mjs'
import { executeDetailSmokeOwner } from './detail-smoke-owner.mjs'
import { executeLocationSmokeOwner } from './location-smoke-owner.mjs'
import { runDetailReadyPass } from './run-detail-e2e.mjs'
// run-location-e2e.mjs imports this module too; like the detail runner, the
// cycle is safe because neither uses the other's bindings while loading.
import { runLocationPass } from './run-location-e2e.mjs'
import { locationSmokeInventory, locationSmokeScenario } from '../tests/support/location-smoke-inventory.mjs'

const executeFile = promisify(execFile)
const scriptDirectory = dirname(fileURLToPath(import.meta.url))
const repositoryDirectory = resolve(scriptDirectory, '../..')
const defaultStaticDirectory = resolve(repositoryDirectory, 'web/.output/public')
const playwrightCLI = resolve(repositoryDirectory, 'web/node_modules/@playwright/test/cli.js')
const defaultDevelopmentDatabaseURL = 'postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable'
const readinessTimeoutMs = 10_000
// The Go integration test owning each real browser smoke pass, the line its
// smoke-only runner prints once the pass is verified and, where the owner
// cannot vary it, the exact count that line must report.
const smokeOwners = {
  smoke: {
    testName: 'TestRouteExperienceCatalogueBrowserSmoke',
    verifiedPattern: /Smoke browser run verified: smoke (\d+) tests\./g,
  },
  'detail-smoke': {
    testName: 'TestRouteExperienceDetailBrowserSmoke',
    verifiedPattern: /Detail smoke browser run verified: detail-smoke (\d+) tests\./g,
  },
  [locationSmokeScenario]: {
    testName: 'TestLocationExperienceBrowserSmoke',
    verifiedPattern: /^[ \t]*Location smoke browser run verified: location-smoke (\d+) tests\.\r?$/gm,
    requiredTests: locationSmokeInventory[locationSmokeScenario].length,
  },
}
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

/**
 * Runs the browser assertions against one already-managed same-origin
 * scenario, writing the JSON report that proves what executed. Retries are
 * disabled so a flaky first failure cannot pass. A focused pass may match no
 * test because its filters can belong to the other scenario.
 */
export async function runPlaywrightScenario({
  origin,
  scenario,
  mode,
  reportPath,
  playwrightArguments = [],
  environment = {},
  signal,
  execute = executeFile,
  output = process.stdout,
}) {
  const runArguments = ['--reporter=list,json', '--retries=0', ...(mode === 'focused' ? ['--pass-with-no-tests'] : [])]
  try {
    const { stdout } = await execute(process.execPath, [playwrightCLI, 'test', ...runArguments, ...playwrightArguments], {
      cwd: resolve(repositoryDirectory, 'web'),
      env: { ...process.env, ...environment, E2E_BASE_URL: origin, E2E_SCENARIO: scenario, PLAYWRIGHT_JSON_OUTPUT_FILE: reportPath },
      signal,
    })
    output.write(stdout)
  } catch (error) {
    output.write(error.stdout ?? '')
    throw error
  }
}

/**
 * Runs one scenario's browser pass and returns how many tests its report
 * proves executed. The report is authoritative for test outcomes; a
 * Playwright failure the report does not explain still fails the scenario.
 */
export async function runVerifiedPlaywright({ runPlaywright, scenario, mode, reportPath, inventory, ...options }) {
  let browserFailure
  try {
    await runPlaywright({ ...options, scenario, mode, reportPath })
  } catch (error) {
    browserFailure = error
  }
  let report
  try {
    report = await readExecutionReport({ scenario, path: reportPath })
  } catch (error) {
    throw browserFailure ? new Error(`${error.message}\n${browserFailure.message}`, { cause: browserFailure }) : error
  }
  const { executed } = verifyScenarioReport({ scenario, report, mode, inventory })
  if (browserFailure) {
    throw new Error(`Scenario ${scenario}: Playwright exited unsuccessfully although its report shows no failed test.\n${browserFailure.message}`, { cause: browserFailure })
  }
  return executed
}

/**
 * Reads how many tests the Go owner of the `pass` smoke verified in its
 * browser run. A missing, skipped or repeated owner test, or a verified count
 * other than the one the pass requires, is never accepted as a smoke.
 */
export function verifyGoSmokeOutput(stdout, pass = 'smoke') {
  const { testName, verifiedPattern, requiredTests } = smokeOwners[pass]
  const passes = stdout.split('\n').filter((line) => line.startsWith(`--- PASS: ${testName} `))
  if (passes.length === 0) {
    throw new Error(`${testName} did not run and pass; the real browser smoke is unproven.`)
  }
  const verified = [...stdout.matchAll(verifiedPattern)]
  if (verified.length === 0) {
    throw new Error(`${testName} did not report a verified browser smoke.`)
  }
  if (passes.length !== 1 || verified.length !== 1) {
    throw new Error(`${testName} must run its browser smoke exactly once.`)
  }
  const executed = Number(verified[0][1])
  if (requiredTests !== undefined && executed !== requiredTests) {
    throw new Error(`${testName} verified ${executed} browser tests; its inventory requires ${requiredTests}.`)
  }
  return executed
}

/**
 * Runs the Go test that owns the data of the `pass` smoke; it prepares them,
 * runs its runner's smoke-only path while they stay prepared, and cleans them
 * up. The detail and location owners run as compiled test binaries that
 * resolve only after their own cleanup.
 */
export async function runGoSmokeOwner({
  pass = 'smoke',
  databaseURL,
  signal,
  execute = executeFile,
  executeDetail = executeDetailSmokeOwner,
  executeLocation = executeLocationSmokeOwner,
  output = process.stdout,
}) {
  if (pass === locationSmokeScenario) {
    const { stdout } = await executeLocation({ execute, repository: repositoryDirectory, env: { ...process.env, DATABASE_URL: databaseURL }, signal, output })
    return verifyGoSmokeOutput(stdout, pass)
  }
  if (pass === 'detail-smoke') {
    const { stdout } = await executeDetail({ execute, cwd: resolve(repositoryDirectory, 'tests/integration'), env: { ...process.env, DATABASE_URL: databaseURL }, signal, output })
    return verifyGoSmokeOutput(stdout, pass)
  }
  const { testName } = smokeOwners[pass]
  const goArguments = ['test', '-v', '-count=1', '-tags=integration', '-timeout', '10m', '-run', `^${testName}$`, './tests/integration/']
  try {
    const { stdout } = await execute('go', goArguments, {
      cwd: repositoryDirectory,
      env: { ...process.env, DATABASE_URL: databaseURL },
      maxBuffer: 16 * 1024 * 1024,
      signal,
    })
    output.write(stdout)
    return verifyGoSmokeOutput(stdout, pass)
  } catch (error) {
    output.write(error.stdout ?? '')
    throw error
  }
}

function summarizeRun(mode, executedByScenario) {
  const counts = Object.entries(executedByScenario)
  if (mode === 'smoke') {
    return `Smoke browser run verified: smoke ${executedByScenario.smoke} tests.`
  }
  if (mode === 'full') {
    return `Full browser run verified: ${counts.map(([name, executed]) => `${name} ${executed} tests`).join(', ')}.`
  }
  const total = verifyFocusedRun(executedByScenario)
  const details = counts.map(([name, executed]) => `${name} ${executed}`).join(', ')
  return `Focused browser run: ${total} tests executed (${details}). This is not full browser acceptance.`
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

function validateSmokeRun(smokeManifest, playwrightArguments) {
  if (!smokeManifest.startsWith('/')) {
    throw new Error('The smoke manifest path must be absolute.')
  }
  if (playwrightArguments.length > 0) {
    throw new Error('The smoke run accepts no Playwright arguments.')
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
 * artifact, including browser assertions for each managed scenario, then the
 * deterministic detail pass and the database-free location pass, and returns
 * a summary of the verified execution. Without Playwright arguments the run is
 * full acceptance against the required route inventory and the location
 * inventory, and then dispatches the catalogue, detail and location Go smoke
 * owners once each, serially; any argument makes it a focused run of every
 * pass, that is never reported as acceptance and dispatches no smoke. In a
 * focused run each pass
 * may execute no test, but the run fails unless the passes together execute
 * at least one.
 *
 * With `smokeManifest`, the Go owner is calling: only the smoke scenario runs
 * against its published routes, and Go is never dispatched again. An aborted
 * `signal` stops the running child and every managed process.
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
  smokeManifest,
  dispatchSmoke = runGoSmokeOwner,
  runDetailReady = runDetailReadyPass,
  runLocation = runLocationPass,
  dispatchDetailSmoke = (options) => runGoSmokeOwner({ ...options, pass: 'detail-smoke' }),
  dispatchLocationSmoke = (options) => runGoSmokeOwner({ ...options, pass: locationSmokeScenario }),
  signal,
  inventory = requiredInventory,
} = {}) {
  if (smokeManifest !== undefined) {
    validateSmokeRun(smokeManifest, playwrightArguments)
  }
  const mode = smokeManifest !== undefined ? 'smoke' : playwrightArguments.length > 0 ? 'focused' : 'full'
  const executedByScenario = {}
  const resolvedStaticDirectory = await preflightE2E({ staticDirectory, databaseURL, verifyBrowser })
  const temporaryDirectory = await mkdtemp(resolve(tmpdir(), 'saefora-e2e-api-'))
  const api = {
    command: resolve(temporaryDirectory, 'saefora-api'),
    arguments: [],
    environment: {},
  }
  try {
    await build(api.command)
    const scenarios = mode === 'smoke'
      ? [{ name: 'smoke', databaseURL, expectedStatus: 200, environment: { E2E_SMOKE_MANIFEST: smokeManifest } }]
      : [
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
          executedByScenario[scenario.name] = await runVerifiedPlaywright({
            runPlaywright,
            origin,
            scenario: scenario.name,
            playwrightArguments,
            environment: scenario.environment,
            signal,
            mode: mode === 'smoke' ? 'full' : mode,
            reportPath: resolve(temporaryDirectory, `${scenario.name}-report.json`),
            inventory,
          })
        },
      })
    }
    if (mode !== 'smoke') {
      executedByScenario['detail-ready'] = await runDetailReady({
        playwrightArguments, reports: temporaryDirectory, runPlaywright, inventory, signal,
      })
      executedByScenario.location = await runLocation({
        playwrightArguments, reports: temporaryDirectory, runPlaywright, signal, staticDirectory: resolvedStaticDirectory,
      })
    }
    if (mode === 'full') {
      executedByScenario.smoke = await dispatchSmoke({ databaseURL, signal })
      executedByScenario['detail-smoke'] = await dispatchDetailSmoke({ databaseURL, signal })
      executedByScenario[locationSmokeScenario] = await dispatchLocationSmoke({ databaseURL, signal })
    }
    return summarizeRun(mode, executedByScenario)
  } catch (error) {
    if (signal?.aborted) {
      throw new Error(`The browser run was interrupted. ${error.message}`, { cause: error })
    }
    throw error
  } finally {
    await rm(temporaryDirectory, { recursive: true, force: true })
  }
}

// `--smoke-manifest <path>` is the internal smoke-only path that the Go
// smoke owner invokes; developers run the default command instead.
function commandLineOptions(argv) {
  if (argv[0] !== '--smoke-manifest') {
    return { playwrightArguments: argv }
  }
  return { smokeManifest: argv[1] ?? '', playwrightArguments: argv.slice(2) }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const interruption = new AbortController()
  for (const name of ['SIGINT', 'SIGTERM']) {
    process.once(name, () => interruption.abort())
  }
  runE2E({ ...commandLineOptions(process.argv.slice(2)), signal: interruption.signal })
    .then((summary) => console.log(summary))
    .catch((error) => {
      console.error(error instanceof Error ? error.message : error)
      process.exitCode = 1
    })
}
