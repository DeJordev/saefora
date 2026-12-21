/**
 * M6–M9, refusals and map failures beside the HTML consultation: a point
 * prepared on the map outside Galicia is refused under its own identity,
 * without relocation or old weather, and corrected (M6); unavailable
 * eligibility is a retryable failure that keeps point and duration (M7); a
 * failed map style (M8) and a lost WebGL context (M9) remove only the map,
 * which loads on opening and retries on request at the latest confirmed point.
 *
 * Refusals are scripted API answers: the browser proves their presentation,
 * not the server's geographic admission. The style failure is the fixture's
 * 500; the context loss is the browser's own WEBGL_lose_context fault on the
 * real canvas. Expected text and coordinates are literal; views are checked
 * through where the reviewed zoom draws a known coordinate.
 */
import { expect, type Page, type Request } from '@playwright/test'

import type { Coordinate } from '../../generated/types.gen'
import { evaluationAnswer, evaluationRefusal } from '../support/location-answers'
import { coordinateAnswer, coordinateRequest, essentialEvaluation, pointA, pointBEvaluation } from '../support/location-coordinate-answers'
import { evaluationPath, test } from '../support/location-fixtures'
import { centreOn, degreesPerPixel, pointAt, screenOf, stableBox, withinPixels, type Box, type MapView, type ScreenPoint } from '../support/location-map-input'

/** The header's presentation of a prepared field: four decimals with a decimal comma. */
const headerAxis = (value: string) => Number(value).toFixed(4).replace('.', ',')

// The reviewed views: Galicia without a confirmed point, and the zoom over one.
const galicia: MapView = { center: { latitude: 42.8, longitude: -8.0 }, zoom: 6.5 }
const over = (center: Coordinate): MapView => ({ center, zoom: 12 })
// Markers, clicks and taps land on whole CSS pixels.
const PIXEL_TOLERANCE = 1
// Tui, in Galicia on the Miño, and Valença do Minho, in Portugal on the opposite bank.
const tui: Coordinate = { latitude: 42.0475, longitude: -8.6439 }
const valenca: Coordinate = { latitude: 42.0275, longitude: -8.6436 }

const gl = { latitude: 'Latitude', longitude: 'Lonxitude', confirm: 'Consultar o punto', ready: 'Mapa cargado.' }
const es = { latitude: 'Latitud', longitude: 'Longitud', confirm: 'Consultar el punto', ready: 'Mapa cargado.' }
type Copy = typeof gl

function observeEvaluations(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === evaluationPath) requests.push(request)
  })
  return requests
}

const payloads = (requests: readonly Request[]) => requests.map((request) => request.postDataJSON() as unknown)
const mapStatus = (page: Page) => page.locator('[data-location-map]').getByRole('status')
const mapControl = (page: Page) => page.locator('[data-map-control]')
const mapCanvas = (page: Page) => page.locator('[data-map-canvas] canvas')
const marker = (page: Page, role: 'confirmed' | 'draft') => page.locator(`[data-map-canvas] [data-marker-role="${role}"]`)
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const status = (page: Page) => page.locator('[data-consultation-status]')
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] ol > li > button')
const centreOf = (box: Box): ScreenPoint => ({ x: box.width / 2, y: box.height / 2 })
const confirmButton = (page: Page, copy: Copy) => page.getByRole('button', { name: copy.confirm, exact: true })

async function enter(page: Page, copy: Copy, latitude: string, longitude: string): Promise<void> {
  await field(page, copy.latitude).fill(latitude)
  await field(page, copy.longitude).fill(longitude)
}

/** Returns the canvas box, scrolled into view, once the map loaded on opening is ready. */
async function loadedMap(page: Page, copy: Copy): Promise<Box> {
  await expect(mapStatus(page)).toHaveText(copy.ready)
  await mapCanvas(page).scrollIntoViewIfNeeded()
  return stableBox(page, mapCanvas(page))
}

