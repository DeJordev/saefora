/**
 * Minimal Chromium proof of the location browser fixtures: each localized
 * page, at a desktop and a narrow width, confirms one coordinate against a
 * scripted answer and activates the real MapLibre bundle against the local
 * background-only style. It proves fixture wiring, not the coordinate, name
 * or map journeys, tile coverage or the live cartography provider.
 */
import { expect } from '@playwright/test'

import { evaluationAnswer, evaluationRequest } from '../support/location-answers'
import { test } from '../support/location-fixtures'

const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 }, hasTouch: false },
  { name: '375 px', size: { width: 375, height: 812 }, hasTouch: true },
] as const

// Reviewed locale text of the controls and announcements the proof reads.
const locales = [
  {
    code: 'gl',
    path: '/localizacions/',
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    confirm: 'Consultar o punto',
    confirmed: 'Punto consultado: latitude 42.8806, lonxitude -8.5457',
    show: 'Mostrar mapa',
    mapReady: 'Mapa cargado.',
  },
  {
    code: 'es',
    path: '/es/localizaciones/',
    latitude: 'Latitud',
    longitude: 'Longitud',
    confirm: 'Consultar el punto',
    confirmed: 'Punto consultado: latitud 42.8806, longitud -8.5457',
    show: 'Mostrar mapa',
    mapReady: 'Mapa cargado.',
  },
] as const

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size, hasTouch: viewport.hasTouch })

    for (const locale of locales) {
      test(`${locale.code}: ${locale.path} confirms a scripted coordinate and loads only local cartography`, async ({ page, location }) => {
        const request = evaluationRequest()
        location.answerEvaluation(request, evaluationAnswer(request))

        await page.goto(locale.path)
        await expect(page.locator('html')).toHaveAttribute('lang', locale.code)
        await page.getByLabel(locale.latitude, { exact: true }).fill(String(request.latitude))
        await page.getByLabel(locale.longitude, { exact: true }).fill(String(request.longitude))
        await page.getByRole('button', { name: locale.confirm, exact: true }).click()

        await expect(page.locator('[data-confirmed-point]')).toHaveText(locale.confirmed)
        await expect(page.locator('[data-consultation-context]')).toBeVisible()

        await page.getByRole('button', { name: locale.show, exact: true }).click()
        await expect(page.locator('[data-map-canvas] canvas')).toBeVisible()
        await expect(page.getByRole('status').filter({ hasText: locale.mapReady })).toHaveText(locale.mapReady)
        expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
        expect(location.cartography.foreign).toEqual([])
        location.expectClean()
      })
    }
  })
}
