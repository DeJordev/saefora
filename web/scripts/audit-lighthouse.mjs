/**
 * Audits the generated static site with Lighthouse on mobile and desktop and
 * prints the four category scores of every audited page.
 *
 * It serves `.output/public` (run `npm run build` first) on loopback, proxying
 * `/api/` to SAEFORA_AUDIT_API_ORIGIN (default `http://127.0.0.1:8080`, the
 * API's default address), and drives Playwright's Chromium. Scores vary
 * between runs, so this audit is a report outside `make check`: it exits
 * non-zero only when an audit cannot run, never because of a score.
 */
import { createServer } from 'node:net'

import { chromium } from '@playwright/test'
import lighthouse from 'lighthouse'
import desktopConfig from 'lighthouse/core/config/desktop-config.js'

import { methodologyPaths } from '../app/trustandmethodology/messages.ts'
import { privacyPaths } from '../app/trustandmethodology/privacy-messages.ts'
import { sourcePaths } from '../app/trustandmethodology/source-messages.ts'
import { serviceStatusPaths } from '../app/trustandmethodology/status-messages.ts'
import { startStaticProxyServer } from './serve-e2e.mjs'

export const categories = ['performance', 'accessibility', 'best-practices', 'seo']
export const formFactors = ['mobile', 'desktop']

/** Pages that render without route, location or observation data. */
export function staticAuditPaths() {
  return [
    '/', '/es/',
    ...[methodologyPaths, sourcePaths, privacyPaths, serviceStatusPaths].flatMap((paths) => [paths.gl, paths.es]),
  ]
}

/** Converts a Lighthouse result into whole-number scores; a missing score is null. */
export function scoresOf(lhr) {
  return Object.fromEntries(categories.map((category) => {
    const score = lhr.categories[category]?.score
    return [category, typeof score === 'number' ? Math.round(score * 100) : null]
  }))
}

/** Formats one row per page and form factor as fixed-width text. */
export function formatReport(rows) {
  const header = ['page', 'form factor', ...categories]
  const lines = rows.map(({ path, formFactor, scores }) => [path, formFactor, ...categories.map((category) => String(scores[category] ?? '-'))])
  const widths = header.map((title, column) => Math.max(title.length, ...lines.map((line) => line[column].length)))
  return [header, ...lines].map((line) => line.map((cell, column) => cell.padEnd(widths[column])).join('  ').trimEnd()).join('\n')
}

// Asks the system for a free loopback port for Chromium's debugging protocol.
async function freePort() {
  const probe = createServer()
  await new Promise((resolveListen, rejectListen) => {
    probe.once('error', rejectListen)
    probe.listen(0, '127.0.0.1', resolveListen)
  })
  const { port } = probe.address()
  await new Promise((resolveClose) => probe.close(resolveClose))
  return port
}

async function auditPage(url, port, formFactor) {
  const config = formFactor === 'desktop' ? desktopConfig : undefined
  const result = await lighthouse(url, { port, output: 'json', logLevel: 'error', onlyCategories: categories }, config)
  if (!result) {
    throw new Error(`Lighthouse returned no result for ${url} (${formFactor}).`)
  }
  return scoresOf(result.lhr)
}

async function main() {
  const apiOrigin = process.env.SAEFORA_AUDIT_API_ORIGIN ?? 'http://127.0.0.1:8080'
  const server = await startStaticProxyServer({ staticDirectory: '.output/public', apiOrigin })
  let browser
  try {
    const debuggingPort = await freePort()
    browser = await chromium.launch({ args: [`--remote-debugging-port=${debuggingPort}`] })
    const rows = []
    for (const path of staticAuditPaths()) {
      for (const formFactor of formFactors) {
        rows.push({ path, formFactor, scores: await auditPage(`${server.origin}${path}`, debuggingPort, formFactor) })
      }
    }
    console.log(formatReport(rows))
  } finally {
    try {
      await browser?.close()
    } finally {
      server.closeAllConnections()
      await server.close()
    }
  }
}

if (import.meta.main) {
  try {
    await main()
  } catch (error) {
    console.error(error instanceof Error ? error.message : error)
    process.exitCode = 1
  }
}
