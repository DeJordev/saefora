import type { Page } from '@playwright/test'

import { tabTo } from '../support/catalogue-map-fixtures'
import {
  catalogueSummary, errorAnswer, overLimitRoute, readyAnswer, reviewedRoute, stateEvaluations,
} from '../support/detail-evaluations'
import { candidateButtons, candidates, conditionsPanel, expect, summary, test } from '../support/detail-fixtures'
import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('detail-ready') }
const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 } },
  { name: '320 px', size: { width: 320, height: 800 } },
]

// A route id the release never generated, so the guard answers 404.
const unpublishedId = '00000000-0000-4000-8000-0000000000ff'

// Reviewed locale text for the availability and failure states.
const locales = [
  {
    catalogue: '/rutas/',
    title: 'Ruta de sendeirismo',
    reviewedName: 'Ruta orixinal',
    overLimitName: 'Travesía longa',
    unsupportedDuration: 'Só se valoran rutas de ata 12 h redondeadas; esta ruta non se valora nin se acurta.',
    overLimitFacts: ['Duración prevista', '12 h 40 min', 'Distancia', '8,4 km', 'Desnivel positivo', '312 m', 'Última revisión do acceso', '5/9/2026', 'Autoría e fonte', 'Trazado de proba, CC BY 4.0'],
    overLimitDuration: 'Tramos de 13 h (ruta de 12 h 40 min)',
    loading: 'Consultando a predición.',
    loaded: 'Valoración lista.',
    noPromotedRun: 'Non hai ningunha predición dispoñible neste momento.',
    noHorizon: 'A predición dispoñible xa non cobre horas futuras.',
    insufficientHorizon: 'A predición non cobre aínda a duración completa da ruta.',
    temporaryFailure: 'Non puidemos valorar a predición agora. Téntao de novo.',
    noFavourable: 'Ningún tramo sae favorable; amósanse todos coa súa categoría.',
    routeError: 'Non puidemos cargar a ruta. Téntao de novo.',
    unavailable: 'Esta ruta non está dispoñible.',
    retry: 'Reintentar',
    refresh: 'Actualizar predición',
    catalogueLink: 'Volver ao catálogo de rutas',
    contextNoRun: 'Esta consulta non usou ningunha predición do modelo.',
    consultedLabel: 'Consultada',
    consulted: 'luns, 5/10/2026, 09:12 (UTC+02:00)',
    runAgeLabel: 'Antigüidade na consulta',
    staleAge: '25 h 0 min 0 s',
    staleWarning: 'Predición antiga: leva 24 h 0 min 0 s sen actualizarse e xa debería haber unha máis recente.',
    absence: 'Punto 2, 14:00: a fonte non enviou este dato',
  },
  {
    catalogue: '/es/rutas/',
    title: 'Ruta de senderismo',
    reviewedName: 'Ruta original',
    overLimitName: 'Travesía larga',
    unsupportedDuration: 'Solo se valoran rutas de hasta 12 h redondeadas; esta ruta no se valora ni se acorta.',
    overLimitFacts: ['Duración prevista', '12 h 40 min', 'Distancia', '8,4 km', 'Desnivel positivo', '312 m', 'Última revisión del acceso', '5/9/2026', 'Autoría y fuente', 'Trazado de proba, CC BY 4.0'],
    overLimitDuration: 'Tramos de 13 h (ruta de 12 h 40 min)',
    loading: 'Consultando la predicción.',
    loaded: 'Valoración lista.',
    noPromotedRun: 'No hay ninguna predicción disponible en este momento.',
    noHorizon: 'La predicción disponible ya no cubre horas futuras.',
    insufficientHorizon: 'La predicción no cubre aún la duración completa de la ruta.',
    temporaryFailure: 'No pudimos valorar la predicción ahora. Inténtalo de nuevo.',
    noFavourable: 'Ningún tramo sale favorable; se muestran todos con su categoría.',
    routeError: 'No pudimos cargar la ruta. Inténtalo de nuevo.',
    unavailable: 'Esta ruta no está disponible.',
    retry: 'Reintentar',
    refresh: 'Actualizar predicción',
    catalogueLink: 'Volver al catálogo de rutas',
    contextNoRun: 'Esta consulta no usó ninguna predicción del modelo.',
    consultedLabel: 'Consultada',
    consulted: 'lunes, 5/10/2026, 09:12 (UTC+02:00)',
    runAgeLabel: 'Antigüedad en la consulta',
    staleAge: '25 h 0 min 0 s',
    staleWarning: 'Predicción antigua: lleva 24 h 0 min 0 s sin actualizarse y ya debería haber una más reciente.',
    absence: 'Punto 2, 14:00: la fuente no envió este dato',
  },
] as const

