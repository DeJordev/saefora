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

// 45 routes in three API responses. The reviewed row is on table page three.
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
const firstPage = { query: { limit: '100', ...filters }, body: { items: listing.slice(0, 20), nextCursor: 'nav-2' } }
const secondPage = { query: { limit: '100', ...filters, cursor: 'nav-2' }, body: { items: listing.slice(20, 40), nextCursor: 'nav-3' } }
const lastPage = { query: { limit: '100', ...filters, cursor: 'nav-3' }, body: { items: listing.slice(40) } }

// Reviewed locale text and the Europe/Madrid labels of the fixtures.
const locales = [
  {
    catalogue: '/rutas/',
    reviewedName: 'Ruta orixinal',
    next: 'Páxina seguinte',
    catalogueLink: 'Volver ao catálogo de rutas',
    autumnDays: ['sábado, 24/10/2026', 'domingo, 25/10/2026', 'luns, 26/10/2026'],
    firstAutumnDay: [
      '22:00–02:00 (día seguinte) Mixta Factor limitante: luz diúrna',
    ],
    changeDay: [
      '02:00 (UTC+02:00)–05:00 (UTC+01:00) Mixta Factor limitante: luz diúrna',
      '02:00 (UTC+01:00)–06:00 (UTC+01:00) Mixta Factor limitante: luz diúrna',
      '23:00 (UTC+01:00)–03:00 (UTC+01:00) (día seguinte) Mixta Factor limitante: luz diúrna',
    ],
    changeDayStatus: 'domingo, 25/10/2026: 3 tramos.',
    lastAutumnDay: ['00:00–04:00 Mixta Factor limitante: luz diúrna'],
    firstDayShown: 'luns, 5/10/2026: 4 tramos.',
    expiredDay: 'O día da ligazón non ten tramos; amósase o primeiro dispoñible.',
    malformedDay: 'O día da ligazón non é válido; amósase o primeiro dispoñible.',
    noDays: 'O día da ligazón non ten tramos dispoñibles.',
  },
  {
    catalogue: '/es/rutas/',
    reviewedName: 'Ruta original',
    next: 'Página siguiente',
    catalogueLink: 'Volver al catálogo de rutas',
    autumnDays: ['sábado, 24/10/2026', 'domingo, 25/10/2026', 'lunes, 26/10/2026'],
    firstAutumnDay: [
      '22:00–02:00 (día siguiente) Mixta Factor limitante: luz diurna',
    ],
    changeDay: [
      '02:00 (UTC+02:00)–05:00 (UTC+01:00) Mixta Factor limitante: luz diurna',
      '02:00 (UTC+01:00)–06:00 (UTC+01:00) Mixta Factor limitante: luz diurna',
      '23:00 (UTC+01:00)–03:00 (UTC+01:00) (día siguiente) Mixta Factor limitante: luz diurna',
    ],
    changeDayStatus: 'domingo, 25/10/2026: 3 tramos.',
    lastAutumnDay: ['00:00–04:00 Mixta Factor limitante: luz diurna'],
    firstDayShown: 'lunes, 5/10/2026: 4 tramos.',
    expiredDay: 'El día del enlace no tiene tramos; se muestra el primero disponible.',
    malformedDay: 'El día del enlace no es válido; se muestra el primero disponible.',
    noDays: 'El día del enlace no tiene tramos disponibles.',
  },
] as const

type Locale = (typeof locales)[number]

const detailPath = (locale: Locale) => `${locale.catalogue}${reviewedRoute.id}/`
const filteredPath = (locale: Locale) => `${locale.catalogue}?bbox=${AREA}&maxDurationMinutes=${DURATION}`
const links = (page: Page) => page.getByRole('main').locator('tbody tr').getByRole('link')
const day = (page: Page) => summary(page).getByRole('group', { name: 'Día' })
const dayStatus = (page: Page) => summary(page).locator('[data-day-status]')
const rows = (page: Page) => candidates(page).locator(':scope > button')
const starts = (page: Page) => candidates(page).locator(':scope > button time:first-child')
  .evaluateAll((times) => times.map((time) => time.getAttribute('datetime')))
const historyLength = (page: Page) => page.evaluate(() => history.length)
const scrollY = (page: Page) => page.evaluate(() => window.scrollY)
const searchDate = (page: Page) => new URL(page.url()).searchParams.get('date')

function answerCatalogue(detail: DetailFixture) {
  for (const { query, body } of [firstPage, secondPage, lastPage]) detail.answerList(query, body)
}

