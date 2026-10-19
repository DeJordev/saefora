import type { Page } from '@playwright/test'

import { tabTo } from '../support/catalogue-map-fixtures'
import {
  autumnConsultedAt, autumnEvaluation, catalogueSummary, readyAnswer, reviewedRoute, stateEvaluations,
} from '../support/detail-evaluations'
import { candidates, expect, summary, test, type DetailFixture } from '../support/detail-fixtures'
import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('detail-ready') }
const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 } },
  { name: '320 px', size: { width: 320, height: 800 } },
]

const AREA = '-9.3,41.8,-6.7,43.8'
const DURATION = '240'
const filters = { bbox: AREA, maxDurationMinutes: DURATION }

// 45 cards in three pages; the reviewed route is the sixth card of page two.
const filler = (index: number) => ({
  id: `10000000-0000-4000-8000-${String(index).padStart(12, '0')}`,
  name: { gl: `Ruta de exploración ${index}`, es: `Ruta de exploración ${index}` },
  shortDescription: { gl: 'Tarxeta de proba.' },
  distanceMeters: 5000,
  ascentMeters: 100,
  intendedDurationMinutes: 120,
  bbox: [-8.2, 42.6, -8.1, 42.7],
})
const listing = Array.from({ length: 45 }, (_, index) => (index === 25 ? catalogueSummary(reviewedRoute) : filler(index)))
const firstPage = { query: { limit: '20', ...filters }, body: { items: listing.slice(0, 20), nextCursor: 'nav-2' } }
const secondPage = { query: { limit: '20', ...filters, cursor: 'nav-2' }, body: { items: listing.slice(20, 40), nextCursor: 'nav-3' } }
const lastPage = { query: { limit: '20', ...filters, cursor: 'nav-3' }, body: { items: listing.slice(40) } }

// Reviewed locale text and the Europe/Madrid labels of the fixtures.
const locales = [
  {
    catalogue: '/rutas/',
    reviewedName: 'Ruta orixinal',
    loadMore: 'Cargar máis',
    catalogueLink: 'Volver ao catálogo de rutas',
    autumnDays: ['sábado, 24/10/2026', 'domingo, 25/10/2026', 'luns, 26/10/2026'],
    firstAutumnDay: [
      'sábado, 24/10/2026, 22:00 (UTC+02:00) – domingo, 25/10/2026, 02:00 (UTC+02:00) Mixta. Condición limitante principal: luz diurna',
    ],
    changeDay: [
      'domingo, 25/10/2026, 02:00 (UTC+02:00) – 05:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna',
      'domingo, 25/10/2026, 02:00 (UTC+01:00) – 06:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna',
      'domingo, 25/10/2026, 23:00 (UTC+01:00) – luns, 26/10/2026, 03:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna',
    ],
    changeDayStatus: 'domingo, 25/10/2026: 3 xanelas candidatas.',
    lastAutumnDay: ['luns, 26/10/2026, 00:00 (UTC+01:00) – 04:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna'],
    firstDayShown: 'luns, 5/10/2026: 4 xanelas candidatas.',
    expiredDay: 'O día indicado na ligazón non ten xanelas candidatas; amósase o primeiro día dispoñible.',
    malformedDay: 'O día indicado na ligazón non é válido; amósase o primeiro día dispoñible.',
    noDays: 'Non se pode amosar o día indicado na ligazón porque non hai xanelas candidatas.',
  },
  {
    catalogue: '/es/rutas/',
    reviewedName: 'Ruta original',
    loadMore: 'Cargar más',
    catalogueLink: 'Volver al catálogo de rutas',
    autumnDays: ['sábado, 24/10/2026', 'domingo, 25/10/2026', 'lunes, 26/10/2026'],
    firstAutumnDay: [
      'sábado, 24/10/2026, 22:00 (UTC+02:00) – domingo, 25/10/2026, 02:00 (UTC+02:00) Mixta. Condición limitante principal: luz diurna',
    ],
    changeDay: [
      'domingo, 25/10/2026, 02:00 (UTC+02:00) – 05:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna',
      'domingo, 25/10/2026, 02:00 (UTC+01:00) – 06:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna',
      'domingo, 25/10/2026, 23:00 (UTC+01:00) – lunes, 26/10/2026, 03:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna',
    ],
    changeDayStatus: 'domingo, 25/10/2026: 3 ventanas candidatas.',
    lastAutumnDay: ['lunes, 26/10/2026, 00:00 (UTC+01:00) – 04:00 (UTC+01:00) Mixta. Condición limitante principal: luz diurna'],
    firstDayShown: 'lunes, 5/10/2026: 4 ventanas candidatas.',
    expiredDay: 'El día indicado en el enlace no tiene ventanas candidatas; se muestra el primer día disponible.',
    malformedDay: 'El día indicado en el enlace no es válido; se muestra el primer día disponible.',
    noDays: 'No se puede mostrar el día indicado en el enlace porque no hay ventanas candidatas.',
  },
] as const

