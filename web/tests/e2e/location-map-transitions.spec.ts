/**
 * M2–M5, the active location map across transitions: confirmed points opened
 * by confirmation and history recentre it while duration and day keep its
 * view (M2); drafts typed or resolved from a name only move the pending
 * marker (M3); real dragging, the zoom control, a double click (M4) and
 * two-finger touch (M5) change the view and prepare nothing, and a tap
 * withdraws a pending named resolution (M5).
 *
 * Views are never read from the map: a marker is expected where the reviewed
 * view draws its coordinate, and after real input the view is inferred from
 * where both markers are observed. Expected text and coordinates are literal.
 * The cartography is the local background-only style and touch is emulated.
 */
import { expect, type Page, type Request } from '@playwright/test'

import type { Coordinate } from '../../generated/types.gen'
import { coordinateAnswer, coordinateRequest, essentialEvaluation, pointA, pointB, pointBEvaluation } from '../support/location-coordinate-answers'
import { evaluationPath, resolutionPath, searchPath, test } from '../support/location-fixtures'
import { centreOn, degreesPerPixel, openTouchScreen, pinchFrames, pointAt, screenOf, stableBox, viewFromAnchors, withinPixels, type Box, type MapView, type ScreenPoint } from '../support/location-map-input'
import { namedEvaluation, nameResolution, nameSearch } from '../support/location-name-answers'

// The reviewed views: Galicia without a confirmed point, and the zoom over one.
const galicia: MapView = { center: { latitude: 42.8, longitude: -8.0 }, zoom: 6.5 }
const over = (center: Coordinate): MapView => ({ center, zoom: 12 })
// Markers are drawn at whole CSS pixels, which also bounds the error of a zoom inferred from two of them.
const PIXEL_TOLERANCE = 1
const ZOOM_TOLERANCE = 0.05
const chosenPopulation = { source: 'cartociudad_population', id: '15019000401' } as const
const chosenFeature = { source: 'ngbe', id: '2641210' } as const

const gl = { latitude: 'Latitude', longitude: 'Lonxitude', confirm: 'Consultar o punto' }
const es = { latitude: 'Latitud', longitude: 'Longitud', confirm: 'Consultar el punto' }
type Copy = typeof gl

function observeRequests(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => requests.push(request))
  return requests
}

const to = (requests: readonly Request[], path: string) => requests.filter((request) => new URL(request.url()).pathname === path)
const payloadsTo = (requests: readonly Request[], path: string) => to(requests, path).map((request) => request.postDataJSON() as unknown)

const mapBlock = (page: Page) => page.locator('[data-location-map]')
const mapStatus = (page: Page) => mapBlock(page).getByRole('status')
const mapCanvas = (page: Page) => page.locator('[data-map-canvas] canvas')
const marker = (page: Page, role: 'confirmed' | 'draft') => page.locator(`[data-map-canvas] [data-marker-role="${role}"]`)
const markerAt = (page: Page, role: 'confirmed' | 'draft') => centreOn(page, mapCanvas(page), marker(page, role))
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const status = (page: Page) => page.locator('[data-consultation-status]')
const centreOf = (box: Box): ScreenPoint => ({ x: box.width / 2, y: box.height / 2 })

async function enter(page: Page, copy: Copy, latitude: string, longitude: string): Promise<void> {
  await field(page, copy.latitude).fill(latitude)
  await field(page, copy.longitude).fill(longitude)
}

async function confirm(page: Page, copy: Copy, latitude: string, longitude: string): Promise<void> {
  await enter(page, copy, latitude, longitude)
  await page.getByRole('button', { name: copy.confirm, exact: true }).click()
}

/** The settled canvas box in the viewport, scrolled into view: page positions for real input are read just before it. */
async function canvasBox(page: Page): Promise<Box> {
  await mapCanvas(page).scrollIntoViewIfNeeded()
  return stableBox(page, mapCanvas(page))
}

