/**
 * C1, the essential coordinate journey, in each localized page at a desktop
 * and a narrow width: decimals with a comma and a point, explicit
 * confirmation, loading before the held answer, the 2/4/6-hour sequence with
 * day preservation and fallback, condition and methodology disclosures, and
 * the map loaded once on opening and never reloaded. Expected text, instants and fragments are
 * written here from the reviewed locale resources and scenario data, never
 * computed with the application's formatters or codecs.
 */
import { expect, type Page } from '@playwright/test'

import { coordinateAnswer, coordinateRequest, essentialEvaluation, pointA } from '../support/location-coordinate-answers'
import { evaluationPath, test, type LocationFixture } from '../support/location-fixtures'

const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 }, hasTouch: false },
  { name: '375 px', size: { width: 375, height: 812 }, hasTouch: true },
] as const

const fragment = {
  two: '#lat=42.8806&lon=-8.5457&durationHours=2',
  twoSecondDay: '#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22',
  fourSecondDay: '#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22',
  six: '#lat=42.8806&lon=-8.5457&durationHours=6',
}

// Reviewed locale text of the controls, announcements and rows the journey reads.
const locales = [
  {
    code: 'gl',
    path: '/localizacions/',
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    duration: 'Duración das xanelas',
    day: 'Día',
    confirm: 'Consultar o punto',
    loading: 'Consultando a valoración meteorolóxica do punto.',
    loaded: (count: number) => `Valoración cargada: ${count} xanelas candidatas en total.`,
    confirmed: 'Punto consultado: latitude 42,8806, lonxitude -8,5457',
    candidates: (hours: number) => `Tramos do día ${hours} h`,
    firstDay: 'mércores, 21/10/2026',
    secondDay: 'xoves, 22/10/2026',
    secondDayShown: 'xoves, 22/10/2026: 1 tramo.',
    fallback: 'O día seleccionado antes xa non ten tramos dispoñibles. mércores, 21/10/2026: 4 tramos.',
    sixHourRows: [
      '10:00–16:00 Favorable',
      '11:00–17:00 Mixta Factor limitante: vento',
      '12:00–18:00 Desfavorable Factor limitante: precipitación',
      '13:00–19:00 Valoración incompleta',
    ],
    fourHourSecondDayRow: '10:00–14:00 Favorable',
    windConditions: 'Condicións do tramo mércores, 21/10/2026, 11:00 (UTC+02:00) – 17:00 (UTC+02:00)',
    windPrincipal: 'Vento de 38 km/h, dirección 270°',
    methodology: 'Como valoramos as condicións',
    methodologyWindow: 'Valórase un único punto durante toda a xanela, sen supoñer cando se chega a el nin percorrer ningunha ruta.',
    grid: 'Para consultar a predición, o punto escollido lévase ao centro da súa cela de 500 m, que pode estar a uns 354 m del como moito.',
  },
  {
    code: 'es',
    path: '/es/localizaciones/',
    latitude: 'Latitud',
    longitude: 'Longitud',
    duration: 'Duración de las ventanas',
    day: 'Día',
    confirm: 'Consultar el punto',
    loading: 'Consultando la valoración meteorológica del punto.',
    loaded: (count: number) => `Valoración cargada: ${count} ventanas candidatas en total.`,
    confirmed: 'Punto consultado: latitud 42,8806, longitud -8,5457',
    candidates: (hours: number) => `Tramos del día ${hours} h`,
    firstDay: 'miércoles, 21/10/2026',
    secondDay: 'jueves, 22/10/2026',
    secondDayShown: 'jueves, 22/10/2026: 1 tramo.',
    fallback: 'El día seleccionado antes ya no tiene tramos disponibles. miércoles, 21/10/2026: 4 tramos.',
    sixHourRows: [
      '10:00–16:00 Favorable',
      '11:00–17:00 Mixta Factor limitante: viento',
      '12:00–18:00 Desfavorable Factor limitante: precipitación',
      '13:00–19:00 Valoración incompleta',
    ],
    fourHourSecondDayRow: '10:00–14:00 Favorable',
    windConditions: 'Condiciones del tramo miércoles, 21/10/2026, 11:00 (UTC+02:00) – 17:00 (UTC+02:00)',
    windPrincipal: 'Viento de 38 km/h, dirección 270°',
    methodology: 'Cómo valoramos las condiciones',
    methodologyWindow: 'Se valora un único punto durante toda la ventana, sin suponer cuándo se llega a él ni recorrer ninguna ruta.',
    grid: 'Para consultar la predicción, el punto elegido se lleva al centro de su celda de 500 m, que puede estar como mucho a unos 354 m de él.',
  },
] as const

type Copy = (typeof locales)[number]

/** Payloads of the evaluation requests the page sends, in order. */
function observeEvaluations(page: Page): unknown[] {
  const payloads: unknown[] = []
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === evaluationPath) payloads.push(request.postDataJSON())
  })
  return payloads
}

const status = (page: Page) => page.locator('[data-consultation-status]')
const dayStatus = (page: Page) => page.locator('[data-day-status]')
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] ol > li > button')
const historyLength = (page: Page) => page.evaluate(() => history.length)

