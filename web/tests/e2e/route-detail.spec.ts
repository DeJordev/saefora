import type { Page } from '@playwright/test'

import { FORECAST_SENTINELS } from './route-detail-evaluation-fixtures.mjs'
import { tabTo } from '../support/catalogue-map-fixtures'
import { catalogueSummary, galicianOnlyRoute, readyAnswer, reviewedRoute } from '../support/detail-evaluations'
import { candidates, disclosures, expect, summary, test } from '../support/detail-fixtures'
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
    accessNote: 'É a data da última revisión rexistrada do acceso; non garante que hoxe se poida acceder nin que a ruta sexa segura.',
    methodology: 'Como valoramos as condicións',
    loading: 'Consultando a valoración meteorolóxica.',
    loaded: 'Valoración meteorolóxica cargada.',
    durations: ['Duración prevista', '3 h 40 min', 'Duración valorada (redondeada á hora superior)', '4 h'],
    days: ['luns, 5/10/2026', 'martes, 6/10/2026'],
    secondDay: 'martes, 6/10/2026: 1 xanela candidata.',
    rows: [
      'luns, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00) Favorable',
      'luns, 5/10/2026, 11:00 (UTC+02:00) – 15:00 (UTC+02:00) Mixta. Condición limitante principal: vento',
      'luns, 5/10/2026, 12:00 (UTC+02:00) – 16:00 (UTC+02:00) Desfavorable. Condición limitante principal: precipitación',
      'luns, 5/10/2026, 13:00 (UTC+02:00) – 17:00 (UTC+02:00) Valoración incompleta: faltan datos necesarios e non se asigna categoría',
    ],
    showFor: 'Ver condicións da xanela luns, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
    indicatorList: 'Indicadores de condición',
    windWorst: 'Peor observación: 12 km/h, dirección 225°, Punto 2, luns, 5/10/2026, 13:00 (UTC+02:00)',
    snowReading: 'Punto 2, luns, 5/10/2026, 12:00 (UTC+02:00): cota de neve de 900 m',
    snowWarning: 'Punto 2, luns, 5/10/2026, 12:00 (UTC+02:00): cota de neve próxima ao punto, mínima de 900 m',
    windLimit: 'Condición limitante principal: vento, 38 km/h, Punto 1, luns, 5/10/2026, 14:00 (UTC+02:00)',
    rainLimit: 'Condición limitante principal: precipitación, 6,2 mm de precipitación horaria, Punto 3, luns, 5/10/2026, 15:00 (UTC+02:00)',
    incompletePrecipitation: 'Precipitación: Valoración incompleta: faltan datos necesarios e non se asigna categoría',
    absence: 'Punto 2, luns, 5/10/2026, 14:00 (UTC+02:00): a fonte non ofreceu o dato',
    snowAbsence: 'Punto 1, luns, 5/10/2026, 15:00 (UTC+02:00): falta o dato',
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
    accessNote: 'Es la fecha de la última revisión registrada del acceso; no garantiza que hoy se pueda acceder ni que la ruta sea segura.',
    methodology: 'Cómo valoramos las condiciones',
    loading: 'Consultando la valoración meteorológica.',
    loaded: 'Valoración meteorológica cargada.',
    durations: ['Duración prevista', '3 h 40 min', 'Duración valorada (redondeada a la hora superior)', '4 h'],
    days: ['lunes, 5/10/2026', 'martes, 6/10/2026'],
    secondDay: 'martes, 6/10/2026: 1 ventana candidata.',
    rows: [
      'lunes, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00) Favorable',
      'lunes, 5/10/2026, 11:00 (UTC+02:00) – 15:00 (UTC+02:00) Mixta. Condición limitante principal: viento',
      'lunes, 5/10/2026, 12:00 (UTC+02:00) – 16:00 (UTC+02:00) Desfavorable. Condición limitante principal: precipitación',
      'lunes, 5/10/2026, 13:00 (UTC+02:00) – 17:00 (UTC+02:00) Valoración incompleta: faltan datos necesarios y no se asigna categoría',
    ],
    showFor: 'Ver condiciones de la ventana lunes, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
    indicatorList: 'Indicadores de condición',
    windWorst: 'Peor observación: 12 km/h, dirección 225°, Punto 2, lunes, 5/10/2026, 13:00 (UTC+02:00)',
    snowReading: 'Punto 2, lunes, 5/10/2026, 12:00 (UTC+02:00): cota de nieve de 900 m',
    snowWarning: 'Punto 2, lunes, 5/10/2026, 12:00 (UTC+02:00): cota de nieve próxima al punto, mínima de 900 m',
    windLimit: 'Condición limitante principal: viento, 38 km/h, Punto 1, lunes, 5/10/2026, 14:00 (UTC+02:00)',
    rainLimit: 'Condición limitante principal: precipitación, 6,2 mm de precipitación horaria, Punto 3, lunes, 5/10/2026, 15:00 (UTC+02:00)',
    incompletePrecipitation: 'Precipitación: Valoración incompleta: faltan datos necesarios y no se asigna categoría',
    absence: 'Punto 2, lunes, 5/10/2026, 14:00 (UTC+02:00): la fuente no ofreció el dato',
    snowAbsence: 'Punto 1, lunes, 5/10/2026, 15:00 (UTC+02:00): falta el dato',
  },
] as const