const detailPath = (catalogue: string, id: string) => `${catalogue}${id}/`
const evaluationURL = (page: Page) => new URL(`/api/v1/routes/${reviewedRoute.id}/evaluation`, page.url()).toString()
const routeStatus = (page: Page) => page.locator('article > p[role="status"]')
const routeFacts = (page: Page) => page.locator('[data-route-facts] > dl')
const summaryStatus = (page: Page) => summary(page).getByRole('status').first()
const context = (page: Page) => page.locator('section[aria-labelledby="route-forecast-context-title"]')
const contextValue = (page: Page, label: string) =>
  context(page).locator('dt', { hasText: label }).locator('xpath=following-sibling::dd[1]')
const categories = (page: Page) => candidates(page).evaluateAll((rows) => rows.map((row) => row.getAttribute('data-category')))

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const locale of locales) {
      const open = (page: Page) => page.goto(detailPath(locale.catalogue, reviewedRoute.id))

      // A recognized outcome without windows explains itself and offers no
      // candidate, day or retry, while facts and a manual refresh remain.
      async function expectNoWindows(page: Page, message: string) {
        await expect(summaryStatus(page)).toHaveText(message)
        await expect(summary(page).locator('ol, [data-day-pill], button')).toHaveCount(0)
        await expect(routeFacts(page)).toBeVisible()
        await expect(context(page).getByRole('button', { name: locale.refresh })).toBeVisible()
      }

      test(`detail-ready: ${locale.catalogue} explains a forecast without a promoted run`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.noPromotedRun))
        await open(page)
        await expectNoWindows(page, locale.noPromotedRun)
        await expect(context(page)).toContainText(locale.contextNoRun)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} explains a forecast without a future horizon`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.noHorizon))
        await open(page)
        await expectNoWindows(page, locale.noHorizon)
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.consulted)
      })

      test(`detail-ready: ${locale.catalogue} explains a horizon shorter than the route`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.insufficientHorizon))
        await open(page)
        await expectNoWindows(page, locale.insufficientHorizon)
      })

      test(`detail-ready: ${locale.catalogue} keeps the facts of a route above the evaluation limit without a shorter substitute`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(overLimitRoute.id, readyAnswer(overLimitRoute, stateEvaluations.unsupportedDuration))
        await page.goto(detailPath(locale.catalogue, overLimitRoute.id))
        await expect(summaryStatus(page)).toHaveText(locale.unsupportedDuration)
        await expect(page.locator('h1')).toHaveText(locale.overLimitName)
        await expect(page.locator('[data-route-facts] dl :is(dt, dd)')).toHaveText([...locale.overLimitFacts])
        await expect(summary(page).locator('[data-duration-chip]')).toHaveText(locale.overLimitDuration)
        await expect(summary(page).locator('ol, [data-day-pill], button')).toHaveCount(0)
        expect(detail.evaluationRequests).toBe(1)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} recovers from a temporary evaluation failure by keyboard retry`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.temporaryFailure))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

        await open(page)
        await expect(summaryStatus(page)).toHaveText(locale.temporaryFailure)
        await expect(context(page).getByRole('button')).toHaveCount(0)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
        const retry = summary(page).getByRole('button', { name: locale.retry })
        await tabTo(page, retry)
        await page.keyboard.press('Enter')

        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        await expect(summary(page).locator('h2')).toBeFocused()
        await expect(candidates(page)).toHaveCount(4)
        expect(detail.evaluationRequests).toBe(2)
      })

      test(`detail-ready: ${locale.catalogue} shows every candidate when none is favourable`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.noFavourable))
        await open(page)
        await expect(summary(page)).toContainText(locale.noFavourable)
        await expect(candidates(page)).toHaveCount(3)
        expect(await categories(page)).toEqual(['mixed', 'unfavorable', 'incomplete'])
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} keeps the categories, run, consultation, warning and absences of an old partial run`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.oldPartial))
        await open(page)
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        expect(await categories(page)).toEqual(['favorable', 'incomplete'])
        await expect(contextValue(page, locale.consultedLabel)).toHaveText(locale.consulted)
        await expect(contextValue(page, locale.runAgeLabel)).toHaveText(locale.staleAge)
        await expect(context(page).locator('[data-run-warning]')).toHaveText([locale.staleWarning])

        await tabTo(page, candidateButtons(page).nth(1))
        await page.keyboard.press('Enter')
        await expect(conditionsPanel(page).locator('[data-indicator="precipitation"]')).toContainText(locale.absence)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} recovers from a failed opening consultation by keyboard retry`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, errorAnswer(reviewedRoute, 503))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

        await open(page)
        await expect(routeStatus(page)).toHaveText(locale.routeError)
        await expect(routeFacts(page)).toHaveCount(0)
        await expect(summary(page)).toHaveCount(0)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
        const retry = page.getByRole('button', { name: locale.retry, exact: true })
        await tabTo(page, retry)
        await page.keyboard.press('Enter')

        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        await expect(page.locator('h1')).toBeFocused()
        await expect(page.locator('h1')).toHaveText(locale.reviewedName)
        await expect(routeFacts(page)).toBeVisible()
        detail.expectClean({ responses: [{ status: 503, url: evaluationURL(page) }] })
      })

      test(`detail-ready: ${locale.catalogue} shows a route withdrawn after generation as generic and unavailable`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, errorAnswer(reviewedRoute, 404))

        await open(page)
        await expect(routeStatus(page)).toHaveText(locale.unavailable)
        await expect(page.locator('h1')).toHaveText(locale.title)
        await expect(page.locator('[data-route-facts] > dl, article section, [data-description]')).toHaveCount(0)
        await expect(page.locator('main')).not.toContainText(locale.reviewedName)
        await expect(page).not.toHaveTitle(new RegExp(locale.reviewedName))
        await expect(page.getByRole('link', { name: locale.catalogueLink })).toHaveAttribute('href', locale.catalogue)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
        detail.expectClean({ responses: [{ status: 404, url: evaluationURL(page) }] })
      })

      test(`detail-ready: ${locale.catalogue} answers an unpublished route with the generic page and its catalogue link`, ready, async ({ page, detail }, testInfo) => {
        const answer = await page.goto(detailPath(locale.catalogue, unpublishedId))
        expect(answer?.status()).toBe(404)
        await expect(page.locator('h1')).toHaveText(locale.unavailable)
        const link = page.getByRole('link', { name: locale.catalogueLink })
        await expect(link).toHaveAttribute('href', locale.catalogue)
        await tabTo(page, link)
        expect(detail.evaluationRequests).toBe(0)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
        detail.expectClean({ responses: [{ status: 404, url: page.url() }] })
      })

      test(`detail-ready: ${locale.catalogue} abandons a held consultation when leaving for the catalogue`, ready, async ({ page, detail }) => {
        const hold = detail.hold()
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute), hold)
        detail.answerList({ limit: '100' }, { items: [catalogueSummary(reviewedRoute)] })

        await open(page)
        await expect(summaryStatus(page)).toHaveText(locale.loading)
        const abandoned = evaluationURL(page)
        await tabTo(page, page.getByRole('link', { name: locale.catalogueLink }))
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL((url) => url.pathname === locale.catalogue)
        await expect(page.getByRole('main').getByRole('link', { name: locale.reviewedName })).toBeVisible()

        hold.release()
        await expect(page.getByText(locale.loaded)).toHaveCount(0)
        await expect(page.locator('h1')).not.toHaveText(locale.reviewedName)
        detail.expectClean({ abortedRequests: [abandoned] })
      })
    }
  })
}
