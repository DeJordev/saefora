// Dispatches the route detail browser passes. The deterministic `detail-ready`
// pass owns a fixture API, a generated release and Caddy through the detail
// harness. The real `detail-smoke` pass runs only when its Go owner calls with
// a manifest: it uses the owner's running API and release and never starts or
// dispatches anything else. Reports are verified against the hand-written
// inventory in e2e-execution.mjs, so no pass is acceptance without its
// registered browser tests.
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { runCleanups, startDetailHarness } from '../tests/support/detail-harness.mjs'
import { parseDetailSmokeManifest } from '../tests/support/scenario.ts'
import {
  allRoutes, evaluationAnswer, FORECAST_SENTINELS, fixtureStates, tokens,
} from '../tests/e2e/route-detail-evaluation-fixtures.mjs'
import { readExecutionReport, requiredInventory, verifyFocusedRun, verifyScenarioReport } from './e2e-execution.mjs'
import { runPlaywrightScenario } from './run-e2e.mjs'

const ORIGIN_CHECK_TIMEOUT_MS = 10_000

function respond(response, status, body, headers = {}) {
  response.writeHead(status, { 'content-type': 'application/json', 'cache-control': 'no-store', ...headers })
  response.end(body === undefined ? undefined : JSON.stringify(body))
}

/**
 * The server-side fixture of the deterministic pass. It answers the route list
 * and evaluations for generation, and the route guard's availability check
 * for every generated route. Once serving, browser tests own every public API
 * answer, so any other request is answered 500 and recorded in `unexpected`.
 */
export function detailFixtureAPI() {
  const { listed, answers } = fixtureStates().generation
  let serving = false
  const unexpected = []
  return {
    unexpected,
    serve: () => { serving = true },
    handle(request, response) {
      const url = new URL(request.url, 'http://127.0.0.1')
      if (request.method === 'GET' && url.pathname === '/internal/route-availability') {
        const route = listed.find((item) => item.id === url.searchParams.get('route'))
        return route ? respond(response, 204, undefined, { 'x-saefora-publication-token': tokens[route.id] }) : respond(response, 404, {})
      }
      const found = allRoutes.find((item) => url.pathname === `/api/v1/routes/${item.id}/evaluation`)
      if (!serving && request.method === 'GET' && url.pathname === '/api/v1/routes') {
        return respond(response, 200, { items: listed.map((item) => ({ ...item, bbox: [-8.2, 42.6, -8.1, 42.7] })) })
      }
      if (!serving && request.method === 'GET' && found) {
        const { status, body } = evaluationAnswer(found, answers[found.id]?.[0] ?? { status: 404 })
        return respond(response, status, body)
      }
      unexpected.push(`${request.method} ${url.pathname}`)
      respond(response, 500, {})
    },
  }
}

function requireInventory(inventory, scenario) {
  if (!Object.hasOwn(inventory, scenario) || inventory[scenario].length === 0) {
    throw new Error(`There are no registered ${scenario} browser tests; the detail browser run cannot be verified.`)
  }
}

