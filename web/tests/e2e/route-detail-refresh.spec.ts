import type { Page } from '@playwright/test'

import { tabTo } from '../support/catalogue-map-fixtures'
import {
  catalogueSummary, errorAnswer, interpretedEvaluation, readyAnswer, refreshConsultedAt, refreshedEvaluation, reviewedRoute,
  revisedPublication,
} from '../support/detail-evaluations'
import { candidateButtons, candidates, expect, summary, test } from '../support/detail-fixtures'
import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('detail-ready') }
const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 } },
  { name: '320 px', size: { width: 320, height: 800 } },
]

const OPENING_RUN = interpretedEvaluation.forecast.referenceTime
const REFRESHED_RUN = refreshedEvaluation.forecast.referenceTime

// Reviewed locale text for refresh, replacement, withdrawal and methodology.
const locales = [
  {
    catalogue: '/rutas/',
    name: 'Ruta orixinal',
    revisedName: 'Ruta revisada',
    revisedDescription: 'Segunda revisión.',
    loaded: 'Ruta cargada.',
    replaced: 'Ruta cargada coa publicación vixente, que pode non coincidir coa amosada antes.',
    unavailable: 'Esta ruta non está dispoñible.',
    catalogueLink: 'Volver ao catálogo de rutas',
    day: 'Día',
    refresh: 'Actualizar predición',
    retry: 'Reintentar',
    updating: 'Actualizando a predición. Mentres tanto amósase a consulta anterior.',
    updated: 'Predición actualizada.',
    failed: 'Non foi posible actualizar a predición. Amósase a consulta anterior, coas súas datas. Téntao de novo.',
    consultedLabel: 'Consulta da predición',
    opening: 'luns, 5/10/2026, 09:12 (UTC+02:00)',
    refreshed: 'luns, 5/10/2026, 10:30 (UTC+02:00)',
    runAgeLabel: 'Antigüidade da execución no momento da consulta',
    refreshedAge: '2 h 30 min 0 s',
    applied: 'Esta valoración aplicou a política hiking-v1.',
    limits: [
      'Precipitación da hora anterior < 0,2 mm ≥ 0,2 e < 2 mm ≥ 2 mm',
      'Vento medio < 20 km/h ≥ 20 e < 35 km/h ≥ 35 km/h',
      'Temperatura do aire ≥ 5 e < 25 °C ≥ 0 e < 5 °C, ou ≥ 25 e < 30 °C < 0 ou ≥ 30 °C',
      'Luz diúrna Toda a xanela entre a saída e a posta do sol, extremos incluídos Noutro caso, dentro dos 30 minutos anteriores á saída ou posteriores á posta do sol Fóra desas marxes, ou se a xanela alcanza a seguinte data UTC',
    ],
    allPoints: 'Valórase a xanela completa en todos os puntos de avaliación, sen simular o avance pola ruta.',
    uncertainty: 'Unha categoría favorable non garante o tempo futuro nin certifica que a ruta ou a actividade sexan seguras.',
    access: 'A data de revisión do acceso non garante que hoxe se poida acceder á ruta.',
  },
  {
    catalogue: '/es/rutas/',
    name: 'Ruta original',
    revisedName: 'Ruta revisada',
    revisedDescription: 'Segunda revisión.',
    loaded: 'Ruta cargada.',
    replaced: 'Ruta cargada con la publicación vigente, que puede no coincidir con la mostrada antes.',
    unavailable: 'Esta ruta no está disponible.',
    catalogueLink: 'Volver al catálogo de rutas',
    day: 'Día',
    refresh: 'Actualizar predicción',
    retry: 'Reintentar',
    updating: 'Actualizando la predicción. Mientras tanto se muestra la consulta anterior.',
    updated: 'Predicción actualizada.',
    failed: 'No ha sido posible actualizar la predicción. Se muestra la consulta anterior, con sus fechas. Inténtalo de nuevo.',
    consultedLabel: 'Consulta de la predicción',
    opening: 'lunes, 5/10/2026, 09:12 (UTC+02:00)',
    refreshed: 'lunes, 5/10/2026, 10:30 (UTC+02:00)',
    runAgeLabel: 'Antigüedad de la ejecución en el momento de la consulta',
    refreshedAge: '2 h 30 min 0 s',
    applied: 'Esta valoración aplicó la política hiking-v1.',
    limits: [
      'Precipitación de la hora anterior < 0,2 mm ≥ 0,2 y < 2 mm ≥ 2 mm',
      'Viento medio < 20 km/h ≥ 20 y < 35 km/h ≥ 35 km/h',
      'Temperatura del aire ≥ 5 y < 25 °C ≥ 0 y < 5 °C, o ≥ 25 y < 30 °C < 0 o ≥ 30 °C',
      'Luz diurna Toda la ventana entre la salida y la puesta del sol, extremos incluidos En otro caso, dentro de los 30 minutos anteriores a la salida o posteriores a la puesta del sol Fuera de esos márgenes, o si la ventana alcanza la siguiente fecha UTC',
    ],
    allPoints: 'Se valora la ventana completa en todos los puntos de evaluación, sin simular el avance por la ruta.',
    uncertainty: 'Una categoría favorable no garantiza el tiempo futuro ni certifica que la ruta o la actividad sean seguras.',
    access: 'La fecha de revisión del acceso no garantiza que hoy se pueda acceder a la ruta.',
  },
] as const

