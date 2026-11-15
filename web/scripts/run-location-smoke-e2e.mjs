// Runs the real location browser smoke against an application its Go owner
// already started. The runner only reads the owner's public expectations and
// private control manifests, verifies that their origin serves both localized
// location pages, and runs the dedicated Playwright configuration once. It
// never starts Go, an API or a database, and never dispatches another pass.
// The report is verified against the hand-written location smoke inventory,
// so an empty, partial, repeated or retried run is never acceptance.
import { access, mkdtemp, readFile, rm, stat } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { isAbsolute, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { chromium } from '@playwright/test'

import { parseLocationSmokeControl, parseLocationSmokeManifest } from '../tests/support/location-smoke-manifest.ts'
import { locationSmokeInventory, locationSmokeScenario } from '../tests/support/location-smoke-inventory.mjs'
import { runPlaywrightScenario, runVerifiedPlaywright } from './run-e2e.mjs'

// Relative to web/, the working directory runPlaywrightScenario uses.
const configArguments = ['--config', 'playwright.location-smoke.config.ts']
const PAGE_CHECK_TIMEOUT_MS = 10_000
// The configuration bounds the pass at 8 min; this backstop also covers
// Playwright's own startup and shutdown.
const PASS_TIMEOUT_MS = 510_000
const pages = [
  { path: '/localizacions/', lang: 'gl' },
  { path: '/es/localizaciones/', lang: 'es' },
]
const usage = 'The location smoke runner accepts exactly --manifest <path> --control <path>.'

/**
 * Parses the command line the Go owner uses. Nothing else is accepted, so no
 * Playwright option can replace the configuration, report, inventory, retry
 * policy or timeouts this runner relies on.
 */
export function parseLocationSmokeArguments(argv) {
  if (argv.length !== 4 || argv[0] !== '--manifest' || argv[2] !== '--control') {
    throw new Error(usage)
  }
  const [, manifestPath, , controlPath] = argv
  if (!isAbsolute(manifestPath) || !isAbsolute(controlPath)) {
    throw new Error('The location smoke manifest and control paths must be absolute.')
  }
  if (resolve(manifestPath) === resolve(controlPath)) {
    throw new Error('The location smoke manifest and control paths must be different files.')
  }
  return { manifestPath, controlPath }
}

function requireInventory(inventory) {
  if (!Object.hasOwn(inventory, locationSmokeScenario) || inventory[locationSmokeScenario].length === 0) {
    throw new Error('There are no registered location-smoke browser tests; the location smoke run cannot be verified.')
  }
}

async function verifyChromium() {
  try {
    await access(chromium.executablePath())
  } catch {
    throw new Error('Chromium is unavailable. Run make bootstrap first.')
  }
}

async function readOwnerFile(path, name) {
  try {
    return await readFile(path, 'utf8')
  } catch {
    throw new Error(`The location smoke ${name} could not be read: ${path}.`)
  }
}

// The control file carries the run's token, so only its owner may read it.
async function requireOwnerOnly(path) {
  const { mode } = await stat(path)
  if ((mode & 0o077) !== 0) {
    throw new Error('The location smoke control file must be readable only by its owner (0600).')
  }
}

async function readManifests(manifestPath, controlPath) {
  const manifest = parseLocationSmokeManifest(await readOwnerFile(manifestPath, 'manifest'))
  const controlText = await readOwnerFile(controlPath, 'control file')
  await requireOwnerOnly(controlPath)
  parseLocationSmokeControl(controlText, manifest)
  return manifest
}

// A redirect is refused: the journeys must load the exact localized pages.
async function verifyPage(origin, { path, lang }, fetchPage, signal) {
  const bound = AbortSignal.timeout(PAGE_CHECK_TIMEOUT_MS)
  let answer
  try {
    answer = await fetchPage(`${origin}${path}`, { redirect: 'manual', signal: signal ? AbortSignal.any([signal, bound]) : bound })
  } catch {
    throw new Error(`The location smoke origin ${origin} is not reachable for ${path}.`)
  }
  if (answer.status >= 300 && answer.status < 400) {
    throw new Error(`The location smoke origin ${origin} answered a redirect for ${path}.`)
  }
  if (answer.status !== 200) {
    throw new Error(`The location smoke origin ${origin} did not answer 200 for ${path}.`)
  }
  if (!new RegExp(`<html\\b[^>]*\\blang="${lang}"`).test(await answer.text())) {
    throw new Error(`The location smoke page ${path} must declare lang="${lang}".`)
  }
}

async function runPass({ manifestPath, controlPath, origin, reports, signal, runPlaywright, inventory, output, passTimeoutMs }) {
  const bound = AbortSignal.timeout(passTimeoutMs)
  try {
    return await runVerifiedPlaywright({
      runPlaywright,
      output,
      signal: signal ? AbortSignal.any([signal, bound]) : bound,
      origin,
      scenario: locationSmokeScenario,
      mode: 'full',
      playwrightArguments: configArguments,
      environment: { E2E_LOCATION_SMOKE_MANIFEST: manifestPath, E2E_LOCATION_SMOKE_CONTROL: controlPath },
      reportPath: resolve(reports, 'location-smoke-report.json'),
      inventory,
    })
  } catch (error) {
    if (bound.aborted && !signal?.aborted) {
      throw new Error(`The location smoke browser pass did not finish within its ${passTimeoutMs} ms bound.`, { cause: error })
    }
    throw error
  }
}

/**
 * Runs the real location smoke browser pass for the owner's manifests and
 * returns its summary. It must execute exactly the registered identities,
 * each passing once; the owner's manifests, run and both localized pages are
 * verified before Chromium starts. Aborting `signal` cancels page checks and the browser pass;
 * the Go owner keeps ownership of its application and storage.
 */
export async function runLocationSmokeE2E({
  manifestPath,
  controlPath,
  signal,
  inventory = locationSmokeInventory,
  verifyBrowser = verifyChromium,
  fetchPage = fetch,
  runPlaywright = runPlaywrightScenario,
  output = process.stdout,
  passTimeoutMs = PASS_TIMEOUT_MS,
}) {
  let reports
  try {
    requireInventory(inventory)
    parseLocationSmokeArguments(['--manifest', manifestPath, '--control', controlPath])
    signal?.throwIfAborted()
    const { origin } = await readManifests(manifestPath, controlPath)
    for (const page of pages) {
      signal?.throwIfAborted()
      await verifyPage(origin, page, fetchPage, signal)
    }
    signal?.throwIfAborted()
    await verifyBrowser()
    reports = await mkdtemp(resolve(tmpdir(), 'saefora-location-smoke-e2e-'))
    const executed = await runPass({ manifestPath, controlPath, origin, reports, signal, runPlaywright, inventory, output, passTimeoutMs })
    return `Location smoke browser run verified: ${locationSmokeScenario} ${executed} tests.`
  } catch (error) {
    if (signal?.aborted) {
      throw new Error('The location smoke browser run was interrupted; its browser was stopped.', { cause: error })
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
  Promise.resolve()
    .then(() => runLocationSmokeE2E({ ...parseLocationSmokeArguments(process.argv.slice(2)), signal: interruption.signal }))
    .then((summary) => console.log(summary))
    .catch((error) => {
      console.error(error instanceof Error ? error.message : error)
      process.exitCode = 1
    })
}
