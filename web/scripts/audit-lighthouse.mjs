/**
 * Audits the generated static site with Lighthouse on mobile and desktop and
 * prints the four category scores of every audited page, followed by the
 * weighted audits that kept a category below 100.
 *
 * It serves `.output/public` (run `npm run build` first) on loopback and drives
 * Playwright's Chromium. `/api/` requests go to the loopback fixture API in
 * `audit-fixture-api.mjs`, so the catalogue, observations and service status
 * pages are audited in their loaded state; SAEFORA_AUDIT_API_ORIGIN points them
 * at another API instead, such as a local one. Scores vary between runs, so
 * this audit is a report outside `make check`: it exits non-zero only when an
 * audit cannot run, never because of a score.
 */
import { createServer } from 'node:net'

import { chromium } from '@playwright/test'
import lighthouse from 'lighthouse'
import desktopConfig from 'lighthouse/core/config/desktop-config.js'

import { publishedLocales } from '../app/i18n/locales.ts'
import { methodologyPaths } from '../app/trustandmethodology/messages.ts'
import { privacyPaths } from '../app/trustandmethodology/privacy-messages.ts'
import { sourcePaths } from '../app/trustandmethodology/source-messages.ts'
import { serviceStatusPaths } from '../app/trustandmethodology/status-messages.ts'
import { startAuditFixtureAPI } from './audit-fixture-api.mjs'
import { startStaticProxyServer } from './serve-e2e.mjs'
import { sectionPath } from './static-chrome.mjs'

export const categories = ['performance', 'accessibility', 'best-practices', 'seo']
export const formFactors = ['mobile', 'desktop']

/** Home, section entry and trust pages of the generic artifact, page by page in publication order. */
export function auditPaths() {
  return [
    ...publishedLocales.map((locale) => (locale === 'gl' ? '/' : `/${locale}/`)),
    ...['routes', 'locations', 'observations'].flatMap((section) => publishedLocales.map((locale) => sectionPath(section, locale))),
    ...[methodologyPaths, sourcePaths, privacyPaths, serviceStatusPaths].flatMap((paths) => publishedLocales.map((locale) => paths[locale])),
  ]
}

/** Converts a Lighthouse result into whole-number scores; a missing score is null. */
export function scoresOf(lhr) {
  return Object.fromEntries(categories.map((category) => {
    const score = lhr.categories[category]?.score
    return [category, typeof score === 'number' ? Math.round(score * 100) : null]
  }))
}

/**
 * Lists, once each and in category order, the audits that carry weight in a
 * category and scored below 1. Informative audits (weight 0) and audits that do
 * not apply (null score) never lower a category, so they are left out.
 */
export function failedAuditsOf(lhr) {
  const weighted = categories.flatMap((category) => lhr.categories[category]?.auditRefs ?? [])
    .filter(({ weight }) => weight > 0)
    .map(({ id }) => id)
  return [...new Set(weighted)].filter((id) => {
    const score = lhr.audits[id]?.score
    return typeof score === 'number' && score < 1
  })
}

/**
 * Formats one row per page and form factor as fixed-width text, then one line
 * per row whose `failed` audits are not empty.
 */
export function formatReport(rows) {
  const header = ['page', 'form factor', ...categories]
  const lines = rows.map(({ path, formFactor, scores }) => [path, formFactor, ...categories.map((category) => String(scores[category] ?? '-'))])
  const widths = header.map((title, column) => Math.max(title.length, ...lines.map((line) => line[column].length)))
  const table = [header, ...lines].map((line) => line.map((cell, column) => cell.padEnd(widths[column])).join('  ').trimEnd()).join('\n')
  const failures = rows.filter(({ failed = [] }) => failed.length > 0)
    .map(({ path, formFactor, failed }) => `${path} ${formFactor}: ${failed.join(', ')}`)
  return failures.length === 0 ? table : [table, '', 'failed audits', ...failures].join('\n')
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
  return { scores: scoresOf(result.lhr), failed: failedAuditsOf(result.lhr) }
}

async function main() {
  const configuredAPIOrigin = process.env.SAEFORA_AUDIT_API_ORIGIN || undefined
  const fixtureAPI = configuredAPIOrigin ? undefined : await startAuditFixtureAPI()
  const apiOrigin = configuredAPIOrigin ?? fixtureAPI.origin
  let server
  let browser
  try {
    server = await startStaticProxyServer({ staticDirectory: '.output/public', apiOrigin })
    const debuggingPort = await freePort()
    browser = await chromium.launch({ args: [`--remote-debugging-port=${debuggingPort}`] })
    const rows = []
    for (const path of auditPaths()) {
      for (const formFactor of formFactors) {
        rows.push({ path, formFactor, ...await auditPage(`${server.origin}${path}`, debuggingPort, formFactor) })
      }
    }
    console.log(formatReport(rows))
  } finally {
    try {
      await browser?.close()
    } finally {
      try {
        server?.closeAllConnections()
        await server?.close()
      } finally {
        await fixtureAPI?.close()
      }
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