// Runs one browser pass and returns how many tests its report proves executed.
// The report is authoritative for outcomes; a Playwright failure the report
// does not explain still fails the pass.
async function runVerifiedPass({ runPlaywright, scenario, mode, reportPath, inventory, ...options }) {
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

// Validates the owner's manifest and origin before any browser starts.
async function readSmokeManifest(path, playwrightArguments) {
  if (!path.startsWith('/')) {
    throw new Error('The detail smoke manifest path must be absolute.')
  }
  if (playwrightArguments.length > 0) {
    throw new Error('The detail smoke run accepts no Playwright arguments.')
  }
  let text
  try {
    text = await readFile(path, 'utf8')
  } catch {
    throw new Error(`The detail smoke manifest could not be read: ${path}.`)
  }
  const manifest = parseDetailSmokeManifest(text)
  const served = await fetch(`${manifest.origin}/`, { signal: AbortSignal.timeout(ORIGIN_CHECK_TIMEOUT_MS) }).then((answer) => answer.ok, () => false)
  if (!served) {
    throw new Error(`The detail smoke origin ${manifest.origin} does not serve its release.`)
  }
  return manifest
}

async function runSmokePass({ smokeManifest, playwrightArguments, inventory, reports, ...options }) {
  requireInventory(inventory, 'detail-smoke')
  const manifest = await readSmokeManifest(smokeManifest, playwrightArguments)
  const executed = await runVerifiedPass({
    ...options,
    origin: manifest.origin,
    scenario: 'detail-smoke',
    mode: 'full',
    playwrightArguments: [],
    environment: { E2E_DETAIL_SMOKE_MANIFEST: smokeManifest },
    reportPath: resolve(reports, 'detail-smoke-report.json'),
    inventory,
  })
  return `Detail smoke browser run verified: detail-smoke ${executed} tests.`
}

async function runDeterministicPass({ playwrightArguments, inventory, reports, startHarness, signal, env, ...options }) {
  if (env.E2E_DETAIL_SMOKE_MANIFEST !== undefined) {
    throw new Error('E2E_DETAIL_SMOKE_MANIFEST is accepted only for the detail-smoke scenario.')
  }
  requireInventory(inventory, 'detail-ready')
  const mode = playwrightArguments.length > 0 ? 'focused' : 'full'
  const fixture = detailFixtureAPI()
  const harness = await startHarness({
    handleAPI: fixture.handle, onGenerated: fixture.serve, forecastSentinels: FORECAST_SENTINELS, signal,
  })
  let executed
  let failure
  try {
    executed = await runVerifiedPass({
      ...options,
      signal,
      origin: harness.origin,
      scenario: 'detail-ready',
      mode,
      playwrightArguments,
      environment: {},
      reportPath: resolve(reports, 'detail-ready-report.json'),
      inventory,
    })
    if (fixture.unexpected.length > 0) {
      throw new Error(`Scenario detail-ready made unexpected fixture API requests:\n  ${fixture.unexpected.join('\n  ')}`)
    }
  } catch (error) {
    failure = error
  }
  try {
    await harness.stop()
  } catch (stopFailure) {
    failure = failure ? new AggregateError([failure, stopFailure], `${failure.message}; cleanup failed: ${stopFailure.message}`) : stopFailure
  }
  if (failure) throw failure
  if (mode === 'focused') {
    const total = verifyFocusedRun({ 'detail-ready': executed })
    return `Focused detail browser run: ${total} tests executed. This is not full browser acceptance.`
  }
  return `Detail browser run verified: detail-ready ${executed} tests.`
}

/**
 * Runs the deterministic detail pass, or with `smokeManifest` only the real
 * detail smoke its Go owner prepared. Without Playwright arguments the
 * deterministic pass must execute exactly its registered identities; any
 * argument makes it a focused run that is never reported as acceptance. The
 * smoke path accepts no arguments. Aborting `signal` stops the running
 * browser pass and every owned process.
 */
export async function runDetailE2E({
  playwrightArguments = process.argv.slice(2),
  smokeManifest,
  signal,
  env = process.env,
  startHarness = startDetailHarness,
  runPlaywright = runPlaywrightScenario,
  inventory = requiredInventory,
  output = process.stdout,
} = {}) {
  const reports = await mkdtemp(resolve(tmpdir(), 'saefora-detail-e2e-'))
  const options = { playwrightArguments, inventory, reports, signal, runPlaywright, output }
  try {
    return smokeManifest === undefined
      ? await runDeterministicPass({ ...options, startHarness, env })
      : await runSmokePass({ ...options, smokeManifest })
  } catch (error) {
    if (signal?.aborted) {
      throw new Error('The detail browser run was interrupted; its managed processes were stopped.', { cause: error })
    }
    throw error
  } finally {
    await runCleanups([() => rm(reports, { recursive: true, force: true })])
  }
}

// `--smoke-manifest <path>` is the internal path the Go detail smoke owner
// invokes; developers run the deterministic pass instead.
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
  runDetailE2E({ ...commandLineOptions(process.argv.slice(2)), signal: interruption.signal })
    .then((summary) => console.log(summary))
    .catch((error) => {
      console.error(error instanceof Error ? error.message : error)
      process.exitCode = 1
    })
}
