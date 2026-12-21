import type { Page, TestInfo } from '@playwright/test'

import { tabTo } from '../support/catalogue-map-fixtures'
import {
  catalogueSummary, readyAnswer, refreshConsultedAt, refreshedEvaluation, reviewedRoute,
} from '../support/detail-evaluations'
import { candidateButtons, candidates, expect, summary, test } from '../support/detail-fixtures'
import {
  expectPrivateCartography, geolocationCalls, retrackedPublication, routeMap, serveDetailCartography, styleURL,
} from '../support/detail-map-fixtures'
import { scenarioTag } from '../support/scenario'
import { tokens } from './route-detail-evaluation-fixtures.mjs'
import { assertWholeTrack, guardGeolocation, MAPLIBRE_POOL_WORKERS, routePixels } from './route-detail-map-scenarios.mjs'

const ready = { tag: scenarioTag('detail-ready') }
const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 } },
  { name: '320 px', size: { width: 320, height: 800 } },
]

const routeSecrets = [reviewedRoute.id, tokens[reviewedRoute.id], retrackedPublication.publicationToken]

// Reviewed locale text for the map and the route controls it must not disturb.
const locales = [
  {
    catalogue: '/rutas/',
    name: 'Ruta orixinal',
    loaded: 'Ruta cargada.',
    replaced: 'Amósase a versión actual da ruta, que pode diferir da que estaba en pantalla.',
    retry: 'Reintentar mapa',
    mapReady: 'Mapa listo co trazado completo da ruta.',
    mapFailed: 'Non puidemos mostrar o mapa. A información da ruta segue dispoñible nesta páxina.',
    zoomIn: 'Achegar',
    credit: '© Instituto Geográfico Nacional',
    day: 'Día',
    updated: 'Predición actualizada.',
    catalogueLink: 'Volver ao catálogo de rutas',
  },
  {
    catalogue: '/es/rutas/',
    name: 'Ruta original',
    loaded: 'Ruta cargada.',
    replaced: 'Se muestra la versión actual de la ruta, que puede diferir de la que estaba en pantalla.',
    retry: 'Reintentar mapa',
    mapReady: 'Mapa listo con el trazado completo de la ruta.',
    mapFailed: 'No pudimos mostrar el mapa. La información de la ruta sigue disponible en esta página.',
    zoomIn: 'Acercar',
    credit: '© Instituto Geográfico Nacional',
    day: 'Día',
    updated: 'Predicción actualizada.',
    catalogueLink: 'Volver al catálogo de rutas',
  },
] as const

const routeStatus = (page: Page) => page.locator('article > p[role="status"]')
const context = (page: Page) => page.locator('section[aria-labelledby="route-forecast-context-title"]')
const refreshControl = (page: Page) => context(page).getByRole('button')
const methodology = (page: Page) => page.locator('article > details')
const mountedMaps = (page: Page) => page.locator('.maplibregl-map')
const siteHost = (testInfo: TestInfo) => new URL(String(testInfo.project.use.baseURL)).host