/** Retries a failed map from its control and returns its canvas box once ready; the control keeps focus. */
async function retryMap(page: Page, copy: Copy): Promise<Box> {
  await mapControl(page).focus()
  await page.keyboard.press('Enter')
  await expect(mapStatus(page)).toHaveText(copy.ready)
  await expect(mapControl(page)).toBeFocused()
  await mapCanvas(page).scrollIntoViewIfNeeded()
  return stableBox(page, mapCanvas(page))
}

/** The marker of `role` settles within a pixel of `position` on the canvas. */
async function expectMarker(page: Page, role: 'confirmed' | 'draft', position: ScreenPoint): Promise<void> {
  await expect(async () => {
    const at = await centreOn(page, mapCanvas(page), marker(page, role))
    expect(withinPixels(at, position, PIXEL_TOLERANCE), `${role} marker at ${JSON.stringify(at)}, expected ${JSON.stringify(position)}`).toBe(true)
  }).toPass({ timeout: 5_000 })
}

/**
 * Clicks or taps the canvas pixel where `view` draws `target` and returns the
 * prepared fields, which must hold the coordinate under that pixel.
 */
async function prepareOnMap(page: Page, copy: Copy, view: MapView, target: Coordinate, prepared: string): Promise<{ latitude: string, longitude: string }> {
  await mapCanvas(page).scrollIntoViewIfNeeded()
  const box = await stableBox(page, mapCanvas(page))
  const exact = screenOf(view, box, target)
  const aim = { x: Math.round(exact.x), y: Math.round(exact.y) }
  await mapCanvas(page).click({ position: aim })
  await expect(mapStatus(page)).toHaveText(prepared)
  const fields = { latitude: await field(page, copy.latitude).inputValue(), longitude: await field(page, copy.longitude).inputValue() }
  const expected = pointAt(view, box, aim)
  const allowed = degreesPerPixel(expected.latitude, view.zoom)
  expect(Math.abs(Number(fields.latitude) - expected.latitude), `latitude ${fields.latitude}`).toBeLessThanOrEqual(allowed.latitude * PIXEL_TOLERANCE)
  expect(Math.abs(Number(fields.longitude) - expected.longitude), `longitude ${fields.longitude}`).toBeLessThanOrEqual(allowed.longitude * PIXEL_TOLERANCE)
  await expectMarker(page, 'draft', aim)
  return fields
}

/**
 * Loses the WebGL context of the real map canvas through the standard
 * WEBGL_lose_context extension, the browser's own simulation of a GPU fault.
 */