/** Activates the map explicitly and returns its canvas box once the real map is ready. */
async function activateMap(page: Page): Promise<Box> {
  await page.locator('[data-map-control]').click()
  await expect(mapStatus(page)).toHaveText('Mapa cargado.')
  return canvasBox(page)
}

/** The marker of `role` settles within a pixel of `position` on the canvas. */
async function expectMarker(page: Page, role: 'confirmed' | 'draft', position: ScreenPoint): Promise<void> {
  await expect(async () => {
    const at = await markerAt(page, role)
    expect(withinPixels(at, position, PIXEL_TOLERANCE), `${role} marker at ${JSON.stringify(at)}, expected ${JSON.stringify(position)}`).toBe(true)
  }).toPass({ timeout: 5_000 })
}

const zoomOf = (zoom: number) => (observed: number) => Math.abs(observed - zoom) < ZOOM_TOLERANCE

/** The unrotated view that draws both markers where they are observed, once `accepts` its zoom. */
async function observedView(page: Page, box: Box, confirmed: Coordinate, draft: Coordinate, accepts: (zoom: number) => boolean): Promise<MapView> {
  let view: MapView = galicia
  await expect(async () => {
    const [confirmedAt, draftAt] = [await markerAt(page, 'confirmed'), await markerAt(page, 'draft')]
    view = viewFromAnchors(box, { point: confirmed, screen: confirmedAt }, { point: draft, screen: draftAt })
    expect(accepts(view.zoom), `zoom ${view.zoom}`).toBe(true)
    // An unrotated view through the first anchor must also draw the second where it is.
    expect(withinPixels(screenOf(view, box, draft), draftAt, 2 * PIXEL_TOLERANCE)).toBe(true)
  }).toPass({ timeout: 5_000 })
  return view
}

/**
 * The input before it prepared nothing: a page timer longer than the map's
 * 500 ms selection delay, started after that input, fires after any selection
 * it left pending, and the map still announces no point over unchanged drafts.
 */
async function expectNothingPrepared(page: Page, copy: Copy, latitude: string, longitude: string): Promise<void> {
  await page.evaluate(() => new Promise<void>((resolve) => setTimeout(resolve, 600)))
  await expect(mapStatus(page)).toHaveText('Mapa cargado.')
  await expect(field(page, copy.latitude)).toHaveValue(latitude)
  await expect(field(page, copy.longitude)).toHaveValue(longitude)
}

/** The Spanish page with point A confirmed, the map active over it and a typed draft marked beside it. */
async function openOverA(page: Page, latitude: string, longitude: string): Promise<Box> {
  await page.goto('/es/localizaciones/')
  await confirm(page, es, '42.8806', '-8.5457')
  await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
  const box = await activateMap(page)
  await enter(page, es, latitude, longitude)
  await expectMarker(page, 'confirmed', centreOf(box))
  await expectMarker(page, 'draft', screenOf(over(pointA), box, { latitude: Number(latitude), longitude: Number(longitude) }))
  return box
}

/** A page position on the canvas clear of the markers near its centre. */
async function clearSpot(page: Page): Promise<ScreenPoint> {
  const box = await canvasBox(page)
  return { x: box.x + box.width / 2 - 100, y: box.y + box.height / 2 + 120 }
}

