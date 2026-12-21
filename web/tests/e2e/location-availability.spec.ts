/**
 * S1–S6: conditions, provenance and distinct availability outcomes (AC 5–10).
 * Real generated pages consume scripted API answers; expected text and times
 * are literal, independent of application formatters and locale imports.
 */
import { expect, type Page } from '@playwright/test'

import { evaluationRefusal, insufficientHorizonEvaluation, noHorizonEvaluation, noUsableRunEvaluation, temporaryFailureEvaluation } from '../support/location-answers'
import { coordinateAnswer, coordinateRequest, essentialEvaluation, noFavourableEvaluation, oldPartialEvaluation, pointA } from '../support/location-coordinate-answers'
import { evaluationPath, test, type LocationFixture } from '../support/location-fixtures'

const gl = { path: '/localizacions/', latitude: 'Latitude', longitude: 'Lonxitude', confirm: 'Consultar o punto', duration: 'Duración das xanelas', day: 'Día' }
const es = { path: '/es/localizaciones/', latitude: 'Latitud', longitude: 'Longitud', confirm: 'Consultar el punto', duration: 'Duración de las ventanas', day: 'Día' }
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] ol > li > button')
const status = (page: Page) => page.locator('[data-consultation-status]')

/** Confirms only after entering both decimal styles; no evaluation may precede it. */
async function confirm(page: Page, copy: typeof gl): Promise<void> {
  const requests: string[] = []
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === evaluationPath) requests.push(request.url())
  })
  await page.goto(copy.path)
  await page.getByLabel(copy.latitude, { exact: true }).fill('42,8806')
  await page.getByLabel(copy.longitude, { exact: true }).fill('-8.5457')
  expect(requests).toEqual([])
  await page.getByRole('button', { name: copy.confirm, exact: true }).click()
}

/** Empty outcomes retain the confirmed selection, not a candidate day or old weather. */
async function expectEmpty(page: Page, copy: typeof gl, hours: string, message: string): Promise<void> {
  await expect(status(page)).toHaveText(message)
  await expect(page.locator('[data-confirmed-point]')).toHaveText(copy === gl
    ? 'Punto consultado: latitude 42.8806, lonxitude -8.5457'
    : 'Punto consultado: latitud 42.8806, longitud -8.5457')
  await expect(page.getByLabel(copy.duration, { exact: true })).toHaveValue(hours)
  await expect(rows(page)).toHaveCount(0)
  await expect(page.getByRole('group', { name: copy.day, exact: true })).toHaveCount(0)
  await expect(page.locator('[data-day-status]')).toBeEmpty()
  await expect(page).toHaveURL(new RegExp(`#lat=42.8806&lon=-8.5457&durationHours=${hours}$`))
}

/** Every scenario preserves strict request/error accounting and never reloads the map loaded on opening. */
async function expectClean(page: Page, location: LocationFixture): Promise<void> {
  await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(1)
  expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
  location.expectClean()
}

/** Old age and partial effective coordinates stay distinct from the consultation time. */
async function expectOldProvenance(page: Page): Promise<void> {
  const context = page.locator('[data-consultation-context]')
  await expect(context.getByText('Consulta feita o mércores, 21/10/2026, 09:00 (UTC+02:00).', { exact: true })).toBeVisible()
  await context.locator('summary').filter({ hasText: 'Predición e coordenadas do modelo' }).press('Enter')
  await expect(context.getByText('Predición WRF 1km da execución do luns, 19/10/2026, 14:00 (UTC+02:00), con 43 h de antigüidade.', { exact: true })).toBeVisible()
  await expect(context.getByText('Esta execución é antiga: debería existir unha máis recente.', { exact: true })).toBeVisible()
  await expect(page.locator('[data-provenance-selected] > :is(dt, dd)')).toHaveText(['Punto escollido', 'latitude 42.8806, lonxitude -8.5457'])
  await expect(page.locator('[data-provenance-queried] > :is(dt, dd)')).toHaveText(['Punto consultado na predición', 'latitude 42.8828, lonxitude -8.544'])
  await expect(page.locator('[data-provenance-effective] > :is(dt, dd)')).toHaveText([
    'Temperatura do aire', 'latitude 42.8846, lonxitude -8.5432',
    'Velocidade do vento', 'latitude 42.8801, lonxitude -8.5468',
  ])
  await page.locator('[data-provenance] summary').click()
  await expect(page.getByText('Para consultar a predición, o punto escollido lévase ao centro da súa cela de 500 m, que pode estar a uns 354 m del como moito.', { exact: true })).toBeVisible()
  await expect(page.getByText('A predición corresponde a estas coordenadas, non a toda a zona arredor nin exactamente ao punto escollido.', { exact: true })).toBeVisible()
  await expect(page.locator('[data-methodology-identity]')).toContainText('hiking-v1')
  await page.locator('[data-methodology] summary').click()
  await expect(page.getByText('Valórase un único punto durante toda a xanela, sen supoñer cando se chega a el nin percorrer ningunha ruta.', { exact: false })).toBeVisible()
  await expect(page.getByText('Non se compara a cota de neve coa altitude do punto. Que non haxa aviso de neve non significa que non haxa neve.', { exact: true })).toBeVisible()
  await expect(page.getByText('A predición é unha estimación con incerteza, non unha observación. Unha categoría favorable non garante o tempo futuro nin certifica que a actividade sexa segura nin que o lugar sexa practicable. Tampouco indica ningunha ruta nin garante que se poida acceder ao lugar.', { exact: true })).toBeVisible()
}