/** Enters decimals with a comma and with a point and confirms; the held answer shows loading first. */
async function confirmPoint(page: Page, location: LocationFixture, copy: Copy, payloads: unknown[]): Promise<void> {
  const hold = location.hold()
  const request = coordinateRequest(pointA, 2)
  location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(2)), hold)
  await page.getByLabel(copy.latitude, { exact: true }).fill('42,8806')
  await page.getByLabel(copy.longitude, { exact: true }).fill('-8.5457')
  expect(payloads).toEqual([])
  const entries = await historyLength(page)

  await page.getByRole('button', { name: copy.confirm, exact: true }).click()
  await hold.requested
  await expect(status(page)).toHaveText(copy.loading)
  await expect(page.locator('[data-confirmed-point]')).toHaveText(copy.confirmed)
  hold.release()
  await hold.settled

  await expect(status(page)).toHaveText(copy.loaded(5))
  await expect(page.getByRole('heading', { name: copy.candidates(2), exact: true })).toBeVisible()
  await expect(page.getByRole('group', { name: copy.day, exact: true }).getByRole('button')).toHaveText([copy.firstDay, copy.secondDay])
  await expect(rows(page)).toHaveCount(4)
  await expect(page).toHaveURL(new RegExp(`${copy.path}${fragment.two}$`))
  expect(await historyLength(page)).toBe(entries + 1)
}

/** Shows the second day, which a longer duration keeps while it has candidates and six hours lose. */
async function changeDaysAndDurations(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const entries = await historyLength(page)
  await page.getByRole('group', { name: copy.day, exact: true }).locator('[data-day-date="2026-10-22"]').press('Enter')
  await expect(dayStatus(page)).toHaveText(copy.secondDayShown)
  await expect(rows(page)).toHaveCount(1)
  await expect(page).toHaveURL(new RegExp(`${fragment.twoSecondDay}$`))

  for (const hours of [4, 6] as const) {
    const request = coordinateRequest(pointA, hours)
    location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(hours)))
  }
  await page.getByLabel(copy.duration, { exact: true }).selectOption('4')
  await expect(page.getByRole('heading', { name: copy.candidates(4), exact: true })).toBeVisible()
  await expect(status(page)).toHaveText(copy.loaded(5))
  await expect(page.getByRole('group', { name: copy.day, exact: true }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-22')
  await expect(rows(page)).toHaveText([copy.fourHourSecondDayRow].map(rowStart))
  await expect(page).toHaveURL(new RegExp(`${fragment.fourSecondDay}$`))

  await page.getByLabel(copy.duration, { exact: true }).selectOption('6')
  await expect(page.getByRole('heading', { name: copy.candidates(6), exact: true })).toBeVisible()
  await expect(status(page)).toHaveText(copy.loaded(4))
  await expect(dayStatus(page)).toHaveText(copy.fallback)
  await expect(page.getByRole('group', { name: copy.day, exact: true }).getByRole('button')).toHaveText([copy.firstDay])
  await expect(rows(page)).toHaveText(copy.sixHourRows.map(rowStart))
  await expect(page).toHaveURL(new RegExp(`${fragment.six}$`))
  expect(await historyLength(page)).toBe(entries)
}

/** A compact row is compared whole. */
function rowStart(row: string): RegExp {
  return new RegExp(`^${row.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`)
}

/** Opens one window's conditions and the applied methodology; neither requests anything. */
async function openDetails(page: Page, copy: Copy): Promise<void> {
  await rows(page).nth(1).click()
  await expect(rows(page).nth(1)).toHaveAttribute('aria-pressed', 'true')
  const conditions = page.getByRole('region', { name: copy.windConditions, exact: true })
  await expect(conditions.locator('[data-principal]')).toContainText(copy.windPrincipal)

  const methodology = page.locator('[data-methodology]')
  await methodology.getByText(copy.methodology, { exact: true }).click()
  await expect(methodology.getByText(copy.methodologyWindow)).toBeVisible()
  await page.locator('[data-consultation-context] summary').filter({ hasText: copy.code === 'gl' ? 'Predición e coordenadas do modelo' : 'Predicción y coordenadas del modelo' }).click()
  await page.locator('[data-provenance] summary').click()
  await expect(page.getByText(copy.grid, { exact: true })).toBeVisible()
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size, hasTouch: viewport.hasTouch })

    for (const copy of locales) {
      test(`C1 ${copy.code}: ${copy.path} consults a confirmed coordinate for 2, 4 and 6 hours and its days without the map`, async ({ page, location }) => {
        const payloads = observeEvaluations(page)
        await page.goto(copy.path)
        await expect(page.locator('html')).toHaveAttribute('lang', copy.code)

        await confirmPoint(page, location, copy, payloads)
        await changeDaysAndDurations(page, location, copy)
        await openDetails(page, copy)

        expect(payloads).toEqual(([2, 4, 6] as const).map((hours) => coordinateRequest(pointA, hours)))
        await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(1)
        expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
        expect(location.cartography.foreign).toEqual([])
        location.expectClean()
      })
    }
  })
}
