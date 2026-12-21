/**
 * T1–T3: candidate windows around Europe/Madrid calendar boundaries (AC 6).
 * Each test fixes the browser clock to its scenario before navigating and runs
 * in a browser time zone other than Madrid, so grouping, order, end dates and
 * offsets must come from Madrid time alone. Expected text, UTC instants and
 * offsets are literal, never computed with the application's formatters.
 */
import { expect, type Page } from '@playwright/test'

import { timeline, type CoordinateTimeline } from '../support/location-coordinate-answers'
import { test, type LocationFixture } from '../support/location-fixtures'

const gl = { path: '/localizacions/', latitude: 'Latitude', longitude: 'Lonxitude', confirm: 'Consultar o punto', day: 'Día' }
const es = { path: '/es/localizaciones/', latitude: 'Latitud', longitude: 'Longitud', confirm: 'Consultar el punto', day: 'Día' }
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] [data-candidate-row]')
const status = (page: Page) => page.locator('[data-consultation-status]')

/** Fixes the scenario clock before navigation, then confirms point A explicitly. */
async function consult(page: Page, location: LocationFixture, scenario: CoordinateTimeline, copy: typeof gl): Promise<void> {
  location.answerEvaluation(scenario.request, scenario.answer)
  await page.clock.setFixedTime(scenario.browserNow)
  await page.goto(copy.path)
  await page.getByLabel(copy.latitude, { exact: true }).fill('42,8806')
  await page.getByLabel(copy.longitude, { exact: true }).fill('-8.5457')
  await page.getByRole('button', { name: copy.confirm, exact: true }).click()
}

/** The shown rows, in order, with the UTC start and end instants of their time elements. */
async function expectRows(page: Page, labels: RegExp[], instants: string[][]): Promise<void> {
  const groups = page.locator('[data-candidate-master-detail] ol [data-night-group-toggle]')
  for (const toggle of await groups.all()) {
    if (await toggle.getAttribute('aria-expanded') === 'false') await toggle.press('Enter')
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  }
  await expect(rows(page)).toHaveText(labels)
  for (const [index, pair] of instants.entries()) {
    const times = rows(page).nth(index).locator('time')
    await expect(times.nth(0)).toHaveAttribute('datetime', pair[0]!)
    await expect(times.nth(1)).toHaveAttribute('datetime', pair[1]!)
  }
}

