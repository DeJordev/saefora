// Runs the location browser pass without a database, API or generator. The
// owner serves the already generated static artifact and rejects every API
// request that escapes the browser fixtures; each test scripts its own API
// and cartography answers. The Playwright report is verified against the
// hand-written location inventory, so no run is acceptance without its
// registered browser tests, and a filtered run is only ever focused.
import { access, mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { chromium } from '@playwright/test'

import { locationInventory, locationScenario } from '../tests/support/location-browser-inventory.mjs'
import { verifyFocusedRun } from './e2e-execution.mjs'
import { startLocationBrowserOwner } from './location-browser-owner.mjs'
import { runPlaywrightScenario, runVerifiedPlaywright } from './run-e2e.mjs'

const webDirectory = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const defaultStaticDirectory = resolve(webDirectory, '.output/public')
// Relative to web/, the working directory runPlaywrightScenario uses.
const configArguments = ['--config', 'playwright.location.config.ts']
// Options that would replace the configuration, report, bounded execution or
// single-attempt policy this runner relies on to verify what executed.
const reservedOptions = new Set(['--config', '-c', '--reporter', '--retries', '--repeat-each', '--pass-with-no-tests',
  '--list', '--shard', '--last-failed', '--only-changed', '--timeout', '--global-timeout', '--debug', '--ui',
  '--ui-host', '--ui-port'])

function validateArguments(playwrightArguments) {
  const reserved = playwrightArguments.filter((argument) => reservedOptions.has(argument.split('=')[0]) || /^-c.+/.test(argument))
  if (reserved.length > 0) {
    throw new Error(`The location browser run's ${reserved.join(', ')} cannot be overridden; pass only test filters.`)
  }
}

async function verifyChromium() {
  try {
    await access(chromium.executablePath())
  } catch {
    throw new Error('Chromium is unavailable. Run make bootstrap first.')
  }
}

function assertLoopbackOrigin(origin) {
  const { hostname, protocol } = new URL(origin)
  if (protocol !== 'http:' || !['127.0.0.1', '[::1]', 'localhost'].includes(hostname)) {
    throw new Error(`The location browser owner must serve a loopback HTTP origin, not ${origin}.`)
  }
}

function withCleanupFailure(failure, cleanupFailure) {
  if (!failure) return cleanupFailure
  return new AggregateError([failure, cleanupFailure], `${failure.message}; cleanup failed: ${cleanupFailure.message}`)
}

/**
 * Runs the location pass against its own static owner, writing the report into
 * the caller-owned `reports` directory, and returns how many registered tests
 * the report proves executed. Any Playwright argument makes it a focused pass
 * that may execute none, so the caller decides whether anything ran. The
 * owner is stopped on every outcome; `signal` reaches the owner and Chromium.
 */
export async function runLocationPass({
  playwrightArguments,
  reports,
  signal,
  staticDirectory = defaultStaticDirectory,
  startOwner = startLocationBrowserOwner,
  runPlaywright = runPlaywrightScenario,
  inventory = locationInventory,
  output = process.stdout,
}) {
  validateArguments(playwrightArguments)
  signal?.throwIfAborted()
  const owner = await startOwner({ staticDirectory, signal })
  let executed
  let failure
  try {
    assertLoopbackOrigin(owner.origin)
    executed = await runVerifiedPlaywright({
      runPlaywright,
      output,
      signal,
      origin: owner.origin,
      scenario: locationScenario,
      mode: playwrightArguments.length > 0 ? 'focused' : 'full',
      playwrightArguments: [...configArguments, ...playwrightArguments],
      environment: {},
      reportPath: resolve(reports, 'location-report.json'),
      inventory,
    })
    const escaped = owner.unexpectedAPIRequests()
    if (escaped.length > 0) {
      const requests = escaped.map(({ method, path }) => `${method} ${path}`)
      throw new Error(`Scenario location made API requests that escaped the browser fixtures:\n  ${requests.join('\n  ')}`)
    }
  } catch (error) {
    failure = error
  }
  try {
    await owner.stop()
  } catch (stopFailure) {
    failure = withCleanupFailure(failure, stopFailure)
  }
  if (failure) throw failure
  signal?.throwIfAborted()
  return executed
}

/**
 * Runs the independent location browser command. Without Playwright arguments
 * it must execute exactly the registered inventory, each identity passing once;
 * any argument makes it a focused run that must execute at least one known
 * identity and is never reported as acceptance. Aborting `signal` stops the
 * browser and the owner and reports the interruption.
 */
export async function runLocationE2E({
  playwrightArguments = process.argv.slice(2),
  signal,
  verifyBrowser = verifyChromium,
  ...options
} = {}) {
  let reports
  try {
    signal?.throwIfAborted()
    await verifyBrowser()
    reports = await mkdtemp(resolve(tmpdir(), 'saefora-location-e2e-'))
    const executed = await runLocationPass({ ...options, playwrightArguments, reports, signal })
    if (playwrightArguments.length > 0) {
      const total = verifyFocusedRun({ [locationScenario]: executed })
      return `Focused location browser run: ${total} tests executed. This is not full browser acceptance.`
    }
    return `Location browser run verified: location ${executed} tests.`
  } catch (error) {
    if (signal?.aborted) {
      throw new Error('The location browser run was interrupted; its owned servers and browser were stopped.', { cause: error })
    }
    throw error
  } finally {
    if (reports) await rm(reports, { recursive: true, force: true })
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const interruption = new AbortController()
  for (const name of ['SIGINT', 'SIGTERM']) {
    process.once(name, () => interruption.abort())
  }
  runLocationE2E({ signal: interruption.signal })
    .then((summary) => console.log(summary))
    .catch((error) => {
      console.error(error instanceof Error ? error.message : error)
      process.exitCode = 1
    })
}
