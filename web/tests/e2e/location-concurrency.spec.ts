/**
 * R1–R4: replacement of pending consultations and same-point refresh (AC 5,
 * 9, 10). Holds expose when the page made each request and when its answer
 * settled, so loading is asserted before release and the final point,
 * weather, notice, fragment and focus after an obsolete answer settles. The
 * page cancels a superseded request, so the browser may never deliver its
 * answer: each such request is expected aborted by identity, and the
 * owner-level late-settlement regressions stay in the component tests.
 * Expected text, payloads and fragments are literal.
 */
import { expect, type Page, type Request } from '@playwright/test'

import { temporaryFailureEvaluation } from '../support/location-answers'
import {
  coordinateAnswer, coordinateRequest, essentialEvaluation, pointA, pointB, pointBEvaluation, refreshedAt, refreshedEvaluation, refreshedNoHorizonEvaluation,
} from '../support/location-coordinate-answers'
import { evaluationPath, test, type Hold, type LocationFixture } from '../support/location-fixtures'

const gl = {
  path: '/localizacions/', latitude: 'Latitude', longitude: 'Lonxitude', confirm: 'Consultar o punto', duration: 'Duración das xanelas',
  loading: 'Consultando a valoración meteorolóxica do punto.',
  pointA: 'Punto consultado: latitude 42.8806, lonxitude -8.5457',
  pointB: 'Punto consultado: latitude 43.0121, lonxitude -7.5558',
}
const es = {
  path: '/es/localizaciones/', latitude: 'Latitud', longitude: 'Longitud', confirm: 'Consultar el punto', duration: 'Duración de las ventanas',
  loading: 'Consultando la valoración meteorológica del punto.',
  pointA: 'Punto consultado: latitud 42.8806, longitud -8.5457',
  pointB: 'Punto consultado: latitud 43.0121, longitud -7.5558',
}
type Copy = typeof gl

const fragmentA = '#lat=42.8806&lon=-8.5457&durationHours=2'
const fragmentB = '#lat=43.0121&lon=-7.5558&durationHours=2'
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] > ol > li')
const status = (page: Page) => page.locator('[data-consultation-status]')
const previous = (page: Page) => page.locator('[data-previous-result]')
const context = (page: Page) => page.locator('[data-consultation-context]')
const historyLength = (page: Page) => page.evaluate(() => history.length)

/** Evaluation requests the page makes, in order, kept as request objects. */
function observeEvaluations(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === evaluationPath) requests.push(request)
  })
  return requests
}

/** Enters a point with a decimal comma for latitude and a point for longitude, then confirms it. */
async function confirmPoint(page: Page, copy: Copy, latitude: string, longitude: string): Promise<void> {
  await page.getByLabel(copy.latitude, { exact: true }).fill(latitude)
  await page.getByLabel(copy.longitude, { exact: true }).fill(longitude)
  await page.getByRole('button', { name: copy.confirm, exact: true }).click()
}

/** Point B's own windows: its one day, its two daylit starts and nothing of A. */
async function expectPointB(page: Page, copy: Copy, day: string, loaded: string): Promise<void> {
  await expect(status(page)).toHaveText(loaded)
  await expect(page.locator('[data-confirmed-point]')).toHaveText(copy.pointB)
  await expect(rows(page)).toHaveText([
    new RegExp(`^${day}, 11:00 \\(UTC\\+02:00\\) – 13:00 \\(UTC\\+02:00\\): Favorable\\.`),
    new RegExp(`^${day}, 13:00 \\(UTC\\+02:00\\) – 15:00 \\(UTC\\+02:00\\): Favorable\\.`),
  ])
  await expect(rows(page).locator('[data-indicator="temperature"]').first()).toContainText('9,5 °C')
  await expect(page.locator('[data-provenance-queried]')).toContainText('43.0121')
  await expect(page.getByText('14,5 °C')).toHaveCount(0)
  await expect(previous(page)).toHaveCount(0)
  await expect(page).toHaveURL(new RegExp(`${copy.path}${fragmentB}$`))
}

const refreshedConsultation = 'Consulta realizada el miércoles, 21/10/2026, 10:00 (UTC+02:00).'

/**
 * A pending refresh admits no second activation and presents the accepted
 * result as previous; its temporary failure keeps that result and original
 * consultation time, and the retry replaces it with the newer run.
 */