/** Facts and map share one row on wide screens and stack, facts first, on narrow ones. */
async function expectOverviewColumns(page: Page, sideBySide: boolean) {
  const facts = await page.locator('[data-route-facts]').boundingBox()
  const map = await routeMap(page).block.boundingBox()
  expect(facts && map, 'facts and map are laid out').toBeTruthy()
  if (sideBySide) {
    expect(map!.x).toBeGreaterThanOrEqual(facts!.x + facts!.width)
    expect(Math.abs(map!.y - facts!.y)).toBeLessThan(2)
  } else {
    expect(map!.y).toBeGreaterThanOrEqual(facts!.y + facts!.height)
  }
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const locale of locales) {
      async function openLoaded(page: Page) {
        await page.goto(`${locale.catalogue}${reviewedRoute.id}/`)
        await expect(routeStatus(page)).toHaveText(locale.loaded)
      }

      async function mapReady(page: Page) {
        await expect(routeMap(page).status).toHaveText(locale.mapReady)
      }

      test(`detail-ready: ${locale.catalogue} loads cartography once on opening and draws the whole track beside the facts, zooming by keyboard`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        const cartography = await serveDetailCartography(page, siteHost(testInfo))
        await guardGeolocation(page)
        await openLoaded(page)
        const { block, control } = routeMap(page)
        await mapReady(page)
        await expect(control).toHaveCount(0)
        await expect(mountedMaps(page)).toHaveCount(1)
        await assertWholeTrack(page)
        await expectOverviewColumns(page, viewport.name === 'desktop')
        await expect(block.locator('[data-map-credit]')).toContainText(locale.credit)
        const beforeZoom = await routePixels(page)
        const initialExtent = Math.hypot(beforeZoom.maxX - beforeZoom.minX, beforeZoom.maxY - beforeZoom.minY)
        await tabTo(page, block.getByRole('button', { name: locale.zoomIn }))
        await page.keyboard.press('Enter')
        await expect(routeMap(page).status).toHaveText(locale.mapReady)
        await expect.poll(async () => {
          const afterZoom = await routePixels(page)
          if (afterZoom.count === 0) return 0
          return Math.hypot(afterZoom.maxX - afterZoom.minX, afterZoom.maxY - afterZoom.minY)
        }, { message: 'keyboard zoom expands the rendered route' }).toBeGreaterThan(initialExtent + 8)
        // The keyboard leaves the map for the route controls after it.
        await tabTo(page, summary(page).getByRole('group', { name: locale.day }).getByRole('button').first())

        // Hovering scrolls the canvas into view, so the wheel is measured from there.
        await block.locator('canvas').hover()
        const before = await page.evaluate(() => window.scrollY)
        await page.mouse.wheel(0, 400)
        await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(before)
        expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
        expect(await geolocationCalls(page)).toBe(0)
        expect(cartography.requests).toEqual([styleURL])
        expectPrivateCartography(cartography, routeSecrets)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} keeps facts, day, conditions, methodology and refresh usable when the map fails, then retries by keyboard`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, { consultedAt: refreshConsultedAt }))
        const cartography = await serveDetailCartography(page, siteHost(testInfo))
        cartography.failStyle = true
        await openLoaded(page)
        const { control, status } = routeMap(page)
        await expect(status).toHaveText(locale.mapFailed)
        await expect(control).toHaveText(locale.retry)
        await expect(control).not.toBeFocused()
        await expect(mountedMaps(page)).toHaveCount(0)
        await expect(page.locator('h1')).toHaveText(locale.name)
        await expect(page.locator('[data-route-facts] > dl')).toBeVisible()
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])

        const day = summary(page).getByRole('group', { name: locale.day })
        await tabTo(page, day.getByRole('button').nth(1))
        await page.keyboard.press('Enter')
        await tabTo(page, candidateButtons(page).first())
        await page.keyboard.press('Enter')
        await expect(candidateButtons(page).first()).toHaveAttribute('aria-pressed', 'true')
        await tabTo(page, methodology(page).locator(':scope > summary'))
        await page.keyboard.press('Enter')
        await expect(methodology(page)).toHaveJSProperty('open', true)
        await tabTo(page, refreshControl(page))
        await page.keyboard.press('Enter')
        await expect(context(page).getByRole('status')).toHaveText(locale.updated)
        await expect(day.getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-06')
        await expect(candidates(page)).toHaveCount(1)

        cartography.failStyle = false
        await control.focus()
        await page.keyboard.press('Enter')
        await expect(status).toHaveText(locale.mapReady)
        await expect(control).toBeFocused()
        await assertWholeTrack(page)
        expect(detail.evaluationRequests).toBe(2)
        expect(cartography.requests).toEqual([styleURL, styleURL])
        expectPrivateCartography(cartography, routeSecrets)
        detail.expectClean({ responses: [{ status: 500, url: styleURL }] })
      })

      test(`detail-ready: ${locale.catalogue} removes the map and its cartography work when leaving for the catalogue`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerList({ limit: '100' }, { items: [catalogueSummary(reviewedRoute)] })
        const cartography = await serveDetailCartography(page, siteHost(testInfo))
        await openLoaded(page)
        await mapReady(page)
        expect(cartography.requests).toEqual([styleURL])

        await tabTo(page, page.getByRole('link', { name: locale.catalogueLink }))
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL((url) => url.pathname === locale.catalogue)
        await expect(page.getByRole('main').getByRole('link', { name: locale.name })).toBeVisible()
        // The catalogue loads its own map; the route's is gone and adds no worker.
        await expect(page.locator('[data-route-map]')).toHaveCount(0)
        await expect(page.locator('[data-catalogue-map] .maplibregl-map')).toHaveCount(1)
        await expect(mountedMaps(page)).toHaveCount(1)
        expect(page.workers().length).toBeLessThanOrEqual(MAPLIBRE_POOL_WORKERS)
        expect(cartography.requests.every((request) => request === styleURL)).toBe(true)
        expectPrivateCartography(cartography, routeSecrets)
      })

      test(`detail-ready: ${locale.catalogue} keeps the map for the same publication and draws the track of a replacement on its own`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, { consultedAt: refreshConsultedAt }))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, {
          consultedAt: refreshConsultedAt, ...retrackedPublication,
        }))
        const cartography = await serveDetailCartography(page, siteHost(testInfo))
        await openLoaded(page)
        await mapReady(page)
        await assertWholeTrack(page)
        const diagonal = await routePixels(page)

        await tabTo(page, refreshControl(page))
        await page.keyboard.press('Enter')
        await expect(context(page).getByRole('status')).toHaveText(locale.updated)
        await expect(mountedMaps(page)).toHaveCount(1)
        await expect(routeMap(page).status).toHaveText(locale.mapReady)

        await page.keyboard.press('Enter')
        await expect(routeStatus(page)).toHaveText(locale.replaced)
        await expect(refreshControl(page)).toBeFocused()
        await mapReady(page)
        await expect(mountedMaps(page)).toHaveCount(1)
        await expect(routeMap(page).control).toHaveCount(0)
        await assertWholeTrack(page)
        const straight = await routePixels(page)
        expect(straight.maxY - straight.minY).toBeLessThan((diagonal.maxY - diagonal.minY) / 4)
        expect(cartography.requests).toEqual([styleURL, styleURL])
        expectPrivateCartography(cartography, routeSecrets)
      })
    }
  })
}