type Locale = (typeof locales)[number]

const detailPath = (locale: Locale) => `${locale.catalogue}${reviewedRoute.id}/`
const filteredPath = (locale: Locale) => `${locale.catalogue}?bbox=${AREA}&maxDurationMinutes=${DURATION}`
const cards = (page: Page) => page.getByRole('main').getByRole('listitem').getByRole('link')
const day = (page: Page) => summary(page).getByLabel('Día')
const dayStatus = (page: Page) => summary(page).locator('[data-day-status]')
const rows = (page: Page) => candidates(page).locator(':scope > p')
const starts = (page: Page) => candidates(page).locator(':scope > p > time:first-child')
  .evaluateAll((times) => times.map((time) => time.getAttribute('datetime')))
const historyLength = (page: Page) => page.evaluate(() => history.length)
const scrollY = (page: Page) => page.evaluate(() => window.scrollY)
const searchDate = (page: Page) => new URL(page.url()).searchParams.get('date')

// Opens the filtered catalogue, appends its second page by keyboard and
// follows the reviewed route by keyboard; returns the scroll offset left.
async function exploreAndOpen(page: Page, detail: DetailFixture, locale: Locale): Promise<number> {
  detail.answerList(firstPage.query, firstPage.body)
  detail.answerList(secondPage.query, secondPage.body)
  detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

  await page.goto(filteredPath(locale))
  await expect(cards(page)).toHaveCount(20)
  await tabTo(page, page.getByRole('button', { name: locale.loadMore }))
  await page.keyboard.press('Enter')
  await expect(cards(page)).toHaveCount(40)
  const link = page.getByRole('link', { name: locale.reviewedName })
  await link.focus()
  const left = await scrollY(page)
  expect(left, 'catalogue scrolled before leaving').toBeGreaterThan(100)
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL((url) => url.pathname === detailPath(locale))
  await expect(page.locator('h1')).toHaveText(locale.reviewedName)
  return left
}