async function loseWebGLContext(page: Page): Promise<void> {
  await mapCanvas(page).evaluate((canvas: HTMLCanvasElement) => {
    const context = canvas.getContext('webgl2') ?? canvas.getContext('webgl')
    const fault = context?.getExtension('WEBGL_lose_context')
    if (!fault) throw new Error('the map canvas offers no WEBGL_lose_context extension')
    fault.loseContext()
  })
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('M6 gl: a confirmed point outside Galicia is refused without relocation or old weather and its correction succeeds', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const inside = coordinateRequest(tui)
    location.answerEvaluation(inside, evaluationAnswer(inside))
    await page.goto('/localizacions/')
    await enter(page, gl, '42.0475', '-8.6439')
    await confirmButton(page, gl).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expect(rows(page)).toHaveCount(4)
    const box = await loadedMap(page, gl)

    // A click across the river prepares that exterior point; confirming it is refused as it is.
    const exterior = await prepareOnMap(page, gl, over(tui), valenca, 'Punto preparado nos campos de coordenadas. Confírmao para consultar o tempo.')
    const outside = { latitude: Number(exterior.latitude), longitude: Number(exterior.longitude), durationHours: 2 } as const
    location.answerEvaluation(outside, evaluationRefusal('outside_galicia'))
    location.answerEvaluation(inside, evaluationAnswer(inside))
    await confirmButton(page, gl).click()
    await expect(status(page)).toHaveText('O punto está fóra de Galicia. Sae Fora só valora puntos situados en Galicia.')
    await expect(page.locator('[data-confirmed-point]')).toHaveText(`Punto consultado: latitude ${headerAxis(exterior.latitude)}, lonxitude ${headerAxis(exterior.longitude)}`)
    await expect(page).toHaveURL(new RegExp(`/localizacions/#lat=${exterior.latitude}&lon=${exterior.longitude}&durationHours=2$`))
    await expect(field(page, gl.latitude)).toHaveValue(exterior.latitude)
    await expect(field(page, gl.longitude)).toHaveValue(exterior.longitude)
    await expect(field(page, gl.latitude)).toBeEditable()

    // Tui's weather is gone, nothing is offered to retry and the map marks the refused point, not a nearby admitted one.
    await expect(rows(page)).toHaveCount(0)
    await expect(page.getByRole('heading', { name: 'Tramos do día 2 h', exact: true })).toHaveCount(0)
    await expect(page.locator('[data-retry], [data-refresh]')).toHaveCount(0)
    await expectMarker(page, 'confirmed', centreOf(box))
    await expect(marker(page, 'draft')).toHaveCount(0)
    await enter(page, gl, '42.0475', '-8.6439')
    await expectMarker(page, 'draft', screenOf(over(outside), box, tui))

    await confirmButton(page, gl).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expect(page.locator('[data-confirmed-point]')).toHaveText('Punto consultado: latitude 42,0475, lonxitude -8,6439')
    await expect(rows(page)).toHaveCount(4)
    await expectMarker(page, 'confirmed', centreOf(box))
    expect(payloads(requests)).toEqual([inside, outside, inside])
    expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
    location.expectClean()
  })

  test('M9 es: a lost WebGL context removes the map, reclaims focus only from inside it and keeps drafts, weather and confirmation', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const [confirmA, edited] = [coordinateRequest(pointA), coordinateRequest({ latitude: 42.8906, longitude: -8.5457 })]
    location.answerEvaluation(confirmA, coordinateAnswer(confirmA, essentialEvaluation(2)))
    location.answerEvaluation(edited, coordinateAnswer(edited, pointBEvaluation(2)))
    const failed = 'No ha sido posible mostrar el mapa. La consulta sigue disponible en esta página.'
    await page.goto('/es/localizaciones/')
    await enter(page, es, '42.8806', '-8.5457')
    await confirmButton(page, es).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')

    /** The map is gone and announced as failed; the draft and A's weather remain. */
    const expectOnlyTheMapLost = async () => {
      await expect(mapStatus(page)).toHaveText(failed)
      await expect(page.locator('[data-map-canvas]')).toHaveCount(0)
      await expect(mapControl(page)).toHaveText('Reintentar mapa')
      await expect(mapControl(page)).not.toHaveAttribute('aria-disabled')
      await expect(field(page, es.latitude)).toHaveValue('42.8906')
      await expect(field(page, es.longitude)).toHaveValue('-8.5457')
      await expect(page.locator('[data-confirmed-point]')).toHaveText('Punto consultado: latitud 42,8806, longitud -8,5457')
      await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
      await expect(rows(page)).toHaveCount(4)
    }

    // Lost while focus is inside the map: focus moves to the control that retries it.
    let box = await loadedMap(page, es)
    await field(page, es.latitude).fill('42.8906')
    await expectMarker(page, 'draft', screenOf(over(pointA), box, { latitude: 42.8906, longitude: -8.5457 }))
    await mapCanvas(page).focus()
    await expect(mapCanvas(page)).toBeFocused()
    await loseWebGLContext(page)
    await expectOnlyTheMapLost()
    await expect(mapControl(page)).toBeFocused()

    // Retried on request and lost while focus is elsewhere: focus stays where it was.
    box = await retryMap(page, es)
    await expectMarker(page, 'confirmed', centreOf(box))
    await field(page, es.latitude).focus()
    await loseWebGLContext(page)
    await expectOnlyTheMapLost()
    await expect(field(page, es.latitude)).toBeFocused()

    await confirmButton(page, es).click()
    await expect(status(page)).toHaveText('Valoración cargada: 2 ventanas candidatas en total.')
    await expect(page.locator('[data-confirmed-point]')).toHaveText('Punto consultado: latitud 42,8906, longitud -8,5457')
    expect(payloads(requests)).toEqual([confirmA, edited])
    expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL, location.cartography.styleURL])
    location.expectClean()
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('M7 es: unavailable eligibility is a retryable failure that keeps the point and duration', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    await page.goto('/es/localizaciones/')
    await page.getByLabel('Duración de las ventanas', { exact: true }).selectOption('4')
    const box = await loadedMap(page, es)
    const point = await prepareOnMap(page, es, galicia, pointA, 'Punto preparado en los campos de coordenadas. Confírmalo para consultar el tiempo.')
    const request = { latitude: Number(point.latitude), longitude: Number(point.longitude), durationHours: 4 } as const
    location.answerEvaluation(request, evaluationRefusal('eligibility_unavailable'))
    location.answerEvaluation(request, evaluationAnswer(request))

    // A technical failure, not the exterior refusal: the selection stays and a retry is offered.
    await confirmButton(page, es).click()
    await expect(status(page)).toHaveText('No ha sido posible comprobar si el punto está en Galicia. Inténtalo de nuevo.')
    const retained = async () => {
      await expect(page.locator('[data-confirmed-point]')).toHaveText(`Punto consultado: latitud ${headerAxis(point.latitude)}, longitud ${headerAxis(point.longitude)}`)
      await expect(page.getByLabel('Duración de las ventanas', { exact: true })).toHaveValue('4')
      await expect(page).toHaveURL(new RegExp(`/es/localizaciones/#lat=${point.latitude}&lon=${point.longitude}&durationHours=4$`))
      await expectMarker(page, 'confirmed', centreOf(box))
    }
    await retained()
    await expect(rows(page)).toHaveCount(0)

    const retry = page.getByRole('button', { name: 'Reintentar', exact: true })
    await retry.click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
    await expect(page.getByRole('heading', { name: 'Tramos del día 4 h', exact: true })).toBeVisible()
    await expect(retry).toBeFocused()
    await retained()
    expect(payloads(requests)).toEqual([request, request])
    location.expectClean()
  })

  test('M8 gl: a map style failing on opening keeps drafts and the HTML consultation, and an explicit retry shows the latest confirmed point', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const confirmA = coordinateRequest(pointA)
    location.answerEvaluation(confirmA, coordinateAnswer(confirmA, essentialEvaluation(2)))
    location.failMapStyle()
    await page.goto('/localizacions/')
    await enter(page, gl, '42,8806', '-8.5457')

    const expectFailedOnce = async () => {
      await expect(mapStatus(page)).toHaveText('Non foi posible mostrar o mapa. A consulta segue dispoñible nesta páxina.')
      await expect(mapControl(page)).toHaveText('Reintentar mapa')
      await expect(mapControl(page)).not.toHaveAttribute('aria-disabled')
      await expect(page.locator('[data-map-canvas]')).toHaveCount(0)
      expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
    }
    await expectFailedOnce()
    await expect(mapControl(page)).not.toBeFocused()
    await expect(field(page, gl.latitude)).toHaveValue('42,8806')
    await expect(field(page, gl.longitude)).toHaveValue('-8.5457')

    // The whole consultation works without the map, which is never retried on its own.
    await confirmButton(page, gl).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await page.getByRole('group', { name: 'Día', exact: true }).locator('[data-day-date="2026-10-22"]').press('Enter')
    await expect(rows(page)).toHaveCount(1)
    await expect(page).toHaveURL(/\/localizacions\/#lat=42\.8806&lon=-8\.5457&durationHours=2&date=2026-10-22$/)
    await expectFailedOnce()

    // Retried on request with the style available again, the map opens over the point confirmed meanwhile.
    location.cartography.failStyle = false
    const box = await retryMap(page, gl)
    await expect(mapControl(page)).toHaveText('Reintentar mapa')
    await expectMarker(page, 'confirmed', centreOf(box))
    await field(page, gl.latitude).fill('42.8906')
    await expectMarker(page, 'draft', screenOf(over(pointA), box, { latitude: 42.8906, longitude: -8.5457 }))
    expect(payloads(requests)).toEqual([confirmA])
    expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL, location.cartography.styleURL])
    location.expectClean()
  })
})