/** Calendar scenarios make no unscripted request, and the map loaded on opening is never reloaded. */
async function expectClean(page: Page, location: LocationFixture): Promise<void> {
  await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(1)
  expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
  location.expectClean()
}

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true, timezoneId: 'Asia/Tokyo' })

  test('T1 gl: windows group by Madrid day across local midnight, with a crossing end date', async ({ page, location }) => {
    await consult(page, location, timeline('midnight'), gl)
    await expect(status(page)).toHaveText('Valoración cargada: 4 xanelas candidatas en total.')
    await expect(page.getByRole('group', { name: gl.day, exact: true }).getByRole('button')).toHaveText(['mércores, 21/10/2026', 'xoves, 22/10/2026'])
    await expect(page.getByRole('group', { name: gl.day, exact: true }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-21')
    await expectRows(page, [
      /^21:00–23:00 Desfavorable Factor limitante: luz diúrna$/,
      /^23:00–01:00 \(día seguinte\) Desfavorable Factor limitante: luz diúrna$/,
    ], [
      ['2026-10-21T19:00:00Z', '2026-10-21T21:00:00Z'],
      ['2026-10-21T21:00:00Z', '2026-10-21T23:00:00Z'],
    ])
    await page.getByRole('group', { name: gl.day, exact: true }).locator('[data-day-date="2026-10-22"]').press('Enter')
    await expect(page.locator('[data-day-status]')).toHaveText('xoves, 22/10/2026: 2 tramos.')
    await expectRows(page, [
      /^00:00–02:00 Desfavorable Factor limitante: luz diúrna$/,
      /^10:00–12:00 Favorable$/,
    ], [
      ['2026-10-21T22:00:00Z', '2026-10-22T00:00:00Z'],
      ['2026-10-22T08:00:00Z', '2026-10-22T10:00:00Z'],
    ])
    await expect(page).toHaveURL(/#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22$/)
    await expectClean(page, location)
  })
})

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test.describe('America/New_York browser', () => {
    test.use({ timezoneId: 'America/New_York' })

    test('T2 es: the repeated autumn hour stays two distinct instants with their own offsets', async ({ page, location }) => {
      await consult(page, location, timeline('autumn'), es)
      await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
      await expect(page.getByRole('group', { name: es.day, exact: true }).getByRole('button')).toHaveText(['sábado, 24/10/2026', 'domingo, 25/10/2026'])
      await expectRows(page, [
        /^21:00–23:00 Desfavorable Factor limitante: luz diurna$/,
      ], [['2026-10-24T19:00:00Z', '2026-10-24T21:00:00Z']])
      await expect(page.locator('h4.candidate-day-heading')).toHaveText('sábado, 24/10/2026 (UTC+02:00)')
      await page.getByRole('group', { name: es.day, exact: true }).locator('[data-day-date="2026-10-25"]').press('Enter')
      await expectRows(page, [
        /^02:00 \(UTC\+02:00\)–03:00 \(UTC\+01:00\) Desfavorable/,
        /^02:00 \(UTC\+01:00\)–04:00 \(UTC\+01:00\) Desfavorable/,
        /^03:00 \(UTC\+01:00\)–05:00 \(UTC\+01:00\) Desfavorable/,
        /^10:00 \(UTC\+01:00\)–12:00 \(UTC\+01:00\) Favorable/,
      ], [
        ['2026-10-25T00:00:00Z', '2026-10-25T02:00:00Z'],
        ['2026-10-25T01:00:00Z', '2026-10-25T03:00:00Z'],
        ['2026-10-25T02:00:00Z', '2026-10-25T04:00:00Z'],
        ['2026-10-25T09:00:00Z', '2026-10-25T11:00:00Z'],
      ])
      await expectClean(page, location)
    })
  })

  test.describe('UTC browser', () => {
    test.use({ timezoneId: 'UTC' })

    test('T3 gl: the missing spring hour is skipped, never invented', async ({ page, location }) => {
      await consult(page, location, timeline('spring'), gl)
      await expect(status(page)).toHaveText('Valoración cargada: 4 xanelas candidatas en total.')
      await expect(page.locator('[data-consultation-context]')).toContainText('Consulta feita o domingo, 29/3/2026, 00:30 (UTC+01:00).')
      await expect(page.getByRole('group', { name: gl.day, exact: true }).getByRole('button')).toHaveText(['domingo, 29/3/2026'])
      await expectRows(page, [
        /^01:00 \(UTC\+01:00\)–04:00 \(UTC\+02:00\) Desfavorable/,
        /^03:00 \(UTC\+02:00\)–05:00 \(UTC\+02:00\) Desfavorable/,
        /^04:00 \(UTC\+02:00\)–06:00 \(UTC\+02:00\) Desfavorable/,
        /^11:00 \(UTC\+02:00\)–13:00 \(UTC\+02:00\) Favorable/,
      ], [
        ['2026-03-29T00:00:00Z', '2026-03-29T02:00:00Z'],
        ['2026-03-29T01:00:00Z', '2026-03-29T03:00:00Z'],
        ['2026-03-29T02:00:00Z', '2026-03-29T04:00:00Z'],
        ['2026-03-29T09:00:00Z', '2026-03-29T11:00:00Z'],
      ])
      await expect(rows(page).filter({ hasText: /\b02:00 \(UTC\+0[12]:00\)/ })).toHaveCount(0)
      await expectClean(page, location)
    })
  })
})
