/**
 * C1, the essential coordinate journey, in each localized page at a desktop
 * and a narrow width: decimals with a comma and a point, explicit
 * confirmation, loading before the held answer, the 2/4/6-hour sequence with
 * day preservation and fallback, condition and methodology disclosures, and
 * no cartography at any step. Expected text, instants and fragments are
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
    confirmed: 'Punto consultado: latitude 42.8806, lonxitude -8.5457',
    candidates: (hours: number) => `Xanelas candidatas de ${hours} horas`,
    firstDay: 'mércores, 21/10/2026',
    secondDay: 'xoves, 22/10/2026',
    secondDayShown: 'xoves, 22/10/2026: 1 xanela candidata.',
    fallback: 'O día seleccionado antes xa non ten xanelas candidatas. mércores, 21/10/2026: 4 xanelas candidatas.',
    sixHourRows: [
      'mércores, 21/10/2026, 10:00 (UTC+02:00) – 16:00 (UTC+02:00): Favorable.',
      'mércores, 21/10/2026, 11:00 (UTC+02:00) – 17:00 (UTC+02:00): Mixta. Condición limitante principal: vento.',
      'mércores, 21/10/2026, 12:00 (UTC+02:00) – 18:00 (UTC+02:00): Desfavorable. Condición limitante principal: precipitación.',
      'mércores, 21/10/2026, 13:00 (UTC+02:00) – 19:00 (UTC+02:00): Valoración incompleta: faltan datos necesarios e non se asigna categoría.',
    ],
    fourHourSecondDayRow: 'xoves, 22/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00): Favorable.',
    windConditions: 'Ver condicións da xanela mércores, 21/10/2026, 11:00 (UTC+02:00) – 17:00 (UTC+02:00)',
    windPrincipal: 'Condición limitante principal: vento',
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
    confirmed: 'Punto consultado: latitud 42.8806, longitud -8.5457',
    candidates: (hours: number) => `Ventanas candidatas de ${hours} horas`,
    firstDay: 'miércoles, 21/10/2026',
    secondDay: 'jueves, 22/10/2026',
    secondDayShown: 'jueves, 22/10/2026: 1 ventana candidata.',
    fallback: 'El día seleccionado antes ya no tiene ventanas candidatas. miércoles, 21/10/2026: 4 ventanas candidatas.',
    sixHourRows: [
      'miércoles, 21/10/2026, 10:00 (UTC+02:00) – 16:00 (UTC+02:00): Favorable.',
      'miércoles, 21/10/2026, 11:00 (UTC+02:00) – 17:00 (UTC+02:00): Mixta. Condición limitante principal: viento.',
      'miércoles, 21/10/2026, 12:00 (UTC+02:00) – 18:00 (UTC+02:00): Desfavorable. Condición limitante principal: precipitación.',
      'miércoles, 21/10/2026, 13:00 (UTC+02:00) – 19:00 (UTC+02:00): Valoración incompleta: faltan datos necesarios y no se asigna categoría.',
    ],
    fourHourSecondDayRow: 'jueves, 22/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00): Favorable.',
    windConditions: 'Ver condiciones de la ventana miércoles, 21/10/2026, 11:00 (UTC+02:00) – 17:00 (UTC+02:00)',
    windPrincipal: 'Condición limitante principal: viento',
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
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] > ol > li')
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
  await expect(page.getByLabel(copy.day, { exact: true }).locator('option')).toHaveText([copy.firstDay, copy.secondDay])
  await expect(rows(page)).toHaveCount(4)
  await expect(page).toHaveURL(new RegExp(`${copy.path}${fragment.two}$`))
  expect(await historyLength(page)).toBe(entries + 1)
}

/** Shows the second day, which a longer duration keeps while it has candidates and six hours lose. */
async function changeDaysAndDurations(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const entries = await historyLength(page)
  await page.getByLabel(copy.day, { exact: true }).selectOption('2026-10-22')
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
  await expect(page.getByLabel(copy.day, { exact: true })).toHaveValue('2026-10-22')
  await expect(rows(page)).toHaveText([copy.fourHourSecondDayRow].map(rowStart))
  await expect(page).toHaveURL(new RegExp(`${fragment.fourSecondDay}$`))

  await page.getByLabel(copy.duration, { exact: true }).selectOption('6')
  await expect(page.getByRole('heading', { name: copy.candidates(6), exact: true })).toBeVisible()
  await expect(status(page)).toHaveText(copy.loaded(4))
  await expect(dayStatus(page)).toHaveText(copy.fallback)
  await expect(page.getByLabel(copy.day, { exact: true }).locator('option')).toHaveText([copy.firstDay])
  await expect(rows(page)).toHaveText(copy.sixHourRows.map(rowStart))
  await expect(page).toHaveURL(new RegExp(`${fragment.six}$`))
  expect(await historyLength(page)).toBe(entries)
}

/** A row also contains its closed disclosure, so only its leading summary is compared. */
function rowStart(row: string): RegExp {
  return new RegExp(`^${row.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`)
}

/** Opens one window's conditions and the applied methodology; neither requests anything. */
async function openDetails(page: Page, copy: Copy): Promise<void> {
  const conditions = rows(page).filter({ has: page.getByLabel(copy.windConditions, { exact: true }) })
  await page.getByLabel(copy.windConditions, { exact: true }).click()
  await expect(conditions.locator('[data-principal]')).toContainText(copy.windPrincipal)
  await expect(conditions.locator('[data-principal]')).toContainText('38 km/h')

  const methodology = page.locator('[data-methodology]')
  await methodology.getByText(copy.methodology, { exact: true }).click()
  await expect(methodology.getByText(copy.methodologyWindow)).toBeVisible()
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
        await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(0)
        expect(location.cartography.styleRequests).toEqual([])
        expect(location.cartography.foreign).toEqual([])
        location.expectClean()
      })
    }
  })
}