async function refreshFailsThenRetries(page: Page, failing: Hold): Promise<void> {
  const update = page.getByRole('button', { name: 'Actualizar', exact: true })
  const retry = page.getByRole('button', { name: 'Reintentar', exact: true })
  await update.click()
  await failing.requested
  await update.press('Enter')
  await expect(update).toHaveAttribute('aria-disabled', 'true')
  await expect(status(page)).toHaveText('Actualizando la valoración meteorológica del punto.')
  await expect(previous(page)).toHaveText('Este es el resultado de la consulta anterior, conservado durante la actualización o tras un fallo temporal.')
  await expect(rows(page)).toHaveCount(4)
  failing.release()
  await failing.settled
  await expect(status(page)).toHaveText('No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.')
  await expect(previous(page)).toBeVisible()
  await expect(context(page)).toContainText('Consulta realizada el miércoles, 21/10/2026, 09:00 (UTC+02:00).')
  await expect(rows(page)).toHaveCount(4)
  await expect(update).toBeFocused()

  await retry.click()
  await expect(status(page)).toHaveText('Valoración cargada: 4 ventanas candidatas en total.')
  await expect(previous(page)).toHaveCount(0)
  await expect(context(page)).toContainText(refreshedConsultation)
  await expect(context(page)).toContainText('Predicción WRF 1km de la ejecución del miércoles, 21/10/2026, 08:00 (UTC+02:00), con 2 h de antigüedad.')
  await expect(rows(page)).toHaveCount(3)
  await expect(retry).toBeFocused()
}

