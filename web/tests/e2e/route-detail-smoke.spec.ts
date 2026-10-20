import { readFile } from 'node:fs/promises'

import AxeBuilder from '@axe-core/playwright'
import { expect, type Page, test } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { tabTo } from '../support/catalogue-map-fixtures'
import { type BrowserConsoleError } from '../support/console'
import { candidates, disclosures, summary } from '../support/detail-fixtures'
import { type BrowserHTTPResponse } from '../support/network'
import { type DetailSmokeCandidate, type DetailSmokeManifest, parseDetailSmokeManifest, scenarioTag } from '../support/scenario'

// Real detail smoke: the owner TestRouteExperienceDetailBrowserSmoke serves
// its published route, promoted run and fixed consultation clock through the
// real API, release and Caddy. No API request is intercepted and the map is
// never activated; maps and revision races are deterministic detail cases.

const smoke = { tag: scenarioTag('detail-smoke') }
const listPath = '/api/v1/routes'
const evaluationPattern = /^\/api\/v1\/routes\/[^/]+\/evaluation$/
// The owner's 220-minute route, evaluated over four hours.
const durations = { 220: '3 h 40 min' } as Record<number, string>

const locales = [
  {
    catalogue: '/rutas/',
    language: 'gl' as const,
    loaded: 'Valoración meteorolóxica cargada.',
    durationLabels: ['Duración prevista', 'Duración valorada (redondeada á hora superior)'],
    refresh: 'Actualizar predición',
    updated: 'Predición actualizada.',
    applied: (policy: string) => `Esta valoración aplicou a política ${policy}.`,
  },
  {
    catalogue: '/es/rutas/',
    language: 'es' as const,
    loaded: 'Valoración meteorológica cargada.',
    durationLabels: ['Duración prevista', 'Duración valorada (redondeada a la hora superior)'],
    refresh: 'Actualizar predicción',
    updated: 'Predicción actualizada.',
    applied: (policy: string) => `Esta valoración aplicó la política ${policy}.`,
  },
]

const madridDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Madrid', year: 'numeric', month: '2-digit', day: '2-digit' })

type Observation = {
  consoleErrors: BrowserConsoleError[]
  pageErrors: string[]
  failedRequests: string[]
  unsuccessfulResponses: BrowserHTTPResponse[]
  listResponses: { search: string; status: number }[]
  evaluationResponses: number[]
}

function observe(page: Page): Observation {
  const observation: Observation = {
    consoleErrors: [], pageErrors: [], failedRequests: [], unsuccessfulResponses: [], listResponses: [], evaluationResponses: [],
  }
  page.on('console', (message) => {
    if (message.type() === 'error') observation.consoleErrors.push({ text: message.text(), url: message.location().url })
  })
  page.on('pageerror', (error) => observation.pageErrors.push(error.message))
  page.on('requestfailed', (request) => observation.failedRequests.push(request.url()))
  page.on('response', (response) => {
    const url = new URL(response.url())
    if (url.pathname === listPath) observation.listResponses.push({ search: url.search, status: response.status() })
    if (evaluationPattern.test(url.pathname)) observation.evaluationResponses.push(response.status())
    if (response.status() >= 400) observation.unsuccessfulResponses.push({ status: response.status(), url: response.url() })
  })
  return observation
}

async function ownedManifest(): Promise<DetailSmokeManifest> {
  const path = process.env.E2E_DETAIL_SMOKE_MANIFEST
  if (path === undefined) throw new Error('The detail-smoke scenario requires E2E_DETAIL_SMOKE_MANIFEST.')
  return parseDetailSmokeManifest(await readFile(path, 'utf8'))
}

// The expected candidates grouped by Europe/Madrid day, in order.
function candidateDays(expected: DetailSmokeCandidate[]): Map<string, DetailSmokeCandidate[]> {
  const days = new Map<string, DetailSmokeCandidate[]>()
  for (const candidate of expected) {
    const day = madridDay.format(Date.parse(candidate.start))
    days.set(day, [...(days.get(day) ?? []), candidate])
  }
  return days
}

// The shown candidates as instants and categories, comparable with the manifest.
async function shownCandidates(page: Page) {
  return candidates(page).evaluateAll((rows) => rows.map((row) => {
    const [start, end] = [...row.querySelectorAll(':scope > p > time')].map((time) => Date.parse(time.getAttribute('datetime') ?? ''))
    return { start, end, category: row.getAttribute('data-category') }
  }))
}

