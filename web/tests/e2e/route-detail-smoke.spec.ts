import { readFile } from 'node:fs/promises'

import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page, test } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { tabTo } from '../support/catalogue-map-fixtures'
import { type BrowserConsoleError } from '../support/console'
import { serveBlankCartography } from '../support/detail-map-fixtures'
import { candidates, conditionsPanel, summary } from '../support/detail-fixtures'
import { type BrowserHTTPResponse } from '../support/network'
import { type DetailSmokeCandidate, type DetailSmokeManifest, parseDetailSmokeManifest, scenarioTag } from '../support/scenario'

// Real detail smoke: the owner TestRouteExperienceDetailBrowserSmoke serves
// its published routes, promoted run and fixed consultation clock through the
// real API, release and Caddy. The manifest names the manual route; the synced
// ones are the owner's, whose facts are repeated here by hand. No API request is intercepted; the map loads
// on a blank style and is never used; maps and revision races are deterministic detail cases.

const smoke = { tag: scenarioTag('detail-smoke') }
const listPath = '/api/v1/routes'
const evaluationPattern = /^\/api\/v1\/routes\/[^/]+\/evaluation$/

const locales = [
  {
    catalogue: '/rutas/',
    language: 'gl' as const,
    loaded: 'Valoración lista.',
    // The owner's 220-minute route, evaluated over four hours.
    duration: 'Tramos de 4 h (ruta de 3 h 40 min)',
    synced: 'Fonte aberta',
    refresh: 'Actualizar predición',
    updated: 'Predición actualizada.',
    applied: (policy: string) => `Criterios aplicados: ${policy}.`,
  },
  {
    catalogue: '/es/rutas/',
    language: 'es' as const,
    loaded: 'Valoración lista.',
    duration: 'Tramos de 4 h (ruta de 3 h 40 min)',
    synced: 'Fuente abierta',
    refresh: 'Actualizar predicción',
    updated: 'Predicción actualizada.',
    applied: (policy: string) => `Criterios aplicados: ${policy}.`,
  },
]

const elevation = 'IGN MDT25: scne.es, CC BY 4.0'
const elevationLink = ['https://creativecommons.org/licenses/by/4.0/', 'CC BY 4.0']

type Localized<T> = { gl: T; es: T }
type SyncedRoute = {
  name: string
  lang: Localized<string | null>
  description: string[]
  links: string[][]
  facts: Localized<string[]>
  source: Localized<string[]>
  notices: Localized<string[]>
}