const categoryOrder = ['favorable', 'mixed', 'unfavorable', 'incomplete']
const indicatorOrder = ['precipitation', 'wind', 'temperature', 'daylight']
const firstDayStarts = ['2026-10-05T08:00:00Z', '2026-10-05T09:00:00Z', '2026-10-05T10:00:00Z', '2026-10-05T11:00:00Z']

const detailPath = (catalogue: string, route: { id: string }) => `${catalogue}${route.id}/`
const routeFacts = (page: Page) => page.locator('article > dl > :is(dt, dd)')
const durationFacts = (page: Page) => summary(page).locator('dl > :is(dt, dd)')
const summaryStatus = (page: Page) => summary(page).getByRole('status').first()
const openStates = (page: Page) => disclosures(page).evaluateAll((items) => items.map((item) => (item as HTMLDetailsElement).open))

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
        detail.answerList({ limit: '20' }, { items: [catalogueSummary(reviewedRoute)] })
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
          await expect(summary(page).locator('ol, select, dl')).toHaveCount(0)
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
        await expect(summary(page).locator('ol, select, dl')).toHaveCount(0)

        hold.release()
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        await expect(durationFacts(page)).toHaveText([...locale.durations])
        await expect(routeFacts(page)).toHaveText([...locale.facts])
        await expectNoHorizontalOverflow(page)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} presents every candidate category chronologically with only supplied limits`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

        await page.goto(detailPath(locale.catalogue, reviewedRoute))
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        await expect(summary(page).getByLabel('Día').locator('option')).toHaveText([...locale.days])
        await expect(candidates(page).locator(':scope > p')).toHaveText([...locale.rows])
        expect(await candidates(page).evaluateAll((rows) => rows.map((row) => row.getAttribute('data-category')))).toEqual(categoryOrder)
        expect(await candidates(page).locator(':scope > p > time:first-child').evaluateAll((times) => times.map((time) => time.getAttribute('datetime'))))
          .toEqual(firstDayStarts)
        expect(await disclosures(page).evaluateAll((items) => items.map((item) => item.querySelector('[data-principal]') !== null)))
          .toEqual([false, true, true, false])
        for (let index = 0; index < categoryOrder.length; index++) {
          expect(await disclosures(page).nth(index).locator('[data-indicator]').evaluateAll((items) => items.map((item) => item.getAttribute('data-indicator'))))
            .toEqual(indicatorOrder)
        }
        await expect.poll(() => openStates(page)).toEqual([false, false, false, false])
        await expectNoHorizontalOverflow(page)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} expands candidate conditions by keyboard without consulting again`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

        await page.goto(detailPath(locale.catalogue, reviewedRoute))
        await expect(summaryStatus(page)).toHaveText(locale.loaded)
        const toggles = disclosures(page).locator(':scope > summary')
        await expect(toggles.first()).toHaveAttribute('aria-label', locale.showFor)

        await tabTo(page, toggles.nth(0))
        await page.keyboard.press('Enter')
        await expect(toggles.nth(0)).toBeFocused()
        await tabTo(page, toggles.nth(2))
        await page.keyboard.press('Space')
        await expect(toggles.nth(2)).toBeFocused()
        await tabTo(page, toggles.nth(3))
        await page.keyboard.press('Enter')
        await expect.poll(() => openStates(page)).toEqual([true, false, true, true])

        const favourable = disclosures(page).nth(0)
        await expect(favourable.locator('[data-indicator="wind"]')).toContainText(locale.windWorst)
        await expect(favourable.locator('[data-snow]')).toContainText(locale.snowReading)
        await expect(favourable.locator('[data-snow]')).toContainText(locale.snowWarning)
        await expect(favourable.getByRole('list', { name: locale.indicatorList })).not.toContainText(locale.snowWarning)
        await expect(disclosures(page).nth(2).locator('[data-principal]')).toHaveText(locale.rainLimit)
        const incomplete = disclosures(page).nth(3)
        await expect(incomplete.locator('[data-indicator="precipitation"]')).toContainText(locale.incompletePrecipitation)
        await expect(incomplete.locator('[data-indicator="precipitation"]')).toContainText(locale.absence)
        await expect(incomplete.locator('[data-snow]')).toContainText(locale.snowAbsence)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])

        await tabTo(page, toggles.nth(1))
        await page.keyboard.press('Enter')
        await expect(disclosures(page).nth(1).locator('[data-principal]')).toHaveText(locale.windLimit)
        await page.keyboard.press('Space')
        await expect(toggles.nth(1)).toBeFocused()
        await expect.poll(() => openStates(page)).toEqual([true, false, true, true])

        const day = summary(page).getByLabel('Día')
        await tabTo(page, day)
        await day.selectOption({ index: 1 })
        await expect(day).toBeFocused()
        await expect(summary(page).locator('[data-day-status]')).toHaveText(locale.secondDay)
        await expect.poll(() => openStates(page)).toEqual([false])
        await day.selectOption({ index: 0 })
        await expect(candidates(page)).toHaveCount(4)
        await expect.poll(() => openStates(page)).toEqual([false, false, false, false])
        expect(detail.evaluationRequests).toBe(1)
      })
    }
  })
}
