import type { Page } from '@playwright/test'

import { FORECAST_SENTINELS } from './route-detail-evaluation-fixtures.mjs'
import { tabTo } from '../support/catalogue-map-fixtures'
import { catalogueSummary, galicianOnlyRoute, readyAnswer, reviewedRoute } from '../support/detail-evaluations'
import { candidateButtons, candidates, conditionsPanel, expect, selection, summary, test } from '../support/detail-fixtures'
import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('detail-ready') }
const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 } },
  { name: '320 px', size: { width: 320, height: 800 } },
]

// Reviewed locale text and the fixtures' formatted facts and windows.
const locales = [
  {
    language: 'gl',
    other: 'es',
    catalogue: '/rutas/',
    otherCatalogue: '/es/rutas/',
    reviewedName: 'Ruta orixinal',
    reviewedDescription: 'Primeira revisión.',
    facts: ['Duración prevista', '3 h 40 min', 'Distancia', '8,4 km', 'Desnivel positivo', '312 m',
      'Última revisión do acceso', '5/9/2026', 'Autoría e fonte', 'Trazado de proba, CC BY 4.0'],
    accessNote: 'Última revisión rexistrada do acceso; non garante que hoxe se poida pasar nin que a ruta sexa segura.',
    methodology: 'Como valoramos as condicións',
    loading: 'Consultando a predición.',
    loaded: 'Valoración lista.',
    duration: 'Tramos de 4 h (ruta de 3 h 40 min)',
    days: ['luns, 5/10/2026', 'martes, 6/10/2026'],
    secondDay: 'martes, 6/10/2026: 1 tramo.',
    rows: [
      '10:00–14:00 Favorable',
      '11:00–15:00 Mixta Factor limitante: vento',
      '12:00–16:00 Desfavorable Factor limitante: precipitación',
      '13:00–17:00 Valoración incompleta',
    ],
    panelFor: 'Condicións do tramo luns, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
    indicatorList: 'Indicadores de condición',
    windWorst: 'ás 13:00 · punto 2',
    snowReading: 'Cota de 900 m',
    snowWarning: 'Punto 2, 12:00: cota de neve preto do punto, mínima de 900 m',
    windLimit: 'Vento de 38 km/h ás 14:00 (punto 1)',
    rainLimit: 'Chuvia prevista de 6,2 mm/h ás 15:00 (punto 3)',
    incompletePrecipitation: 'Valoración incompleta: faltan datos para asignar categoría',
    absence: 'Punto 2, 14:00: a fonte non enviou este dato',
    snowAbsence: 'Punto 1, 15:00: falta o dato',
  },
  {
    language: 'es',
    other: 'gl',
    catalogue: '/es/rutas/',
    otherCatalogue: '/rutas/',
    reviewedName: 'Ruta original',
    reviewedDescription: 'Primera revisión.',
    facts: ['Duración prevista', '3 h 40 min', 'Distancia', '8,4 km', 'Desnivel positivo', '312 m',
      'Última revisión del acceso', '5/9/2026', 'Autoría y fuente', 'Trazado de proba, CC BY 4.0'],
    accessNote: 'Última revisión registrada del acceso; no garantiza que hoy se pueda pasar ni que la ruta sea segura.',
    methodology: 'Cómo valoramos las condiciones',
    loading: 'Consultando la predicción.',
    loaded: 'Valoración lista.',
    duration: 'Tramos de 4 h (ruta de 3 h 40 min)',
    days: ['lunes, 5/10/2026', 'martes, 6/10/2026'],
    secondDay: 'martes, 6/10/2026: 1 tramo.',
    rows: [
      '10:00–14:00 Favorable',
      '11:00–15:00 Mixta Factor limitante: viento',
      '12:00–16:00 Desfavorable Factor limitante: precipitación',
      '13:00–17:00 Valoración incompleta',
    ],
    panelFor: 'Condiciones del tramo lunes, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
    indicatorList: 'Indicadores de condición',
    windWorst: 'a las 13:00 · punto 2',
    snowReading: 'Cota de 900 m',
    snowWarning: 'Punto 2, 12:00: cota de nieve cerca del punto, mínima de 900 m',
    windLimit: 'Viento de 38 km/h a las 14:00 (punto 1)',
    rainLimit: 'Lluvia prevista de 6,2 mm/h a las 15:00 (punto 3)',
    incompletePrecipitation: 'Valoración incompleta: faltan datos para asignar categoría',
    absence: 'Punto 2, 14:00: la fuente no envió este dato',
    snowAbsence: 'Punto 1, 15:00: falta el dato',
  },
] as const

const categoryOrder = ['favorable', 'mixed', 'unfavorable', 'incomplete']
const indicatorOrder = ['precipitation', 'wind', 'temperature', 'daylight']
const firstDayStarts = ['2026-10-05T08:00:00Z', '2026-10-05T09:00:00Z', '2026-10-05T10:00:00Z', '2026-10-05T11:00:00Z']