/** Every scenario keeps strict request/error accounting and leaves the map inactive. */
async function expectClean(page: Page, location: LocationFixture): Promise<void> {
  await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(0)
  expect(location.cartography.styleRequests).toEqual([])
  location.expectClean()
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('R1 gl: point B replaces pending point A, whose later answer never replaces B', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const [holdA, holdB] = [location.hold(), location.hold()]
    location.answerEvaluation(coordinateRequest(pointA), coordinateAnswer(coordinateRequest(pointA), essentialEvaluation(2)), holdA)
    location.answerEvaluation(coordinateRequest(pointB), coordinateAnswer(coordinateRequest(pointB), pointBEvaluation(2)), holdB)
    await page.goto(gl.path)
    const entries = await historyLength(page)

    await confirmPoint(page, gl, '42,8806', '-8.5457')
    await holdA.requested
    await expect(status(page)).toHaveText(gl.loading)
    await expect(page.locator('[data-confirmed-point]')).toHaveText(gl.pointA)
    await confirmPoint(page, gl, '43,0121', '-7.5558')
    await holdB.requested
    location.expectFailures({ abortedRequests: [requests[0]!] })
    await expect(status(page)).toHaveText(gl.loading)
    await expect(page.locator('[data-confirmed-point]')).toHaveText(gl.pointB)

    holdA.release()
    await holdA.settled
    await expect(status(page)).toHaveText(gl.loading)
    await expect(rows(page)).toHaveCount(0)
    await expect(context(page)).toHaveCount(0)
    holdB.release()
    await holdB.settled

    await expectPointB(page, gl, 'xoves, 22\\/10\\/2026', 'Valoración cargada: 2 xanelas candidatas en total.')
    await expect(page.getByRole('button', { name: gl.confirm, exact: true })).toBeFocused()
    expect(await historyLength(page)).toBe(entries + 2)
    expect(requests.map((request) => request.postDataJSON())).toEqual([coordinateRequest(pointA), coordinateRequest(pointB)])
    await expectClean(page, location)
  })

  test('R4 es: refresh keeps the previous result through failure and retry, replaces it on success, even empty, and yields to a new point', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const request = coordinateRequest(pointA)
    const [failing, pendingRefresh] = [location.hold(), location.hold()]
    location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(2)))
    location.answerEvaluation(request, coordinateAnswer(request, temporaryFailureEvaluation()), failing)
    location.answerEvaluation(request, coordinateAnswer(request, refreshedEvaluation(), refreshedAt))
    location.answerEvaluation(request, coordinateAnswer(request, refreshedNoHorizonEvaluation(), refreshedAt))
    location.answerEvaluation(request, coordinateAnswer(request, refreshedEvaluation(), refreshedAt), pendingRefresh)
    location.answerEvaluation(coordinateRequest(pointB), coordinateAnswer(coordinateRequest(pointB), pointBEvaluation(2)))
    const update = page.getByRole('button', { name: 'Actualizar', exact: true })

    await page.goto(es.path)
    await confirmPoint(page, es, '42,8806', '-8.5457')
    await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
    const entries = await historyLength(page)

    await refreshFailsThenRetries(page, failing)

    await update.click()
    await expect(status(page)).toHaveText('La predicción disponible ya no cubre ninguna hora futura, por lo que no se ofrecen ventanas candidatas.')
    await expect(rows(page)).toHaveCount(0)
    await expect(previous(page)).toHaveCount(0)
    await expect(context(page)).toContainText(refreshedConsultation)
    await expect(page).toHaveURL(new RegExp(`${es.path}${fragmentA}$`))
    expect(await historyLength(page)).toBe(entries)

    await update.click()
    await pendingRefresh.requested
    await expect(previous(page)).toBeVisible()
    await confirmPoint(page, es, '43,0121', '-7.5558')
    location.expectFailures({ abortedRequests: [requests[4]!] })
    await expectPointB(page, es, 'jueves, 22\\/10\\/2026', 'Valoración cargada: 2 ventanas candidatas en total.')
    pendingRefresh.release()
    await pendingRefresh.settled
    await expectPointB(page, es, 'jueves, 22\\/10\\/2026', 'Valoración cargada: 2 ventanas candidatas en total.')
    await expect(update).toBeEnabled()
    expect(await historyLength(page)).toBe(entries + 1)
    expect(requests.map((sent) => sent.postDataJSON())).toEqual([request, request, request, request, request, coordinateRequest(pointB)])
    await expectClean(page, location)
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('R2 es: point B fails and is retried while A\'s weather never appears under B', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const [holdA, retried] = [location.hold(), location.hold()]
    location.answerEvaluation(coordinateRequest(pointA), coordinateAnswer(coordinateRequest(pointA), essentialEvaluation(2)), holdA)
    location.answerEvaluation(coordinateRequest(pointB), coordinateAnswer(coordinateRequest(pointB), temporaryFailureEvaluation()))
    location.answerEvaluation(coordinateRequest(pointB), coordinateAnswer(coordinateRequest(pointB), pointBEvaluation(2)), retried)
    const retry = page.getByRole('button', { name: 'Reintentar', exact: true })

    await page.goto(es.path)
    await confirmPoint(page, es, '42,8806', '-8.5457')
    await holdA.requested
    await confirmPoint(page, es, '43,0121', '-7.5558')
    location.expectFailures({ abortedRequests: [requests[0]!] })
    const failure = 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.'
    await expect(status(page)).toHaveText(failure)

    holdA.release()
    await holdA.settled
    await expect(status(page)).toHaveText(failure)
    await expect(page.locator('[data-confirmed-point]')).toHaveText(es.pointB)
    await expect(rows(page)).toHaveCount(0)
    await expect(previous(page)).toHaveCount(0)
    await expect(page.locator('[data-provenance-queried]')).toHaveCount(0)
    await expect(page.getByText('14,5 °C')).toHaveCount(0)

    await retry.click()
    await retried.requested
    await expect(status(page)).toHaveText(es.loading)
    await expect(rows(page)).toHaveCount(0)
    retried.release()
    await retried.settled
    await expectPointB(page, es, 'jueves, 22\\/10\\/2026', 'Valoración cargada: 2 ventanas candidatas en total.')
    await expect(retry).toBeFocused()
    expect(requests.map((request) => request.postDataJSON())).toEqual([coordinateRequest(pointA), coordinateRequest(pointB), coordinateRequest(pointB)])
    await expectClean(page, location)
  })

  test('R3 gl: a newer duration rejects the older duration\'s settlement', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const [four, six] = [location.hold(), location.hold()]
    for (const [hours, hold] of [[2, undefined], [4, four], [6, six]] as const) {
      const request = coordinateRequest(pointA, hours)
      location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(hours)), hold)
    }
    const duration = page.getByLabel(gl.duration, { exact: true })

    await page.goto(gl.path)
    await confirmPoint(page, gl, '42,8806', '-8.5457')
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    const entries = await historyLength(page)

    await duration.focus()
    await duration.selectOption('4')
    await four.requested
    await expect(status(page)).toHaveText(gl.loading)
    await duration.selectOption('6')
    await six.requested
    location.expectFailures({ abortedRequests: [requests[1]!] })
    four.release()
    await four.settled
    await expect(status(page)).toHaveText(gl.loading)
    await expect(rows(page)).toHaveCount(0)
    six.release()
    await six.settled

    await expect(page.getByRole('heading', { name: 'Xanelas candidatas de 6 horas', exact: true })).toBeVisible()
    await expect(status(page)).toHaveText('Valoración cargada: 4 xanelas candidatas en total.')
    await expect(rows(page)).toHaveText([
      /^mércores, 21\/10\/2026, 10:00 \(UTC\+02:00\) – 16:00 \(UTC\+02:00\): Favorable\./,
      /^mércores, 21\/10\/2026, 11:00 \(UTC\+02:00\) – 17:00 \(UTC\+02:00\): Mixta\./,
      /^mércores, 21\/10\/2026, 12:00 \(UTC\+02:00\) – 18:00 \(UTC\+02:00\): Desfavorable\./,
      /^mércores, 21\/10\/2026, 13:00 \(UTC\+02:00\) – 19:00 \(UTC\+02:00\): Valoración incompleta/,
    ])
    await expect(duration).toHaveValue('6')
    await expect(duration).toBeFocused()
    await expect(page).toHaveURL(/#lat=42.8806&lon=-8.5457&durationHours=6$/)
    expect(await historyLength(page)).toBe(entries)
    expect(requests.map((request) => request.postDataJSON())).toEqual(([2, 4, 6] as const).map((hours) => coordinateRequest(pointA, hours)))
    await expectClean(page, location)
  })
})