// A Xunta stage without description in an undetermined language, whose name is
// shown with initial capitals, and a
// Galician OSM route with its description, dated only by its extraction.
const syncedStage: SyncedRoute = {
  name: 'Etapa Sintética',
  lang: { gl: '', es: '' },
  description: [],
  links: [
    ['https://abertos.xunta.gal/sintetico', 'Xunta de Galicia (Abert@s)'],
    ['https://abertos.xunta.gal', 'Fonte dos datos: Xunta de Galicia'],
    ['https://creativecommons.org/licenses/by-sa/4.0/', 'CC BY-SA 4.0'],
    elevationLink,
  ],
  facts: {
    gl: ['Duración prevista', '12 h (estimada por Sae Fora)', 'Distancia', '0,7 km', 'Desnivel positivo', '12 m'],
    es: ['Duración prevista', '12 h (estimada por Sae Fora)', 'Distancia', '0,7 km', 'Desnivel positivo', '12 m'],
  },
  source: {
    gl: ['Fonte', 'Xunta de Galicia (Abert@s)', 'Nome na fonte', 'Etapa sintética', 'Autoría', 'Turismo de Galicia', 'Atribución', 'Fonte dos datos: Xunta de Galicia', 'Licenza', 'CC BY-SA 4.0',
      'Actualización do ficheiro', '2/5/2025', 'Data de extracción', '1/7/2026', 'Modelo de elevacións', elevation],
    es: ['Fuente', 'Xunta de Galicia (Abert@s)', 'Nombre en la fuente', 'Etapa sintética', 'Autoría', 'Turismo de Galicia', 'Atribución', 'Fonte dos datos: Xunta de Galicia', 'Licencia', 'CC BY-SA 4.0',
      'Actualización del fichero', '2/5/2025', 'Fecha de extracción', '1/7/2026', 'Modelo de elevaciones', elevation],
  },
  notices: {
    gl: ['A fonte marca este trazado como turístico, non como oficial.', 'Sae Fora non comprobou o estado da ruta nin o seu acceso.'],
    es: ['La fuente marca este trazado como turístico, no como oficial.', 'Sae Fora no ha comprobado el estado de la ruta ni su acceso.'],
  },
}
const syncedRelation: SyncedRoute = {
  name: 'Ruta sintética',
  lang: { gl: null, es: 'gl' },
  description: ['Descrición da fonte.'],
  links: [
    ['https://www.openstreetmap.org/relation/999999999001', 'OpenStreetMap'],
    ['https://www.openstreetmap.org/copyright', '© Contribuidores de OpenStreetMap'],
    ['https://opendatacommons.org/licenses/odbl/1-0/', 'ODbL 1.0'],
    elevationLink,
  ],
  facts: {
    gl: ['Duración prevista', '2 h (indicada pola fonte)', 'Distancia', '0,7 km', 'Desnivel positivo', '12 m'],
    es: ['Duración prevista', '2 h (indicada por la fuente)', 'Distancia', '0,7 km', 'Desnivel positivo', '12 m'],
  },
  source: {
    gl: ['Fonte', 'OpenStreetMap', 'Autoría', 'Contribuidores de OpenStreetMap', 'Atribución', '© Contribuidores de OpenStreetMap', 'Licenza', 'ODbL 1.0',
      'Data de extracción', '1/7/2026', 'Modelo de elevacións', elevation],
    es: ['Fuente', 'OpenStreetMap', 'Autoría', 'Contribuidores de OpenStreetMap', 'Atribución', '© Contribuidores de OpenStreetMap', 'Licencia', 'ODbL 1.0',
      'Fecha de extracción', '1/7/2026', 'Modelo de elevaciones', elevation],
  },
  notices: {
    gl: ['Datos achegados pola comunidade de OpenStreetMap, incluída a referencia como ruta homologada.',
      'Sae Fora non comprobou o estado da ruta nin o seu acceso.'],
    es: ['Datos aportados por la comunidad de OpenStreetMap, incluida la referencia como ruta homologada.',
      'Sae Fora no ha comprobado el estado de la ruta ni su acceso.'],
  },
}
const syncedRoutes: SyncedRoute[] = [syncedStage, syncedRelation]

const madridDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Madrid', year: 'numeric', month: '2-digit', day: '2-digit' })

type Observation = {
  consoleErrors: BrowserConsoleError[]
  pageErrors: string[]
  failedRequests: string[]
  unsuccessfulResponses: BrowserHTTPResponse[]
  listResponses: { search: string; status: number }[]
  evaluationResponses: number[]
}

// Maps load on opening; the IGN style is answered with a blank one so the
// smoke stays within the deployed site and observes no failed request.
test.beforeEach(({ page }) => serveBlankCartography(page))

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

type ShownCandidate = { start: number; end: number; category: string | null }
type ExpectedDay = { day: string; candidates: ShownCandidate[] }

// The manifest's candidates as the page shows them, grouped by Europe/Madrid
// day in order.
function expectedDays(expected: DetailSmokeCandidate[]): ExpectedDay[] {
  const days = new Map<string, ShownCandidate[]>()
  for (const { start, end, category } of expected) {
    const day = madridDay.format(Date.parse(start))
    days.set(day, [...(days.get(day) ?? []), { start: Date.parse(start), end: Date.parse(end), category }])
  }
  return [...days].map(([day, candidates]) => ({ day, candidates }))
}