/** All categories retain their own evidence; favourable/incomplete windows invent no limiter. */
async function expectConditions(page: Page): Promise<void> {
  const candidates = rows(page)
  const panel = page.locator('[data-candidate-panel]')
  await expect(candidates.locator('time:first-child')).toHaveText(['10:00', '11:00', '12:00', '13:00'])
  await expect(page.locator('h4.candidate-day-heading')).toHaveText('mércores, 21/10/2026 (UTC+02:00)')
  await expect(candidates).toHaveText([
    /^10:00–\d\d:00 Favorable$/, /^11:00–\d\d:00 Mixta Factor limitante: vento$/,
    /^12:00–\d\d:00 Desfavorable Factor limitante: precipitación$/,
    /^13:00–\d\d:00 Valoración incompleta$/,
  ])
  await expect(candidates.nth(0)).toHaveAttribute('aria-pressed', 'true')
  await expect(panel).toHaveCount(1)
  await expect(panel.locator('[data-principal]')).toHaveCount(0)
  const labels = panel.locator('[data-indicator] > p:first-child')
  await expect(labels.locator(':scope > span:first-child')).toHaveText(['Precipitación', 'Vento', 'Temperatura', 'Luz diúrna'])
  await expect(labels.locator('.category-mark')).toHaveText(Array(4).fill('Favorable'))
  await expect(panel.locator('[data-indicator="temperature"]')).toContainText('14,5 °C')
  await expect(panel.locator('[data-snow]')).toContainText('Sen datos nin avisos de cota de neve para este tramo.')
  await candidates.nth(1).click()
  await expect(candidates.nth(0)).toHaveAttribute('aria-pressed', 'false')
  await expect(panel.locator('[data-principal]')).toContainText('Vento de 38 km/h, dirección 270°')
  await candidates.nth(2).click()
  await expect(panel.locator('[data-principal]')).toContainText('Chuvia prevista de 6,2 mm/h')
  await candidates.nth(3).click()
  await expect(panel.locator('[data-principal]')).toHaveCount(0)
  await expect(panel.locator('[data-indicator="precipitation"]')).toContainText('a fonte non enviou este dato')
  await expect(panel.locator('[data-indicator="precipitation"] time')).toHaveAttribute('datetime', '2026-10-21T11:00:00Z')
  await expect(panel.locator('[data-indicator="precipitation"]')).toContainText('Sen datos dispoñibles.')
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('S1 gl: old partial forecast retains categories, independent conditions and provenance', async ({ page, location }) => {
    const request = coordinateRequest(pointA)
    location.answerEvaluation(request, coordinateAnswer(request, oldPartialEvaluation()))
    location.answerEvaluation(coordinateRequest(pointA, 4), coordinateAnswer(coordinateRequest(pointA, 4), essentialEvaluation(4)))
    await confirm(page, gl)
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expectOldProvenance(page)
    await expectConditions(page)
    await page.getByRole('group', { name: gl.day, exact: true }).locator('[data-day-date="2026-10-22"]').press('Enter')
    await expect(rows(page)).toHaveCount(1)
    await expect(rows(page).nth(0)).toHaveAttribute('aria-pressed', 'true')
    await page.getByRole('group', { name: gl.day, exact: true }).locator('[data-day-date="2026-10-21"]').press('Enter')
    await expect(rows(page)).toHaveCount(4)
    await expect(rows(page).nth(0)).toHaveAttribute('aria-pressed', 'true')
    await rows(page).nth(1).click()
    await page.getByLabel(gl.duration, { exact: true }).selectOption('4')
    await expect(page.getByRole('heading', { name: 'Tramos do día 4 h', exact: true })).toBeVisible()
    await expect(page.locator('[data-candidate-panel]')).toHaveCount(1)
    await expect(rows(page).nth(1)).not.toHaveAttribute('aria-pressed', 'true')
    await expectClean(page, location)
  })

  test('S4 es: exhausted horizon explains the empty result and allows update', async ({ page, location }) => {
    const request = coordinateRequest(pointA)
    location.answerEvaluation(request, coordinateAnswer(request, noHorizonEvaluation()))
    location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(2)))
    await confirm(page, es)
    await expectEmpty(page, es, '2', 'La predicción solo cubre horas que ya han pasado. No quedan tramos por valorar.')
    await expect(page.locator('[data-consultation-context]')).toContainText('Predicción WRF 1km de la ejecución del miércoles, 21/10/2026, 02:00 (UTC+02:00), con 7 h de antigüedad.')
    await page.getByRole('button', { name: 'Actualizar', exact: true }).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
    await expect(rows(page)).toHaveCount(4)
    await expectClean(page, location)
  })

  test('S5 gl: insufficient horizon recovers when a shorter duration is selected', async ({ page, location }) => {
    location.answerEvaluation(coordinateRequest(pointA, 6), coordinateAnswer(coordinateRequest(pointA, 6), insufficientHorizonEvaluation()))
    location.answerEvaluation(coordinateRequest(pointA, 2), coordinateAnswer(coordinateRequest(pointA, 2), essentialEvaluation(2)))
    await page.goto(gl.path)
    await page.getByLabel(gl.duration, { exact: true }).selectOption('6')
    await page.getByLabel(gl.latitude, { exact: true }).fill('42,8806')
    await page.getByLabel(gl.longitude, { exact: true }).fill('-8.5457')
    await page.getByRole('button', { name: gl.confirm, exact: true }).click()
    await expectEmpty(page, gl, '6', 'A predición non chega para valorar un tramo completo de 6 horas.')
    await expect(page.getByRole('button', { name: 'Actualizar', exact: true })).toBeEnabled()
    await page.getByLabel(gl.duration, { exact: true }).selectOption('2')
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expect(rows(page)).toHaveCount(4)
    await expect(page.getByRole('group', { name: gl.day, exact: true }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-21')
    await expectClean(page, location)
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('S2 es: no favourable candidate still lists every returned window', async ({ page, location }) => {
    const request = coordinateRequest(pointA)
    location.answerEvaluation(request, coordinateAnswer(request, noFavourableEvaluation()))
    await confirm(page, es)
    await expect(status(page)).toHaveText('No hay tramos favorables. Elige un día para ver la valoración de cada tramo.')
    await expect(rows(page)).toHaveCount(3)
    await expect(rows(page)).toHaveText([
      '11:00–13:00 Mixta Factor limitante: viento',
      '12:00–14:00 Desfavorable Factor limitante: precipitación',
      '13:00–15:00 Valoración incompleta',
    ])
    await expect(page.getByRole('group', { name: es.day, exact: true }).getByRole('button')).toHaveText(['miércoles, 21/10/2026'])
    await expect(page.getByRole('button', { name: 'Actualizar', exact: true })).toBeEnabled()
    await expectClean(page, location)
  })

  test('S3 gl: no usable run retains point and duration and allows update', async ({ page, location }) => {
    const request = coordinateRequest(pointA)
    location.answerEvaluation(request, coordinateAnswer(request, noUsableRunEvaluation()))
    location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(2)))
    await confirm(page, gl)
    await expectEmpty(page, gl, '2', 'Aínda non hai predición para este punto. Non podemos valorar os tramos.')
    await expect(page.locator('[data-consultation-context]')).toContainText('Consulta feita o mércores, 21/10/2026, 09:00 (UTC+02:00).')
    await expect(page.locator('[data-provenance], [data-methodology]')).toHaveCount(0)
    await page.getByRole('button', { name: 'Actualizar', exact: true }).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expect(rows(page)).toHaveCount(4)
    await expectClean(page, location)
  })

  test('S6 es: temporary failure and busy keep the selection for explicit retry', async ({ page, location }) => {
    const request = coordinateRequest(pointA)
    location.answerEvaluation(request, coordinateAnswer(request, temporaryFailureEvaluation()))
    location.answerEvaluation(request, evaluationRefusal('busy'))
    location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(2)))
    await confirm(page, es)
    await expectEmpty(page, es, '2', 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.')
    await expect(page.getByRole('button', { name: 'Actualizar', exact: true })).toHaveCount(0)
    await page.getByRole('button', { name: 'Reintentar', exact: true }).click()
    await expectEmpty(page, es, '2', 'El servicio está ocupado en este momento. Inténtalo de nuevo en unos segundos.')
    await page.getByRole('button', { name: 'Reintentar', exact: true }).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
    await expect(rows(page)).toHaveCount(4)
    await expect(page.locator('[data-previous-result]')).toHaveCount(0)
    await expectClean(page, location)
  })
})