const detailPath = (catalogue: string, route: { id: string }) => `${catalogue}${route.id}/`
const routeFacts = (page: Page) => page.locator('[data-route-facts] dl :is(dt, dd)')
const durationFacts = (page: Page) => summary(page).locator('[data-duration-chip]')
const summaryStatus = (page: Page) => summary(page).getByRole('status').first()

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow, 'horizontal page overflow').toBeLessThanOrEqual(0)
}

async function expectFallbackLanguage(page: Page, language: 'gl' | 'es') {
  for (const element of [page.locator('h1'), page.locator('[data-description]')]) {
    if (language === 'es') {
      await expect(element).toHaveAttribute('lang', 'gl')
    } else {
      await expect(element).not.toHaveAttribute('lang')
    }
  }
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const locale of locales) {
      test(`detail-ready: ${locale.catalogue} opens one route from its catalogue link and its direct URL`, ready, async ({ page, detail }, testInfo) => {
        detail.answerList({ limit: '100' }, { items: [catalogueSummary(reviewedRoute)] })
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerEvaluation(galicianOnlyRoute.id, readyAnswer(galicianOnlyRoute))

        await page.goto(locale.catalogue)
        const link = page.getByRole('main').getByRole('link', { name: locale.reviewedName })
        await tabTo(page, link)
        await page.keyboard.press('Enter')
        // The page later records the shown day in the query, so only the path identifies the route.
        await expect(page).toHaveURL((url) => url.pathname === detailPath(locale.catalogue, reviewedRoute))
        await expect(page.locator('h1')).toHaveText(locale.reviewedName)
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        const followed = await routeFacts(page).allInnerTexts()

        await page.goto(detailPath(locale.catalogue, reviewedRoute))
        await expect(page.locator('h1')).toHaveText(locale.reviewedName)
        await expect(page.locator('html')).toHaveAttribute('lang', locale.language)
        await expect(page.locator('h1')).not.toHaveAttribute('lang')
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        expect(await routeFacts(page).allInnerTexts()).toEqual(followed)
        await expect(routeFacts(page)).toHaveText([...locale.facts])

        await page.goto(detailPath(locale.catalogue, galicianOnlyRoute))
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        await expect(page.locator('h1')).toHaveText(galicianOnlyRoute.name.gl)
        await expectFallbackLanguage(page, locale.language)
        expect(detail.evaluationRequests).toBe(3)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} serves facts and methodology without JavaScript, marked with their language`, ready, async ({ browser }, testInfo) => {
        const context = await browser.newContext({ javaScriptEnabled: false, viewport: viewport.size, baseURL: testInfo.project.use.baseURL })
        const page = await context.newPage()
        try {
          await page.goto(`${detailPath(locale.catalogue, reviewedRoute)}?dia=2026-10-06`)
          await expect(page.locator('html')).toHaveAttribute('lang', locale.language)
          await expect(page.locator('h1')).toHaveText(locale.reviewedName)
          await expect(page.locator('h1')).not.toHaveAttribute('lang')
          await expect(page.locator('[data-description]')).toHaveText(locale.reviewedDescription)
          await expect(routeFacts(page)).toHaveText([...locale.facts])
          await expect(page.getByText(locale.accessNote)).toBeVisible()
          await expect(page.locator('details > summary', { hasText: locale.methodology })).toBeVisible()
          await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', `https://saefora.com${detailPath(locale.catalogue, reviewedRoute)}`)
          const alternate = page.locator(`link[rel="alternate"][hreflang="${locale.other}"]`)
          await expect(alternate).toHaveAttribute('href', `https://saefora.com${detailPath(locale.otherCatalogue, reviewedRoute)}`)
          await expect(summary(page).locator('ol, [data-day-pill], [data-duration-chip], dl')).toHaveCount(0)
          const html = await page.content()
          expect(FORECAST_SENTINELS.filter((sentinel) => html.includes(sentinel)), 'forecast data in static HTML').toEqual([])

          await page.goto(detailPath(locale.catalogue, galicianOnlyRoute))
          await expectFallbackLanguage(page, locale.language)
          await expect(page.locator('h1')).toHaveText(galicianOnlyRoute.name.gl)
        } finally {
          await context.close()
        }
      })

      test(`detail-ready: ${locale.catalogue} shows route facts while the evaluation loads`, ready, async ({ page, detail }, testInfo) => {
        const hold = detail.hold()
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute), hold)

        await page.goto(detailPath(locale.catalogue, reviewedRoute))
        await expect(summaryStatus(page)).toHaveText(locale.loading)
        await expect(routeFacts(page)).toHaveText([...locale.facts])
        await expect(page.getByText(locale.accessNote)).toBeVisible()
        await expect(summary(page).locator('ol, [data-day-pill], [data-duration-chip], dl')).toHaveCount(0)

        hold.release()
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        await expect(durationFacts(page)).toHaveText(locale.duration)
        await expect(routeFacts(page)).toHaveText([...locale.facts])
        await expectNoHorizontalOverflow(page)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} presents every candidate category chronologically with only supplied limits`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

        await page.goto(detailPath(locale.catalogue, reviewedRoute))
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        await expect(summary(page).getByRole('group', { name: 'Día' }).getByRole('button')).toHaveText([...locale.days])
        await expect(candidateButtons(page)).toHaveText([...locale.rows])
        expect(await candidates(page).evaluateAll((rows) => rows.map((row) => row.getAttribute('data-category')))).toEqual(categoryOrder)
        expect(await candidateButtons(page).locator('time:first-child').evaluateAll((times) => times.map((time) => time.getAttribute('datetime'))))
          .toEqual(firstDayStarts)
        await expect.poll(() => selection(page)).toEqual([true, false, false, false])
        await expect(conditionsPanel(page)).toHaveCount(1)
        await expect(conditionsPanel(page)).toHaveAttribute('aria-label', locale.panelFor)
        expect(await conditionsPanel(page).locator('[data-indicator]').evaluateAll((items) => items.map((item) => item.getAttribute('data-indicator'))))
          .toEqual(indicatorOrder)
        await expect(conditionsPanel(page).locator('[data-principal]')).toHaveCount(0)
        await expect(summary(page).locator('[data-timeline-bar][aria-checked="true"]')).toHaveCount(1)
        // Each solar time reads on one line, never broken between digits.
        expect(await conditionsPanel(page).locator('[data-indicator="daylight"] div time').evaluateAll((times) => times.map((time) => {
          const range = document.createRange()
          range.selectNodeContents(time)
          return range.getClientRects().length
        }))).toEqual([1, 1])
        await expectNoHorizontalOverflow(page)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} selects candidate conditions by keyboard without consulting again`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

        await page.goto(detailPath(locale.catalogue, reviewedRoute))
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        const rows = candidateButtons(page)

        const favourable = conditionsPanel(page)
        const wind = favourable.locator('[data-indicator="wind"]')
        await expect(wind).toContainText('12 km/h')
        await expect(wind).toContainText('dirección 225°')
        await expect(wind).toContainText(locale.windWorst)
        await expect(favourable.locator('[data-snow]')).toContainText(locale.snowReading)
        await expect(favourable.locator('[data-snow]')).toContainText(locale.snowWarning)
        await expect(favourable.getByRole('list', { name: locale.indicatorList })).not.toContainText(locale.snowWarning)

        await tabTo(page, rows.nth(2))
        await page.keyboard.press('Enter')
        await expect(rows.nth(2)).toBeFocused()
        await expect(conditionsPanel(page).locator('[data-principal]')).toHaveText(locale.rainLimit)
        // The five-point snow matrix scrolls inside its panel, never the page.
        await conditionsPanel(page).locator('[data-snow] summary').click()
        await expect(conditionsPanel(page).locator('[data-snow] thead th')).toHaveCount(6)
        await expectNoHorizontalOverflow(page)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
        await rows.nth(2).focus()
        await tabTo(page, rows.nth(3))
        await page.keyboard.press('Space')
        await expect.poll(() => selection(page)).toEqual([false, false, false, true])
        const incomplete = conditionsPanel(page)
        await expect(incomplete.locator('[data-panel-summary]')).toContainText(locale.incompletePrecipitation)
        const precipitation = incomplete.locator('[data-indicator="precipitation"]')
        await expect(precipitation).toContainText('Precipitación')
        await expect(precipitation).toContainText('Valoración incompleta')
        await expect(incomplete.locator('[data-indicator="precipitation"]')).toContainText(locale.absence)
        await expect(incomplete.locator('[data-snow]')).toContainText(locale.snowAbsence)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])

        const bars = summary(page).locator('[data-timeline-bar]')
        // The timeline precedes the list and keeps one tab stop: its selected bar.
        for (let presses = 0; presses < 5 && !(await bars.nth(3).evaluate((bar) => bar === document.activeElement)); presses++) {
          await page.keyboard.press('Shift+Tab')
        }
        await expect(bars.nth(3)).toBeFocused()
        await page.keyboard.press('ArrowLeft')
        await page.keyboard.press('ArrowLeft')
        await expect(bars.nth(1)).toBeFocused()
        await expect(bars.nth(1)).toHaveAttribute('aria-checked', 'true')
        await expect(conditionsPanel(page).locator('[data-principal]')).toHaveText(locale.windLimit)
        await expect.poll(() => selection(page)).toEqual([false, true, false, false])

        const day = summary(page).getByRole('group', { name: 'Día' })
        await tabTo(page, day.getByRole('button').nth(1))
        await page.keyboard.press('Enter')
        await expect(day.getByRole('button', { pressed: true })).toBeFocused()
        await expect(summary(page).locator('[data-day-status]')).toHaveText(locale.secondDay)
        await expect.poll(() => selection(page)).toEqual([true])
        await day.getByRole('button').first().press('Enter')
        await expect(candidates(page)).toHaveCount(4)
        await expect.poll(() => selection(page)).toEqual([true, false, false, false])
        expect(detail.evaluationRequests).toBe(1)
      })
    }
  })
}