// The return shows the explored list without a request: same filters, the
// saved scroll offset, focus on the followed link and the next continuation.
async function expectRestored(page: Page, detail: DetailFixture, locale: Locale, left: number) {
  await expect(page).toHaveURL(filteredPath(locale))
  await expect(cards(page)).toHaveCount(40)
  await expect.poll(() => scrollY(page)).toBeGreaterThanOrEqual(left - 2)
  expect(await scrollY(page)).toBeLessThanOrEqual(left + 2)
  await expect(page.getByRole('link', { name: locale.reviewedName })).toBeFocused()
  await expect(page.getByLabel('Duración máxima')).toHaveValue(DURATION)

  // Only the third page is scripted next, so any request on return fails.
  detail.answerList(lastPage.query, lastPage.body)
  await tabTo(page, page.getByRole('button', { name: locale.loadMore }))
  await page.keyboard.press('Enter')
  await expect(cards(page)).toHaveCount(45)
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const locale of locales) {
      test(`detail-ready: ${locale.catalogue} groups Europe/Madrid days across midnight and the autumn change`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, autumnEvaluation, { consultedAt: autumnConsultedAt }))

        await page.goto(detailPath(locale))
        await expect(day(page).locator('option')).toHaveText([...locale.autumnDays])
        await expect(day(page)).toHaveValue('2026-10-24')
        await expect(rows(page)).toHaveText([...locale.firstAutumnDay])
        await expect.poll(() => searchDate(page)).toBe('2026-10-24')
        const entries = await historyLength(page)

        await tabTo(page, day(page))
        await day(page).selectOption('2026-10-25')
        await expect(day(page)).toBeFocused()
        await expect(dayStatus(page)).toHaveText(locale.changeDayStatus)
        await expect(rows(page)).toHaveText([...locale.changeDay])
        expect(await starts(page)).toEqual(['2026-10-25T00:00:00Z', '2026-10-25T01:00:00Z', '2026-10-25T22:00:00Z'])
        await expect.poll(() => searchDate(page)).toBe('2026-10-25')
        expect(await historyLength(page)).toBe(entries)

        await day(page).selectOption('2026-10-26')
        await expect(rows(page)).toHaveText([...locale.lastAutumnDay])
        expect(detail.evaluationRequests).toBe(1)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} opens a valid linked day`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        await page.goto(`${detailPath(locale)}?date=2026-10-06`)
        await expect(day(page)).toHaveValue('2026-10-06')
        // A valid linked day is shown as opened, without an announcement.
        await expect(dayStatus(page)).toHaveText('')
        expect(await starts(page)).toEqual(['2026-10-06T08:00:00Z'])
        expect(searchDate(page)).toBe('2026-10-06')
      })

      test(`detail-ready: ${locale.catalogue} explains an expired linked day and shows the first day`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        await page.goto(`${detailPath(locale)}?date=2026-10-01`)
        const entries = await historyLength(page)
        await expect(dayStatus(page)).toHaveText(`${locale.expiredDay} ${locale.firstDayShown}`)
        await expect(day(page)).toHaveValue('2026-10-05')
        await expect.poll(() => searchDate(page)).toBe('2026-10-05')
        expect(await historyLength(page)).toBe(entries)
        await expect(page.locator('body')).toBeFocused()
      })

      test(`detail-ready: ${locale.catalogue} explains a malformed linked day and shows the first day`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        await page.goto(`${detailPath(locale)}?date=2026-02-30&ref=correo`)
        await expect(dayStatus(page)).toHaveText(`${locale.malformedDay} ${locale.firstDayShown}`)
        await expect(day(page)).toHaveValue('2026-10-05')
        await expect.poll(() => searchDate(page)).toBe('2026-10-05')
        expect(new URL(page.url()).searchParams.get('ref')).toBe('correo')
      })

      test(`detail-ready: ${locale.catalogue} explains a linked day when no candidate exists`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.noHorizon))
        await page.goto(`${detailPath(locale)}?date=2026-10-07`)
        await expect(dayStatus(page)).toHaveText(locale.noDays)
        await expect(summary(page).locator('ol, select')).toHaveCount(0)
        expect(searchDate(page)).toBe('2026-10-07')
      })

      test(`detail-ready: ${locale.catalogue} Back restores the filtered catalogue with its pages, scroll and focus`, ready, async ({ page, detail }) => {
        const left = await exploreAndOpen(page, detail, locale)
        await page.goBack()
        await expectRestored(page, detail, locale, left)
      })

      test(`detail-ready: ${locale.catalogue} visible catalogue link restores the filtered catalogue in place`, ready, async ({ page, detail }) => {
        const left = await exploreAndOpen(page, detail, locale)
        const link = page.getByRole('link', { name: locale.catalogueLink })
        await expect(link).toHaveAttribute('href', filteredPath(locale))
        const entries = await historyLength(page)
        await tabTo(page, link)
        await page.keyboard.press('Enter')
        await expectRestored(page, detail, locale, left)
        expect(await historyLength(page)).toBe(entries)
      })

      test(`detail-ready: ${locale.catalogue} shared and reloaded filtered links load only the first page`, ready, async ({ page, detail }) => {
        detail.answerList(firstPage.query, firstPage.body)
        detail.answerList(firstPage.query, firstPage.body)
        await page.goto(filteredPath(locale))
        await expect(cards(page)).toHaveCount(20)
        await page.reload()
        await expect(cards(page)).toHaveCount(20)
        await expect(page.getByLabel('Duración máxima')).toHaveValue(DURATION)
        await expect(page.getByRole('button', { name: locale.loadMore })).toBeVisible()
      })

      test(`detail-ready: ${locale.catalogue} direct detail returns to the initial catalogue of its locale`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerList({ limit: '20' }, { items: [catalogueSummary(reviewedRoute)] })

        await page.goto(detailPath(locale))
        const link = page.getByRole('link', { name: locale.catalogueLink })
        await expect(link).toHaveAttribute('href', locale.catalogue)
        await tabTo(page, link)
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL(locale.catalogue)
        await expect(cards(page)).toHaveText([locale.reviewedName])
      })
    }
  })
}
