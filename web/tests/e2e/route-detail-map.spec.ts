import type { Page, TestInfo } from '@playwright/test'

import { tabTo } from '../support/catalogue-map-fixtures'
import {
  catalogueSummary, readyAnswer, refreshConsultedAt, refreshedEvaluation, reviewedRoute,
} from '../support/detail-evaluations'
import { candidates, disclosures, expect, summary, test } from '../support/detail-fixtures'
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
    replaced: 'Ruta cargada coa publicación vixente, que pode non coincidir coa amosada antes.',
    show: 'Mostrar mapa',
    retry: 'Reintentar mapa',
    mapReady: 'Mapa cargado co trazado completo da ruta.',
    mapFailed: 'Non foi posible mostrar o mapa. A información da ruta segue dispoñible nesta páxina.',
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
    replaced: 'Ruta cargada con la publicación vigente, que puede no coincidir con la mostrada antes.',
    show: 'Mostrar mapa',
    retry: 'Reintentar mapa',
    mapReady: 'Mapa cargado con el trazado completo de la ruta.',
    mapFailed: 'No ha sido posible mostrar el mapa. La información de la ruta sigue disponible en esta página.',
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

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const locale of locales) {
      async function openLoaded(page: Page) {
        await page.goto(`${locale.catalogue}${reviewedRoute.id}/`)
        await expect(routeStatus(page)).toHaveText(locale.loaded)
      }

      async function activateMap(page: Page) {
        const { control, status } = routeMap(page)
        await tabTo(page, control)
        await page.keyboard.press('Enter')
        await expect(status).toHaveText(locale.mapReady)
        await expect(control).toBeFocused()
      }

      test(`detail-ready: ${locale.catalogue} loads cartography only on activation and draws the whole track by keyboard`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        const cartography = await serveDetailCartography(page, siteHost(testInfo))
        await guardGeolocation(page)
        await openLoaded(page)
        const { block, control, status } = routeMap(page)
        await expect(control).toHaveText(locale.show)
        // Any attempt leaves the idle state for good, so these hold only without one.
        await expect(status).toHaveText('')
        await expect(control).not.toHaveAttribute('aria-disabled')
        expect(cartography.requests).toEqual([])
        await expect(mountedMaps(page)).toHaveCount(0)

        await activateMap(page)
        await expect(control).toHaveAttribute('aria-disabled', 'true')
        await assertWholeTrack(page)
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
        await tabTo(page, summary(page).getByLabel(locale.day))

        const before = await page.evaluate(() => window.scrollY)
        await block.locator('canvas').hover()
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
        await tabTo(page, control)
        await page.keyboard.press('Enter')
        await expect(status).toHaveText(locale.mapFailed)
        await expect(control).toHaveText(locale.retry)
        await expect(control).toBeFocused()
        await expect(mountedMaps(page)).toHaveCount(0)
        await expect(page.locator('h1')).toHaveText(locale.name)
        await expect(page.locator('article > dl')).toBeVisible()
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])

        const day = summary(page).getByLabel(locale.day)
        await tabTo(page, day)
        await day.selectOption('2026-10-06')
        await tabTo(page, disclosures(page).first().locator(':scope > summary'))
        await page.keyboard.press('Enter')
        await expect(disclosures(page).first()).toHaveJSProperty('open', true)
        await tabTo(page, methodology(page).locator(':scope > summary'))
        await page.keyboard.press('Enter')
        await expect(methodology(page)).toHaveJSProperty('open', true)
        await tabTo(page, refreshControl(page))
        await page.keyboard.press('Enter')
        await expect(context(page).getByRole('status')).toHaveText(locale.updated)
        await expect(day).toHaveValue('2026-10-06')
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
        detail.answerList({ limit: '20' }, { items: [catalogueSummary(reviewedRoute)] })
        const cartography = await serveDetailCartography(page, siteHost(testInfo))
        await openLoaded(page)
        await activateMap(page)

        await tabTo(page, page.getByRole('link', { name: locale.catalogueLink }))
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL((url) => url.pathname === locale.catalogue)
        await expect(page.getByRole('main').getByRole('link', { name: locale.name })).toBeVisible()
        await expect(mountedMaps(page)).toHaveCount(0)
        expect(page.workers().length).toBeLessThanOrEqual(MAPLIBRE_POOL_WORKERS)
        expect(cartography.requests).toEqual([styleURL])
        expectPrivateCartography(cartography, routeSecrets)
      })

      test(`detail-ready: ${locale.catalogue} keeps the map for the same publication and draws the track of a replacement only after activation`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, { consultedAt: refreshConsultedAt }))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, {
          consultedAt: refreshConsultedAt, ...retrackedPublication,
        }))
        const cartography = await serveDetailCartography(page, siteHost(testInfo))
        await openLoaded(page)
        await activateMap(page)
        const diagonal = await routePixels(page)

        await tabTo(page, refreshControl(page))
        await page.keyboard.press('Enter')
        await expect(context(page).getByRole('status')).toHaveText(locale.updated)
        await expect(mountedMaps(page)).toHaveCount(1)
        await expect(routeMap(page).status).toHaveText(locale.mapReady)

        await page.keyboard.press('Enter')
        await expect(routeStatus(page)).toHaveText(locale.replaced)
        await expect(mountedMaps(page)).toHaveCount(0)
        const { control, status } = routeMap(page)
        await expect(control).toHaveText(locale.show)
        await expect(control).not.toHaveAttribute('aria-disabled')
        await expect(status).toHaveText('')
        await expect(refreshControl(page)).toBeFocused()
        expect(cartography.requests).toEqual([styleURL])

        await activateMap(page)
        await assertWholeTrack(page)
        const straight = await routePixels(page)
        expect(straight.maxY - straight.minY).toBeLessThan((diagonal.maxY - diagonal.minY) / 4)
        expect(cartography.requests).toEqual([styleURL, styleURL])
        expectPrivateCartography(cartography, routeSecrets)
      })
    }
  })
}