const comparable = (expected: DetailSmokeCandidate[]) =>
  expected.map((candidate) => ({ start: Date.parse(candidate.start), end: Date.parse(candidate.end), category: candidate.category }))

const routeFacts = (page: Page) => page.locator('article > dl')
const context = (page: Page) => page.locator('section[aria-labelledby="route-forecast-context-title"]')
const methodology = (page: Page) => page.locator('article > details')
const instants = async (page: Page, scope: ReturnType<typeof context>) =>
  (await scope.locator('time').evaluateAll((times) => times.map((time) => time.getAttribute('datetime') ?? ''))).map(Date.parse)

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  for (const locale of locales) {
    test(`detail-smoke: ${locale.catalogue} selects the owned route by keyboard and reads, expands and refreshes its real evaluation`, smoke, async ({ page }, testInfo) => {
      const manifest = await ownedManifest()
      const { route, evaluation } = manifest
      const observation = observe(page)
      const days = candidateDays(evaluation.candidates)
      const [firstDay, secondDay] = [...days.keys()]
      const run = Date.parse(evaluation.forecast.referenceTime)
      const consulted = Date.parse(evaluation.consultedAt)

      await page.goto(`${locale.catalogue}?bbox=${manifest.area}`)
      const link = page.getByRole('main').getByRole('link', { name: route.name[locale.language] ?? route.name.gl })
      await expect(link).toHaveAttribute('href', `${locale.catalogue}${route.id}/`)
      await tabTo(page, link)
      await page.keyboard.press('Enter')

      await expect(page).toHaveURL((url) => url.pathname === `${locale.catalogue}${route.id}/`)
      await expect(summary(page).getByRole('status').first()).toHaveText(locale.loaded)
      await expect(page.locator('h1')).toHaveText(route.name[locale.language] ?? route.name.gl)
      await expect(routeFacts(page)).toContainText(`${route.ascentMeters} m`)
      await expect(summary(page).locator('dl > :is(dt, dd)')).toHaveText([
        locale.durationLabels[0]!, durations[route.intendedDurationMinutes]!, locale.durationLabels[1]!, `${evaluation.evaluationDurationHours} h`,
      ])
      expect(await instants(page, context(page))).toEqual([consulted, run])
      const day = summary(page).getByLabel('Día')
      await expect(day).toHaveValue(firstDay!)
      expect(await shownCandidates(page)).toEqual(comparable(days.get(firstDay!)!))
      const facts = await routeFacts(page).innerText()

      await tabTo(page, day)
      await day.selectOption(secondDay!)
      await expect(day).toBeFocused()
      await expect.poll(() => shownCandidates(page)).toEqual(comparable(days.get(secondDay!)!))

      const toggle = disclosures(page).first().locator(':scope > summary')
      await tabTo(page, toggle)
      await page.keyboard.press('Enter')
      await expect(disclosures(page).first()).toHaveJSProperty('open', true)
      await expect(disclosures(page).first().locator('[data-indicator]')).toHaveCount(4)
      await tabTo(page, methodology(page).locator(':scope > summary'))
      await page.keyboard.press('Enter')
      await expect(methodology(page)).toHaveJSProperty('open', true)
      await expect(methodology(page).locator('p').first()).toHaveText(locale.applied(evaluation.policyVersion))
      expect(await instants(page, methodology(page))).toEqual([run])
      const blocking = await evaluateAxeViolations(testInfo, (await new AxeBuilder({ page }).analyze()).violations)
      expect(blocking).toEqual([])
      expect(observation.evaluationResponses).toEqual([200])

      const refresh = context(page).getByRole('button', { name: locale.refresh })
      await tabTo(page, refresh)
      await page.keyboard.press('Enter')
      await expect(context(page).getByRole('status')).toHaveText(locale.updated)
      await expect(refresh).toBeFocused()
      expect(observation.evaluationResponses).toEqual([200, 200])
      // The fixed clock and the unchanged promoted run answer the same consultation.
      expect(await instants(page, context(page))).toEqual([consulted, run])
      await expect(day).toHaveValue(secondDay!)
      expect(await shownCandidates(page)).toEqual(comparable(days.get(secondDay!)!))
      expect(await routeFacts(page).innerText()).toBe(facts)

      expect(observation.listResponses).toEqual([{ search: `?limit=20&bbox=${manifest.area}`, status: 200 }])
      expect(observation.pageErrors).toEqual([])
      expect(observation.consoleErrors).toEqual([])
      expect(observation.failedRequests).toEqual([])
      expect(observation.unsuccessfulResponses).toEqual([])
    })
  }
})