// Opens the filtered catalogue, pages through the table by keyboard and
// follows the reviewed route by keyboard; returns the scroll offset left.
async function exploreAndOpen(page: Page, detail: DetailFixture, locale: Locale): Promise<number> {
  answerCatalogue(detail)
  detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))

  await page.goto(filteredPath(locale))
  await expect(page.getByText('1–10 de 45', { exact: false })).toBeVisible()
  const next = page.getByRole('button', { name: locale.next })
  // Each route adds a keyboard stop on the map before the table.
  await tabTo(page, next, 80 + listing.length)
  await page.keyboard.press('Enter')
  await expect(page.getByText('11–20 de 45', { exact: false })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByText('21–30 de 45', { exact: false })).toBeVisible()
  await expect(links(page)).toHaveCount(10)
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
async function expectRestored(page: Page, locale: Locale, left: number) {
  await expect(page).toHaveURL(filteredPath(locale))
  await expect(links(page)).toHaveCount(10)
  await expect.poll(() => scrollY(page)).toBeGreaterThanOrEqual(left - 2)
  expect(await scrollY(page)).toBeLessThanOrEqual(left + 2)
  await expect(page.getByRole('link', { name: locale.reviewedName })).toBeFocused()
  await expect(page.getByLabel('Duración máxima')).toHaveValue(DURATION)

  // No response is scripted on return or during local pagination.
  await tabTo(page, page.getByRole('button', { name: locale.next }))
  await page.keyboard.press('Enter')
  await expect(page.getByText('31–40 de 45', { exact: false })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(links(page)).toHaveCount(5)
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const locale of locales) {
      test(`detail-ready: ${locale.catalogue} groups Europe/Madrid days across midnight and the autumn change`, ready, async ({ page, detail }, testInfo) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, autumnEvaluation, { consultedAt: autumnConsultedAt }))

        await page.goto(detailPath(locale))
        await expect(day(page).getByRole('button')).toHaveText([...locale.autumnDays])
        await expect(day(page).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-24')
        await expect(rows(page)).toHaveText([...locale.firstAutumnDay])
        await expect.poll(() => searchDate(page)).toBe('2026-10-24')
        const entries = await historyLength(page)

        await tabTo(page, day(page).getByRole('button').nth(1))
        await page.keyboard.press('Enter')
        await expect(day(page).getByRole('button', { pressed: true })).toBeFocused()
        await expect(dayStatus(page)).toHaveText(locale.changeDayStatus)
        await expect(rows(page)).toHaveText([...locale.changeDay])
        expect(await starts(page)).toEqual(['2026-10-25T00:00:00Z', '2026-10-25T01:00:00Z', '2026-10-25T22:00:00Z'])
        await expect.poll(() => searchDate(page)).toBe('2026-10-25')
        expect(await historyLength(page)).toBe(entries)

        await day(page).locator('[data-day-date="2026-10-26"]').press('Enter')
        await expect(rows(page)).toHaveText([...locale.lastAutumnDay])
        expect(detail.evaluationRequests).toBe(1)
        expect(await detail.blockingAxeViolations(testInfo)).toEqual([])
      })

      test(`detail-ready: ${locale.catalogue} opens a valid linked day`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        await page.goto(`${detailPath(locale)}?date=2026-10-06`)
        await expect(day(page).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-06')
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
        await expect(day(page).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-05')
        await expect.poll(() => searchDate(page)).toBe('2026-10-05')
        expect(await historyLength(page)).toBe(entries)
        await expect(page.locator('body')).toBeFocused()
      })

      test(`detail-ready: ${locale.catalogue} explains a malformed linked day and shows the first day`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        await page.goto(`${detailPath(locale)}?date=2026-02-30&ref=correo`)
        await expect(dayStatus(page)).toHaveText(`${locale.malformedDay} ${locale.firstDayShown}`)
        await expect(day(page).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-05')
        await expect.poll(() => searchDate(page)).toBe('2026-10-05')
        expect(new URL(page.url()).searchParams.get('ref')).toBe('correo')
      })

      test(`detail-ready: ${locale.catalogue} explains a linked day when no candidate exists`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute, stateEvaluations.noHorizon))
        await page.goto(`${detailPath(locale)}?date=2026-10-07`)
        await expect(dayStatus(page)).toHaveText(locale.noDays)
        await expect(summary(page).locator('ol, [data-day-pill]')).toHaveCount(0)
        expect(searchDate(page)).toBe('2026-10-07')
      })

      test(`detail-ready: ${locale.catalogue} Back restores the filtered catalogue with its pages, scroll and focus`, ready, async ({ page, detail }) => {
        const left = await exploreAndOpen(page, detail, locale)
        await page.goBack()
        await expectRestored(page, locale, left)
      })

      test(`detail-ready: ${locale.catalogue} visible catalogue link restores the filtered catalogue in place`, ready, async ({ page, detail }) => {
        const left = await exploreAndOpen(page, detail, locale)
        const link = page.getByRole('link', { name: locale.catalogueLink })
        await expect(link).toHaveAttribute('href', filteredPath(locale))
        const entries = await historyLength(page)
        await tabTo(page, link)
        await page.keyboard.press('Enter')
        await expectRestored(page, locale, left)
        expect(await historyLength(page)).toBe(entries)
      })

      test(`detail-ready: ${locale.catalogue} shared and reloaded links fetch all routes and show the first table page`, ready, async ({ page, detail }) => {
        answerCatalogue(detail)
        answerCatalogue(detail)
        await page.goto(filteredPath(locale))
        await expect(page.getByText('1–10 de 45', { exact: false })).toBeVisible()
        await page.reload()
        await expect(page.getByText('1–10 de 45', { exact: false })).toBeVisible()
        await expect(page.getByLabel('Duración máxima')).toHaveValue(DURATION)
        await expect(page.getByRole('button', { name: locale.next })).toBeVisible()
      })

      test(`detail-ready: ${locale.catalogue} direct detail returns to the initial catalogue of its locale`, ready, async ({ page, detail }) => {
        detail.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
        detail.answerList({ limit: '100' }, { items: [catalogueSummary(reviewedRoute)] })

        await page.goto(detailPath(locale))
        const link = page.getByRole('link', { name: locale.catalogueLink })
        await expect(link).toHaveAttribute('href', locale.catalogue)
        await tabTo(page, link)
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL(locale.catalogue)
        await expect(links(page)).toHaveText([locale.reviewedName])
      })
    }
  })
}