// The shown candidates as instants and categories.
async function shownCandidates(page: Page): Promise<ShownCandidate[]> {
  const groups = candidates(page).locator('[data-night-group-toggle]')
  for (const toggle of (await groups.all()).reverse()) {
    if (await toggle.getAttribute('aria-expanded') === 'false') await toggle.press('Enter')
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  }
  return candidates(page).filter({ has: page.locator('[data-candidate-row]') }).evaluateAll((rows) => rows.map((row) => {
    const [start, end] = [...row.querySelectorAll(':scope > button time')].map((time) => Date.parse(time.getAttribute('datetime') ?? ''))
    return { start, end, category: row.getAttribute('data-category') }
  }))
}

const provenance = (page: Page) => page.locator('[data-route-source]')
const routeFacts = (page: Page) => page.locator('[data-route-facts] > dl')
const context = (page: Page) => page.locator('section[aria-labelledby="route-forecast-context-title"]')
const methodology = (page: Page) => page.locator('article > details')
const instants = async (scope: Locator) =>
  (await scope.locator('time').evaluateAll((times) => times.map((time) => time.getAttribute('datetime') ?? ''))).map(Date.parse)

// The facts and provenance of a synced route, with nothing invented: the
// exact terms also prove that no access review is shown.
async function expectSyncedFacts(page: Page, language: 'gl' | 'es', route: SyncedRoute): Promise<void> {
  const langs = (texts: Locator) => texts.evaluateAll((elements) => elements.map((element) => element.getAttribute('lang')))
  const heading = page.locator('h1')
  const description = page.locator('[data-description]')
  await expect(heading).toHaveText(route.name)
  expect(await langs(heading)).toEqual([route.lang[language]])
  await expect(description).toHaveText(route.description)
  expect(await langs(description)).toEqual(route.description.map(() => route.lang[language]))
  await expect(routeFacts(page).locator(':is(dt, dd)')).toHaveText(route.facts[language])
  await expect(provenance(page).locator('dl > :is(dt, dd)')).toHaveText(route.source[language])
  await expect(provenance(page).locator(':scope > p')).toHaveText(route.notices[language])
  expect(await provenance(page).getByRole('link').evaluateAll((links) => (
    links.map((link) => [link.getAttribute('href'), link.textContent?.trim()])
  ))).toEqual(route.links)
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  for (const locale of locales) {
    test(`detail-smoke: ${locale.catalogue} selects the owned route by keyboard and reads, expands and refreshes its real evaluation`, smoke, async ({ page }, testInfo) => {
      const manifest = await ownedManifest()
      const { route, evaluation } = manifest
      const observation = observe(page)
      // The manifest parser guarantees at least two local days.
      const [first, second] = expectedDays(evaluation.candidates) as [ExpectedDay, ExpectedDay]
      const shownName = route.name[locale.language] ?? route.name.gl
      const run = Date.parse(evaluation.forecast.referenceTime)
      const consulted = Date.parse(evaluation.consultedAt)

      await page.goto(`${locale.catalogue}?bbox=${manifest.area}`)
      const link = page.getByRole('main').getByRole('link', { name: shownName })
      await expect(link).toHaveAttribute('href', `${locale.catalogue}${route.id}/`)
      await tabTo(page, link)
      await page.keyboard.press('Enter')

      await expect(page).toHaveURL((url) => url.pathname === `${locale.catalogue}${route.id}/`)
      await expect(summary(page).getByRole('status').first()).toHaveText(locale.loaded)
      await expect(page.locator('h1')).toHaveText(shownName)
      await expect(routeFacts(page)).toContainText(`${route.ascentMeters} m`)
      await expect(summary(page).locator('[data-duration-chip]')).toHaveText(locale.duration)
      expect(await instants(context(page))).toEqual([consulted, run])
      const day = summary(page).getByRole('group', { name: 'Día' })
      await expect(day.getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', first.day)
      expect(await shownCandidates(page)).toEqual(first.candidates)
      const facts = await routeFacts(page).innerText()

      await tabTo(page, day.getByRole('button').nth(1))
      await page.keyboard.press('Enter')
      await expect(day.getByRole('button', { pressed: true })).toBeFocused()
      await expect.poll(() => shownCandidates(page)).toEqual(second.candidates)

      const toggle = summary(page).locator('[data-candidate-row]').first()
      await tabTo(page, toggle)
      await page.keyboard.press('Enter')
      await expect(toggle).toHaveAttribute('aria-pressed', 'true')
      await expect(conditionsPanel(page).locator('[data-indicator]')).toHaveCount(4)
      await tabTo(page, methodology(page).locator(':scope > summary'))
      await page.keyboard.press('Enter')
      await expect(methodology(page)).toHaveJSProperty('open', true)
      await expect(methodology(page).locator('p').first()).toHaveText(locale.applied(evaluation.policyVersion))
      expect(await instants(methodology(page))).toEqual([run])
      expect(await evaluateAxeViolations(testInfo, (await new AxeBuilder({ page }).analyze()).violations)).toEqual([])
      expect(observation.evaluationResponses).toEqual([200])

      const refresh = context(page).getByRole('button', { name: locale.refresh })
      await tabTo(page, refresh)
      await page.keyboard.press('Enter')
      await expect(context(page).getByRole('status')).toHaveText(locale.updated)
      await expect(refresh).toBeFocused()
      expect(observation.evaluationResponses).toEqual([200, 200])
      // The fixed clock and the unchanged promoted run answer the same consultation.
      expect(await instants(context(page))).toEqual([consulted, run])
      await expect(day.getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', second.day)
      expect(await shownCandidates(page)).toEqual(second.candidates)
      expect(await routeFacts(page).innerText()).toBe(facts)

      expect(observation.listResponses).toEqual([{ search: `?limit=100&bbox=${manifest.area}`, status: 200 }])
      expect(observation.pageErrors).toEqual([])
      expect(observation.consoleErrors).toEqual([])
      expect(observation.failedRequests).toEqual([])
      expect(observation.unsuccessfulResponses).toEqual([])
    })

    test(`detail-smoke: ${locale.catalogue} reads the owned synced routes with their provenance and real evaluation`, smoke, async ({ page }, testInfo) => {
      const manifest = await ownedManifest()
      const observation = observe(page)

      for (const route of syncedRoutes) {
        await page.goto(`${locale.catalogue}?bbox=${manifest.area}`)
        await expect(page.getByRole('cell', { name: 'Manual', exact: true })).toHaveCount(1)
        const rows = page.getByRole('main').locator('tbody tr').filter({ hasText: locale.synced })
        await expect(rows).toHaveCount(syncedRoutes.length)
        await expect(page.getByRole('main').locator('tbody tr')).toHaveCount(syncedRoutes.length + 1)
        const link = rows.getByRole('link', { name: route.name })
        await tabTo(page, link)
        await page.keyboard.press('Enter')

        await expect(summary(page).getByRole('status').first()).toHaveText(locale.loaded)
        await expectSyncedFacts(page, locale.language, route)
        await expect(candidates(page).first()).toBeVisible()
        expect(await evaluateAxeViolations(testInfo, (await new AxeBuilder({ page }).analyze()).violations)).toEqual([])
      }

      expect(observation.evaluationResponses).toEqual(syncedRoutes.map(() => 200))
      expect(observation.listResponses.map(({ status }) => status)).toEqual(syncedRoutes.map(() => 200))
      expect(observation.pageErrors).toEqual([])
      expect(observation.consoleErrors).toEqual([])
      expect(observation.failedRequests).toEqual([])
      expect(observation.unsuccessfulResponses).toEqual([])
    })
  }
})