const evaluationURL = (page: Page) => new URL(`/api/v1/routes/${reviewedRoute.id}/evaluation`, page.url()).toString()
const routeStatus = (page: Page) => page.locator('article > p[role="status"]')
const routeFacts = (page: Page) => page.locator('[data-route-facts] > dl')
const context = (page: Page) => page.locator('section[aria-labelledby="route-forecast-context-title"]')
const contextStatus = (page: Page) => context(page).getByRole('status')
const control = (page: Page) => context(page).getByRole('button')
const contextValue = (page: Page, label: string) =>
  context(page).locator('dt', { hasText: label }).locator('xpath=following-sibling::dd[1]')
const methodology = (page: Page) => page.locator('article > details')
const explainedRun = (page: Page) => methodology(page).locator('time')

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const locale of locales) {
      async function openLoaded(page: Page) {
        await page.goto(`${locale.catalogue}${reviewedRoute.id}/`)
        await expect(routeStatus(page)).toHaveText(locale.loaded)
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.opening)
      }

      async function refreshByKeyboard(page: Page) {
        await tabTo(page, control(page))
        await page.keyboard.press('Enter')
      }

      test(`detail-ready: ${locale.catalogue} keeps the shown result while a held refresh updates it, without duplicates or polling`, ready, async ({ page, detail }, testInfo) => {
        const hold = detail.hold()
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, { consultedAt: refreshConsultedAt }), hold)
        await page.clock.install()
        await openLoaded(page)
        await expect(control(page)).toHaveText(locale.refresh)
        await tabTo(page, candidateButtons(page).nth(1))
        await page.keyboard.press('Enter')

        await refreshByKeyboard(page)
        await expect(contextStatus(page)).toHaveText(locale.updating)
        await expect(control(page)).toHaveAttribute('aria-disabled', 'true')
        await page.keyboard.press('Enter')
        await page.keyboard.press('Space')
        await expect(control(page)).toBeFocused()
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.opening)
        await expect(candidates(page)).toHaveCount(4)
        await expect(candidateButtons(page).nth(1)).toHaveAttribute('aria-pressed', 'true')
        expect(detail.evaluationRequests).toBe(2)

        hold.release()
        await expect(contextStatus(page)).toHaveText(locale.updated)
        await expect(control(page)).not.toHaveAttribute('aria-disabled')
        await expect(control(page)).toBeFocused()
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.refreshed)
        await expect(contextValue(page, locale.runAgeLabel)).toHaveText(locale.refreshedAge)
        await expect(candidates(page)).toHaveCount(2)
        await expect(candidateButtons(page).nth(1)).toHaveAttribute('aria-pressed', 'false')
        await expect(routeStatus(page)).toHaveText(locale.loaded)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])

        // An hour of page time makes no further consultation.
        await page.clock.runFor('01:00:00')
        expect(detail.evaluationRequests).toBe(2)
      })

      test(`detail-ready: ${locale.catalogue} keeps the accepted day, conditions and methodology after a failed refresh and retries by keyboard`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, errorAnswer(reviewedRoute, 503))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, { consultedAt: refreshConsultedAt }))
        await openLoaded(page)
        const day = summary(page).getByLabel(locale.day)
        await tabTo(page, day)
        await day.selectOption('2026-10-06')
        await expect(day).toBeFocused()
        // The chosen day holds one window, selected on arrival.
        await expect(candidateButtons(page)).toHaveCount(1)
        await tabTo(page, methodology(page).locator(':scope > summary'))
        await page.keyboard.press('Enter')

        await refreshByKeyboard(page)
        await expect(contextStatus(page)).toHaveText(locale.failed)
        await expect(control(page)).toHaveText(locale.retry)
        await expect(control(page)).toBeFocused()
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.opening)
        await expect(day).toHaveValue('2026-10-06')
        await expect(candidateButtons(page).first()).toHaveAttribute('aria-pressed', 'true')
        await expect(methodology(page)).toHaveJSProperty('open', true)
        await expect(explainedRun(page)).toHaveAttribute('datetime', OPENING_RUN)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])

        await page.keyboard.press('Enter')
        await expect(contextStatus(page)).toHaveText(locale.updated)
        await expect(control(page)).toHaveText(locale.refresh)
        await expect(control(page)).toBeFocused()
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.refreshed)
        await expect(day).toHaveValue('2026-10-06')
        await expect(candidateButtons(page).first()).toHaveAttribute('aria-pressed', 'true')
        await expect(methodology(page)).toHaveJSProperty('open', false)
        await expect(explainedRun(page)).toHaveAttribute('datetime', REFRESHED_RUN)
        expect(detail.evaluationRequests).toBe(3)
        detail.expectClean({ responses: [{ status: 503, url: evaluationURL(page) }] })
      })

      test(`detail-ready: ${locale.catalogue} replaces route facts and evaluation together when a refresh finds a new publication`, ready, async ({ page, detail }, testInfo) => {
        const hold = detail.hold()
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, {
          consultedAt: refreshConsultedAt, ...revisedPublication,
        }), hold)
        await openLoaded(page)

        await refreshByKeyboard(page)
        await expect(contextStatus(page)).toHaveText(locale.updating)
        await expect(page.locator('h1')).toHaveText(locale.name)
        await expect(routeFacts(page)).toContainText('8,4 km')
        await expect(candidates(page)).toHaveCount(4)

        hold.release()
        await expect(routeStatus(page)).toHaveText(locale.replaced)
        await expect(page.locator('h1')).toHaveText(locale.revisedName)
        await expect(page.locator('[data-description]')).toHaveText(locale.revisedDescription)
        await expect(routeFacts(page)).toContainText('9,1 km')
        await expect(routeFacts(page)).toContainText('405 m')
        await expect(routeFacts(page)).not.toContainText('8,4 km')
        await expect(page).toHaveTitle(new RegExp(locale.revisedName))
        await expect(candidates(page)).toHaveCount(2)
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.refreshed)
        await expect(contextStatus(page)).toHaveText(locale.updated)
        await expect(control(page)).toBeFocused()
        await expect(page.locator('main')).not.toContainText(locale.name)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} removes facts and results and focuses the unavailable status when a refresh finds the route withdrawn`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, errorAnswer(reviewedRoute, 404))
        await openLoaded(page)

        await refreshByKeyboard(page)
        await expect(routeStatus(page)).toHaveText(locale.unavailable)
        await expect(routeStatus(page)).toBeFocused()
        await expect(page.locator('[data-route-facts] > dl, article section, article > details, [data-description]')).toHaveCount(0)
        await expect(page.locator('main')).not.toContainText(locale.name)
        await expect(page.getByRole('link', { name: locale.catalogueLink })).toHaveAttribute('href', locale.catalogue)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
        detail.expectClean({ responses: [{ status: 404, url: evaluationURL(page) }] })
      })

      test(`detail-ready: ${locale.catalogue} keeps focus where the visitor moved it when a held refresh finds the route withdrawn`, ready, async ({ page, detail }) => {
        const hold = detail.hold()
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, errorAnswer(reviewedRoute, 404), hold)
        await openLoaded(page)

        await refreshByKeyboard(page)
        await expect(contextStatus(page)).toHaveText(locale.updating)
        const link = page.getByRole('link', { name: locale.catalogueLink })
        await link.focus()
        hold.release()
        await expect(routeStatus(page)).toHaveText(locale.unavailable)
        await expect(link).toBeFocused()
        detail.expectClean({ responses: [{ status: 404, url: evaluationURL(page) }] })
      })

      test(`detail-ready: ${locale.catalogue} explains the applied policy by keyboard without consulting again`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        await openLoaded(page)
        const toggle = methodology(page).locator(':scope > summary')
        await expect(methodology(page)).toHaveJSProperty('open', false)

        await tabTo(page, toggle)
        expect(await toggle.evaluate((element) => getComputedStyle(element).outlineStyle)).not.toBe('none')
        await page.keyboard.press('Enter')
        await expect(toggle).toBeFocused()
        await expect(methodology(page).locator('p').first()).toHaveText(locale.applied)
        const rows = methodology(page).locator('tbody tr')
        expect(await rows.evaluateAll((items) => items.map((row) => (row as HTMLElement).innerText.replace(/\s+/g, ' ').trim())))
          .toEqual([...locale.limits])
        await expect(methodology(page).locator('dd').first()).toHaveText('MeteoGalicia (MeteoSIX)')
        await expect(explainedRun(page)).toHaveAttribute('datetime', OPENING_RUN)
        await expect(methodology(page)).toContainText(locale.allPoints)
        await expect(methodology(page)).toContainText(locale.uncertainty)
        await expect(methodology(page)).toContainText(locale.access)

        const region = methodology(page).locator('[role="region"]')
        await expect(region.locator('td')).toHaveCount(12)
        expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])

        await page.keyboard.press('Space')
        await expect(methodology(page)).toHaveJSProperty('open', false)
        await page.keyboard.press('Space')
        await expect(methodology(page)).toHaveJSProperty('open', true)
        expect(detail.evaluationRequests).toBe(1)
      })

      test(`detail-ready: ${locale.catalogue} ignores an obsolete refresh after leaving for the catalogue`, ready, async ({ page, detail }) => {
        const hold = detail.hold()
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, refreshedEvaluation, {
          consultedAt: refreshConsultedAt, ...revisedPublication,
        }), hold)
        detail.answerList({ limit: '20' }, { items: [catalogueSummary(reviewedRoute)] })
        await openLoaded(page)

        await refreshByKeyboard(page)
        await expect(contextStatus(page)).toHaveText(locale.updating)
        const abandoned = evaluationURL(page)
        await tabTo(page, page.getByRole('link', { name: locale.catalogueLink }))
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL((url) => url.pathname === locale.catalogue)
        const card = page.getByRole('main').getByRole('link', { name: locale.name })
        await expect(card).toBeVisible()

        hold.release()
        await expect(page.getByText(locale.updated)).toHaveCount(0)
        await expect(page.getByText(locale.revisedName)).toHaveCount(0)
        await expect(card).toBeVisible()
        detail.expectClean({ abortedRequests: [abandoned] })
      })
    }
  })
}
