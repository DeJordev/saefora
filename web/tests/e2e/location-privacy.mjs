// Dedicated Chromium proof that the location pages keep the request path
// private. Its stable entry point is the Go integration test
// TestLocationExperiencePrivacyBrowserKeepsRequestPathPrivate, which owns the
// proxied application, database, controlled sources and the cross-origin TLS
// receiver; this is not a Playwright spec and importing it does nothing.
//
//   node location-privacy.mjs --origin http://127.0.0.1:PORT --receiver-port PORT \
//     --report /absolute/report.json --run-id lp-<hex>
//
// Inside this Chromium the external hosts the pages contact resolve to the
// receiver and every other name fails to resolve, so nothing reaches a live
// service. The proof owns Chromium and closes it after a failure, timeout or
// SIGINT/SIGTERM, then writes one report, complete only on success.
import { realpathSync } from 'node:fs'
import { rename, writeFile } from 'node:fs/promises'
import { isAbsolute } from 'node:path'
import { pathToFileURL } from 'node:url'

import { chromium } from '@playwright/test'

import { privacyScenarios, runPrivacyScenario } from './location-privacy-scenarios.mjs'

const RUN_TIMEOUT_MS = 240_000
// After an abort, cleanup gets this long before the process gives up on it.
const CLEANUP_GRACE_MS = 20_000
const RECEIVER_HOSTS = ['vt-mapabase.idee.es', 'xyz-mdt.idee.es', 'www.scne.es', 'www.ign.es']
const CONTROL_URL = 'https://www.ign.es/privacy-receiver-control'

function phase(name) {
  console.log(`location-privacy: phase ${name}`)
}

/** Parses and validates the owner's arguments; only loopback origins are accepted. */
export function parseArguments(argv) {
  const options = {}
  for (let index = 0; index < argv.length; index += 2) {
    const [flag, value] = [argv[index], argv[index + 1]]
    if (!['--origin', '--receiver-port', '--report', '--run-id'].includes(flag) || value === undefined) {
      throw new Error(`unexpected argument ${flag}`)
    }
    options[flag.slice(2)] = value
  }
  const origin = new URL(options.origin ?? 'invalid:')
  const port = Number(options['receiver-port'])
  if (origin.protocol !== 'http:' || !['127.0.0.1', 'localhost'].includes(origin.hostname) || origin.origin !== options.origin) {
    throw new Error('--origin must be a loopback HTTP origin')
  }
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error('--receiver-port must be a port')
  if (!isAbsolute(options.report ?? '')) throw new Error('--report must be an absolute path')
  if (!/^lp-[0-9a-f]{16}$/.test(options['run-id'] ?? '')) throw new Error('--run-id must be an owner run id')
  return { origin: options.origin, receiverPort: port, report: options.report, runId: options['run-id'] }
}

function hostRules(port) {
  return [...RECEIVER_HOSTS.map((host) => `MAP ${host} 127.0.0.1:${port}`), 'MAP * ~NOTFOUND', 'EXCLUDE 127.0.0.1', 'EXCLUDE localhost'].join(', ')
}

// Proves the receiver records a referrer whenever one is sent.
async function receiverControl(browser, origin) {
  const context = await browser.newContext({ ignoreHTTPSErrors: true })
  try {
    const referer = `${origin}/privacy-receiver-control-referer`
    const response = await (await context.newPage()).goto(CONTROL_URL, { referer })
    if (response?.status() !== 200) throw new Error(`receiver control answered ${response?.status()}`)
    return { url: CONTROL_URL, referer }
  } finally {
    await context.close()
  }
}

async function writeReport(path, report) {
  await writeFile(`${path}.partial`, `${JSON.stringify(report, null, 2)}\n`)
  await rename(`${path}.partial`, path)
}

async function prove(config, signal) {
  const report = { complete: false, runId: config.runId, browser: '', failure: '', control: {}, scenarios: [] }
  let browser
  let failure
  try {
    phase('launching')
    // The run, not Playwright, owns interruption so cleanup completes first.
    browser = await chromium.launch({
      handleSIGINT: false, handleSIGTERM: false,
      args: [`--host-resolver-rules=${hostRules(config.receiverPort)}`, `--saefora-location-privacy-run=${config.runId}`],
    })
    // Closing the browser ends any scenario still in flight.
    signal.addEventListener('abort', () => browser.close().catch(() => {}), { once: true })
    signal.throwIfAborted()
    report.browser = browser.version()
    report.control = await receiverControl(browser, config.origin)
    for (const scenario of privacyScenarios) {
      signal.throwIfAborted()
      phase(`scenario ${scenario.name}`)
      report.scenarios.push(await runPrivacyScenario(browser, config.origin, scenario))
    }
    report.complete = true
  } catch (error) {
    failure = signal.aborted ? signal.reason : error
    report.failure = failure.message
  }
  try {
    await browser?.close()
  } catch (cleanupFailure) {
    failure ??= cleanupFailure
    report.complete = false
  }
  await writeReport(config.report, report)
  if (failure) throw failure
}

async function main() {
  const config = parseArguments(process.argv.slice(2))
  const controller = new AbortController()
  const abort = (reason) => {
    controller.abort(new Error(`location privacy proof ${reason}`))
    setTimeout(() => {
      console.error('location privacy proof cleanup did not finish')
      process.exit(1)
    }, CLEANUP_GRACE_MS).unref()
  }
  const timer = setTimeout(() => abort('timed out'), RUN_TIMEOUT_MS)
  const interrupt = (name) => abort(`interrupted by ${name}`)
  process.once('SIGINT', interrupt)
  process.once('SIGTERM', interrupt)
  try {
    await prove(config, controller.signal)
    phase('complete')
  } finally {
    clearTimeout(timer)
    process.off('SIGINT', interrupt)
    process.off('SIGTERM', interrupt)
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) {
  main().catch((error) => {
    console.error(error.message)
    process.exitCode = 1
  })
}