/** A real mouse drag across the canvas. */
async function drag(page: Page, by: ScreenPoint): Promise<void> {
  const start = await clearSpot(page)
  await page.mouse.move(start.x, start.y)
  await page.mouse.down()
  await page.mouse.move(start.x + by.x, start.y + by.y, { steps: 8 })
  await page.mouse.up()
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('M2 gl: the active map follows confirmed points through history while duration and day keep its view', async ({ page, location }) => {
    const requests = observeRequests(page)
    const [a2, a4, b4] = [coordinateRequest(pointA), coordinateRequest(pointA, 4), coordinateRequest(pointB, 4)]
    const asked = [a2, a4, b4, a4, a4]
    for (const request of asked) {
      location.answerEvaluation(request, coordinateAnswer(request, request === b4 ? pointBEvaluation(4) : essentialEvaluation(request.durationHours)))
    }
    await page.goto('/localizacions/')
    await confirm(page, gl, '42.8806', '-8.5457')
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    const box = await activateMap(page)
    const centre = centreOf(box)
    await expectMarker(page, 'confirmed', centre)
    await expect(marker(page, 'draft')).toHaveCount(0)

    // A dragged view survives a new duration and day of the same point.
    await drag(page, { x: 150, y: -60 })
    const panned = await markerAt(page, 'confirmed')
    expect(panned.x - centre.x).toBeGreaterThan(100)
    await page.getByLabel('Duración das xanelas', { exact: true }).selectOption('4')
    await expect(page.getByRole('heading', { name: 'Xanelas candidatas de 4 horas', exact: true })).toBeVisible()
    await page.getByLabel('Día', { exact: true }).selectOption('2026-10-22')
    await expect(page).toHaveURL(/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22$/)
    expect(await markerAt(page, 'confirmed')).toEqual(panned)

    // Every other confirmed point recentres the same map, also when history opens it.
    await confirm(page, gl, '43.0121', '-7.5558')
    await expect(status(page)).toHaveText('Valoración cargada: 2 xanelas candidatas en total.')
    await expectMarker(page, 'confirmed', centre)
    await drag(page, { x: 150, y: -60 })
    expect((await markerAt(page, 'confirmed')).x - centre.x).toBeGreaterThan(100)
    await page.goBack()
    await expect(page).toHaveURL(/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22$/)
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expectMarker(page, 'confirmed', centre)

    // The plain entry has no point: the map shows Galicia, where a typed draft proves the view.
    await page.goBack()
    await expect(page).toHaveURL(/\/localizacions\/$/)
    await expect(marker(page, 'confirmed')).toHaveCount(0)
    await enter(page, gl, '42.8806', '-8.5457')
    await expectMarker(page, 'draft', screenOf(galicia, box, pointA))
    await page.goForward()
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expectMarker(page, 'confirmed', centre)
    await expect(marker(page, 'draft')).toHaveCount(0)

    await expect(mapStatus(page)).toHaveText('Mapa cargado.')
    await expect(page.locator('[data-map-control]')).toHaveAttribute('aria-disabled', 'true')
    expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
    expect(payloadsTo(requests, evaluationPath)).toEqual(asked)
    location.expectClean()
  })

  test('M4 es: dragging, the zoom control and a double click change the view without preparing or consulting', async ({ page, location }) => {
    const requests = observeRequests(page)
    const confirmA = coordinateRequest(pointA)
    const draft: Coordinate = { latitude: 42.8906, longitude: -8.5257 }
    location.answerEvaluation(confirmA, coordinateAnswer(confirmA, essentialEvaluation(2)))
    const box = await openOverA(page, '42.8906', '-8.5257')

    /** Nothing was prepared, confirmed or consulted. */
    const expectOnlyTheViewChanged = async () => {
      await expectNothingPrepared(page, es, '42.8906', '-8.5257')
      await expect(page.locator('[data-confirmed-point]')).toHaveText('Punto consultado: latitud 42.8806, longitud -8.5457')
      await expect(page).toHaveURL(/\/es\/localizaciones\/#lat=42\.8806&lon=-8\.5457&durationHours=2$/)
      expect(payloadsTo(requests, evaluationPath)).toEqual([confirmA])
    }

    await drag(page, { x: 140, y: -50 })
    const dragged = await observedView(page, box, pointA, draft, zoomOf(12))
    expect(dragged.center.longitude).toBeLessThan(pointA.longitude - 100 * degreesPerPixel(pointA.latitude, 12).longitude)
    await expectOnlyTheViewChanged()

    await mapBlock(page).getByRole('button', { name: 'Alejar', exact: true }).click()
    await observedView(page, box, pointA, draft, zoomOf(11))
    await expectOnlyTheViewChanged()

    const spot = await clearSpot(page)
    await page.mouse.dblclick(spot.x, spot.y)
    await observedView(page, box, pointA, draft, zoomOf(12))
    await expectOnlyTheViewChanged()

    // The wheel scrolls the page and leaves the zoom alone.
    await page.mouse.move(spot.x, spot.y)
    const scrolled = await page.evaluate(() => window.scrollY)
    await page.mouse.wheel(0, -120)
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeLessThan(scrolled)
    await observedView(page, box, pointA, draft, zoomOf(12))
    await expectOnlyTheViewChanged()
    location.expectClean()
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('M3 gl: valid drafts move only the pending marker, invalid ones hide it and a draft equal to the confirmed point shows one marker', async ({ page, location }) => {
    const requests = observeRequests(page)
    const named = namedEvaluation(chosenFeature)
    const montePindo: Coordinate = { latitude: 42.8891, longitude: -9.1244 }
    location.answerSearch(nameSearch('essential').request, nameSearch('essential').answer)
    location.answerResolution(chosenFeature, nameResolution(chosenFeature))
    location.answerEvaluation(named.request, named.answer)
    await page.goto('/localizacions/')
    const box = await activateMap(page)

    // Incomplete, valid, malformed and valid again: only a valid draft is marked, where Galicia draws it.
    await field(page, gl.latitude).fill('42,8806')
    await expect(marker(page, 'draft')).toHaveCount(0)
    await field(page, gl.longitude).fill('-8.5457')
    await expectMarker(page, 'draft', screenOf(galicia, box, pointA))
    await field(page, gl.longitude).fill('8°32′W')
    await expect(marker(page, 'draft')).toHaveCount(0)
    await field(page, gl.longitude).fill('-8.5457')
    await expectMarker(page, 'draft', screenOf(galicia, box, pointA))

    // A resolved name's point moves the pending marker under the same view.
    await field(page, 'Nome do lugar').fill('Pindo')
    await field(page, 'Nome do lugar').press('Enter')
    await page.getByRole('radio', { name: 'Monte Pindo — Orografía ou área xeográfica, NGBE 4.1.2', exact: true }).check()
    await expect(page.locator('[data-resolution-status]')).toHaveText('Preparouse o punto do lugar escollido. Aínda non se consultou o tempo.')
    await expect(field(page, gl.latitude)).toHaveValue('42.8891')
    await expectMarker(page, 'draft', screenOf(galicia, box, montePindo))
    await expect(marker(page, 'confirmed')).toHaveCount(0)
    await expect(mapStatus(page)).toHaveText('Mapa cargado.')
    expect(payloadsTo(requests, evaluationPath)).toEqual([])

    // Confirmed, the equal draft is not marked twice; another draft is marked without moving the view.
    await page.getByRole('button', { name: gl.confirm, exact: true }).click()
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expectMarker(page, 'confirmed', centreOf(box))
    await expect(marker(page, 'draft')).toHaveCount(0)
    await field(page, gl.latitude).fill('42.8991')
    await expectMarker(page, 'draft', screenOf(over(montePindo), box, { latitude: 42.8991, longitude: -9.1244 }))
    await expectMarker(page, 'confirmed', centreOf(box))
    await field(page, gl.latitude).fill('42.8891')
    await expect(marker(page, 'draft')).toHaveCount(0)
    await expect(marker(page, 'confirmed')).toHaveCount(1)

    expect(payloadsTo(requests, searchPath)).toEqual([{ text: 'Pindo' }])
    expect(payloadsTo(requests, resolutionPath)).toEqual([chosenFeature])
    expect(payloadsTo(requests, evaluationPath)).toEqual([named.request])
    expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
    location.expectClean()
  })

  test('M5 es: two-finger pan and zoom prepare nothing and a tap withdraws the pending named resolution', async ({ page, context, location }) => {
    const requests = observeRequests(page)
    const held = location.hold()
    const confirmA = coordinateRequest(pointA)
    const draft: Coordinate = { latitude: 42.8906, longitude: -8.5377 }
    location.answerEvaluation(confirmA, coordinateAnswer(confirmA, essentialEvaluation(2)))
    location.answerSearch(nameSearch('essential').request, nameSearch('essential').answer)
    location.answerResolution(chosenPopulation, nameResolution(chosenPopulation), held)
    await openOverA(page, '42.8906', '-8.5377')
    let box = await canvasBox(page)
    const fingers = { x: box.x + box.width / 2, y: box.y + box.height / 2 + 120 }

    // Genuine two-finger input: a pan keeps the zoom and moves the view; doubling the spread zooms in
    // one level, plus whatever inertia MapLibre adds to fingers lifted while moving. Each finger
    // travels beyond the 30 px within which MapLibre reads a two-finger tap.
    const touch = await openTouchScreen(context, page)
    try {
      await touch.gesture(pinchFrames({ center: fingers, from: 100, to: 100, steps: 8, shift: { x: 30, y: 40 } }))
      const panned = await observedView(page, box, pointA, draft, zoomOf(12))
      expect(panned.center.latitude).toBeGreaterThan(pointA.latitude + 20 * degreesPerPixel(pointA.latitude, 12).latitude)
      await touch.gesture(pinchFrames({ center: fingers, from: 80, to: 160, steps: 8 }))
      await observedView(page, box, pointA, draft, (zoom) => zoom > 12.8)
    } finally {
      await touch.close()
    }
    await expectNothingPrepared(page, es, '42.8906', '-8.5377')
    expect(payloadsTo(requests, evaluationPath)).toEqual([confirmA])

    await field(page, 'Nombre del lugar').fill('Pindo')
    await field(page, 'Nombre del lugar').press('Enter')
    await page.getByRole('radio', { name: 'O Pindo — Población (CartoCiudad), municipio de Carnota', exact: true }).check()
    await held.requested
    await expect(page.locator('[data-resolution-status]')).toHaveText('Obteniendo el punto del lugar elegido.')

    // A tap prepares the point that the settled view, inferred from both markers, draws under it.
    // Inferring from two pixel-rounded markers adds up to two pixels to the tap's own rounding.
    box = await canvasBox(page)
    const zoomed = await observedView(page, box, pointA, draft, (zoom) => zoom > 12.8)
    const aim = { x: Math.round(box.width / 2), y: Math.round(box.height / 2) + 60 }
    const expected = pointAt(zoomed, box, aim)
    await page.touchscreen.tap(box.x + aim.x, box.y + aim.y)
    await expect(mapStatus(page)).toHaveText('Punto preparado en los campos de coordenadas. Confírmalo para consultar el tiempo.')
    location.expectFailures({ abortedRequests: [to(requests, resolutionPath)[0]!] })
    const prepared = { latitude: await field(page, es.latitude).inputValue(), longitude: await field(page, es.longitude).inputValue() }
    const allowed = degreesPerPixel(expected.latitude, zoomed.zoom)
    expect(Math.abs(Number(prepared.latitude) - expected.latitude), `latitude ${prepared.latitude}`).toBeLessThanOrEqual(3 * allowed.latitude)
    expect(Math.abs(Number(prepared.longitude) - expected.longitude), `longitude ${prepared.longitude}`).toBeLessThanOrEqual(3 * allowed.longitude)
    await expectMarker(page, 'draft', aim)
    await expect(field(page, es.latitude)).not.toBeFocused()
    await expect(field(page, es.longitude)).not.toBeFocused()

    // The population's late point would be 42.8231/-9.0903; it neither replaces the fields nor revives the review.
    held.release()
    await held.settled
    await expect(page.locator('[data-resolution-status]')).toBeEmpty()
    await expect(page.locator('[data-resolution-review]')).toHaveCount(0)
    await expect(field(page, es.latitude)).toHaveValue(prepared.latitude)
    await expect(field(page, es.longitude)).toHaveValue(prepared.longitude)
    await expect(page.locator('[data-confirmed-point]')).toHaveText('Punto consultado: latitud 42.8806, longitud -8.5457')
    expect(payloadsTo(requests, resolutionPath)).toEqual([chosenPopulation])
    expect(payloadsTo(requests, evaluationPath)).toEqual([confirmA])
    location.expectClean()
  })
})
