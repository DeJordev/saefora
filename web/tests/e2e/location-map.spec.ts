/**
 * M1, the essential map journey, in each localized page at a desktop and a
 * narrow width: the IGN connection notice, preparation text, marker legend
 * and credit before any cartographic request; the real MapLibre map ready
 * over Galicia without a point after explicit activation; a click (desktop)
 * or tap (narrow) on the canvas that only prepares the coordinate fields and
 * a distinct pending marker; and weather and the confirmed marker only after
 * explicit confirmation of those fields.
 *
 * The prepared point is expected independently: the reviewed initial view
 * over Galicia and the test-owned projection give the coordinate under the
 * aimed pixel, and the fields must agree within the one CSS pixel that mouse
 * and touch position rounding allows. The evaluation must then carry exactly
 * the fields' values. Expected text is written here from the reviewed locale
 * resources. The cartography is the local background-only style: this proves
 * selection and markers, not tiles, relief or the live provider.
 */
import { expect, type Locator, type Page, type Request, type TestInfo } from '@playwright/test'

import type { Coordinate } from '../../generated/types.gen'
import { evaluationAnswer } from '../support/location-answers'
import { evaluationPath, test, type LocationFixture } from '../support/location-fixtures'
import { centreOn, degreesPerPixel, pointAt, screenOf, stableBox, withinPixels, type ScreenPoint } from '../support/location-map-input'

const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 }, hasTouch: false },
  { name: '375 px', size: { width: 375, height: 812 }, hasTouch: true },
] as const

// The reviewed view of a map activated without a confirmed point.
const galicia = { center: { latitude: 42.8, longitude: -8.0 }, zoom: 6.5 }
// Santiago de Compostela, west and north of that centre: a swapped or mirrored axis misses it.
const target: Coordinate = { latitude: 42.8806, longitude: -8.5457 }
// Mouse and touch positions reach the map rounded to a whole CSS pixel.
const PIXEL_TOLERANCE = 1

// Reviewed locale text of the map block and the controls the journey reads.
const locales = [
  {
    code: 'gl',
    path: '/localizacions/',
    notice: 'O mapa descarga a cartografía do Instituto Geográfico Nacional (IGN) directamente desde os seus servidores. Ao mostralo, e cada vez que o moves ou achegas, eses servidores reciben o teu enderezo IP e a zona que miras. Toda a consulta funciona nesta páxina tamén sen o mapa.',
    preparation: 'Preme ou toca o mapa para preparar un punto: a súa latitude e lonxitude pasan aos campos de coordenadas, onde podes revisalas ou editalas. A consulta non cambia ata que confirmes o punto. Tamén podes buscar polo nome ou escribir as coordenadas. As marcas non indican que o punto estea dentro de Galicia, que haxa predición dispoñible nin que sexa un lugar seguro ou un acceso. Sen punto confirmado, o mapa mostra Galicia.',
    legend: ['Círculo cheo: punto confirmado da consulta.', 'Cadrado baleiro con bordo descontinuo: punto preparado, pendente de confirmar.'],
    credit: 'Cartografía: © Instituto Geográfico Nacional, CC BY 4.0 scne.es. Política de datos do IGN',
    show: 'Mostrar mapa',
    ready: 'Mapa cargado.',
    zoomIn: 'Achegar',
    prepared: 'Punto preparado nos campos de coordenadas. Confírmao para consultar o tempo.',
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    confirm: 'Consultar o punto',
    loading: 'Consultando a valoración meteorolóxica do punto.',
    loaded: 'Valoración cargada: 5 xanelas candidatas en total.',
    confirmed: (latitude: string, longitude: string) => `Punto consultado: latitude ${latitude}, lonxitude ${longitude}`,
    candidates: 'Xanelas candidatas de 2 horas',
  },
  {
    code: 'es',
    path: '/es/localizaciones/',
    notice: 'El mapa descarga la cartografía del Instituto Geográfico Nacional (IGN) directamente desde sus servidores. Al mostrarlo, y cada vez que lo mueves o acercas, esos servidores reciben tu dirección IP y la zona que miras. Toda la consulta funciona en esta página también sin el mapa.',
    preparation: 'Pulsa o toca el mapa para preparar un punto: su latitud y longitud pasan a los campos de coordenadas, donde puedes revisarlas o editarlas. La consulta no cambia hasta que confirmes el punto. También puedes buscar por el nombre o escribir las coordenadas. Las marcas no indican que el punto esté dentro de Galicia, que haya predicción disponible ni que sea un lugar seguro o un acceso. Sin punto confirmado, el mapa muestra Galicia.',
    legend: ['Círculo relleno: punto confirmado de la consulta.', 'Cuadrado vacío con borde discontinuo: punto preparado, pendiente de confirmar.'],
    credit: 'Cartografía: © Instituto Geográfico Nacional, CC BY 4.0 scne.es. Política de datos del IGN',
    show: 'Mostrar mapa',
    ready: 'Mapa cargado.',
    zoomIn: 'Acercar',
    prepared: 'Punto preparado en los campos de coordenadas. Confírmalo para consultar el tiempo.',
    latitude: 'Latitud',
    longitude: 'Longitud',
    confirm: 'Consultar el punto',
    loading: 'Consultando la valoración meteorológica del punto.',
    loaded: 'Valoración cargada: 5 ventanas candidatas en total.',
    confirmed: (latitude: string, longitude: string) => `Punto consultado: latitud ${latitude}, longitud ${longitude}`,
    candidates: 'Ventanas candidatas de 2 horas',
  },
] as const

type Copy = (typeof locales)[number]
type Viewport = (typeof viewports)[number]

// IGN licensor and data-policy destinations, identical in every locale.
const creditLinks = ['https://www.scne.es/', 'https://www.ign.es/web/ign/portal/politica-datos']

/** Every request the page makes, in order, to check which API requests exist and when. */
function observeRequests(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => requests.push(request))
  return requests
}

const apiRequests = (requests: readonly Request[]) => requests
  .filter((request) => new URL(request.url()).pathname.startsWith('/api/'))
  .map((request) => ({ path: new URL(request.url()).pathname, payload: request.postDataJSON() as unknown }))

/** Counts geolocation calls without granting any; the page must never make one. */
async function guardGeolocation(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const counted = window as unknown as { geolocationCalls: number }
    counted.geolocationCalls = 0
    for (const method of ['getCurrentPosition', 'watchPosition'] as const) {
      navigator.geolocation[method] = () => {
        counted.geolocationCalls += 1
        return 0
      }
    }
  })
}

const mapBlock = (page: Page) => page.locator('[data-location-map]')
const mapStatus = (page: Page) => mapBlock(page).getByRole('status')
const mapCanvas = (page: Page) => page.locator('[data-map-canvas] canvas')
const marker = (page: Page, role: 'confirmed' | 'draft') => page.locator(`[data-map-canvas] [data-marker-role="${role}"]`)
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })

/** The notice, preparation text, legend and protected credit are readable while nothing was requested. */
async function readDisclosure(page: Page, location: LocationFixture, copy: Copy, requests: readonly Request[]): Promise<void> {
  const block = mapBlock(page)
  await expect(block.getByText(copy.notice, { exact: true })).toBeVisible()
  await expect(block.getByText(copy.preparation, { exact: true })).toBeVisible()
  await expect(block.locator('[data-map-legend] li')).toHaveText([...copy.legend])
  await expect(block.locator('[data-map-credit]')).toHaveText(copy.credit)
  const links = block.locator('[data-map-credit] a')
  await expect(links).toHaveCount(creditLinks.length)
  for (const [index, href] of creditLinks.entries()) {
    await expect(links.nth(index)).toHaveAttribute('href', href)
    await expect(links.nth(index)).toHaveAttribute('rel', 'noreferrer noopener')
  }
  await expect(mapStatus(page)).toHaveText('')
  await expect(page.locator('[data-map-canvas]')).toHaveCount(0)
  expect(location.cartography.styleRequests).toEqual([])
  expect(apiRequests(requests)).toEqual([])
}

/** Explicit activation readies the real map over Galicia with no marker; the control keeps focus. */
async function activateMap(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const control = page.locator('[data-map-control]')
  await expect(control).toHaveText(copy.show)
  await control.click()
  await expect(mapStatus(page)).toHaveText(copy.ready)
  await expect(mapCanvas(page)).toBeVisible()
  await expect(mapBlock(page).getByRole('button', { name: copy.zoomIn, exact: true })).toBeVisible()
  await expect(control).toHaveAttribute('aria-disabled', 'true')
  await expect(control).toBeFocused()
  await expect(marker(page, 'confirmed')).toHaveCount(0)
  await expect(marker(page, 'draft')).toHaveCount(0)
  expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
}

/** Clicks or taps the canvas pixel nearest the target; returns that pixel and the coordinate under it. */
async function selectOnMap(page: Page, viewport: Viewport): Promise<{ aim: ScreenPoint, expected: Coordinate }> {
  await mapCanvas(page).scrollIntoViewIfNeeded()
  const box = await stableBox(page, mapCanvas(page))
  const exact = screenOf(galicia, box, target)
  const aim = { x: Math.round(exact.x), y: Math.round(exact.y) }
  if (viewport.hasTouch) await page.touchscreen.tap(box.x + aim.x, box.y + aim.y)
  else await page.mouse.click(box.x + aim.x, box.y + aim.y)
  return { aim, expected: pointAt(galicia, box, aim) }
}

/** The pending marker is the legend's dashed empty square, undistorted, at `position` on the canvas. */
async function expectDraftMarker(page: Page, position: ScreenPoint): Promise<void> {
  const draft = marker(page, 'draft')
  await expect(draft).toBeVisible()
  await expect(draft).toHaveCSS('border-top-style', 'dashed')
  await expect(draft).toHaveCSS('border-top-left-radius', '0px')
  await expect(draft).toHaveAttribute('aria-hidden', 'true')
  expect(await stableBox(page, draft)).toMatchObject({ width: 20, height: 20 })
  const centre = await centreOn(page, mapCanvas(page), draft)
  expect(withinPixels(centre, position, PIXEL_TOLERANCE), `draft marker at ${JSON.stringify(centre)}`).toBe(true)
}

/** The confirmed marker is the legend's filled circle, alone, at the centre the map moved to. */
async function expectConfirmedMarker(page: Page): Promise<void> {
  const confirmed = marker(page, 'confirmed')
  await expect(confirmed).toBeVisible()
  await expect(confirmed).toHaveCSS('border-top-style', 'solid')
  await expect(confirmed).toHaveCSS('border-top-left-radius', '50%')
  await expect(marker(page, 'draft')).toHaveCount(0)
  const box = await stableBox(page, mapCanvas(page))
  const centre = await centreOn(page, mapCanvas(page), confirmed)
  expect(withinPixels(centre, { x: box.width / 2, y: box.height / 2 }, PIXEL_TOLERANCE), `confirmed marker at ${JSON.stringify(centre)}`).toBe(true)
}

/** The fields hold the coordinate under the aimed pixel; nothing is confirmed, requested or focused. */
async function readPreparedPoint(page: Page, copy: Copy, expected: Coordinate, requests: readonly Request[]): Promise<{ latitude: string, longitude: string }> {
  await expect(mapStatus(page)).toHaveText(copy.prepared)
  const latitude = await field(page, copy.latitude).inputValue()
  const longitude = await field(page, copy.longitude).inputValue()
  const allowed = degreesPerPixel(expected.latitude, galicia.zoom)
  expect(Math.abs(Number(latitude) - expected.latitude), `latitude ${latitude}`).toBeLessThanOrEqual(allowed.latitude * PIXEL_TOLERANCE)
  expect(Math.abs(Number(longitude) - expected.longitude), `longitude ${longitude}`).toBeLessThanOrEqual(allowed.longitude * PIXEL_TOLERANCE)
  await expect(field(page, copy.latitude)).not.toBeFocused()
  await expect(field(page, copy.longitude)).not.toBeFocused()
  await expect(page.locator('[data-confirmed-point]')).toHaveCount(0)
  await expect(marker(page, 'confirmed')).toHaveCount(0)
  expect(apiRequests(requests)).toEqual([])
  return { latitude, longitude }
}

/** Explicit confirmation consults exactly the prepared fields and marks the confirmed point. */
async function confirmPreparedPoint(page: Page, location: LocationFixture, copy: Copy, prepared: { latitude: string, longitude: string }): Promise<void> {
  const request = { latitude: Number(prepared.latitude), longitude: Number(prepared.longitude), durationHours: 2 } as const
  const hold = location.hold()
  location.answerEvaluation(request, evaluationAnswer(request), hold)
  const confirm = page.getByRole('button', { name: copy.confirm, exact: true })
  await confirm.click()
  await hold.requested
  await expect(page.locator('[data-consultation-status]')).toHaveText(copy.loading)
  await expect(page.locator('[data-confirmed-point]')).toHaveText(copy.confirmed(prepared.latitude, prepared.longitude))
  hold.release()
  await hold.settled

  await expect(page.locator('[data-consultation-status]')).toHaveText(copy.loaded)
  await expect(page.getByRole('heading', { name: copy.candidates, exact: true })).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`${copy.path}#lat=${prepared.latitude}&lon=${prepared.longitude}&durationHours=2$`))
  await expect(confirm).toBeFocused()
  await expect(mapStatus(page)).toHaveText(copy.ready)
}

const attachMap = async (page: Page, testInfo: TestInfo, name: string, subject: Locator | Page = mapBlock(page)) =>
  testInfo.attach(name, { body: await subject.screenshot(), contentType: 'image/png' })

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size, hasTouch: viewport.hasTouch })

    for (const copy of locales) {
      test(`M1 ${copy.code}: ${copy.path} prepares a point on the activated map and consults it only after confirmation`, async ({ page, location }, testInfo) => {
        const requests = observeRequests(page)
        await guardGeolocation(page)
        await page.goto(copy.path)
        await expect(page.locator('html')).toHaveAttribute('lang', copy.code)

        await readDisclosure(page, location, copy, requests)
        await activateMap(page, location, copy)
        const { aim, expected } = await selectOnMap(page, viewport)
        const prepared = await readPreparedPoint(page, copy, expected, requests)
        await expectDraftMarker(page, aim)
        await attachMap(page, testInfo, 'pending-marker')

        await confirmPreparedPoint(page, location, copy, prepared)
        await expectConfirmedMarker(page)
        await attachMap(page, testInfo, 'confirmed-marker')
        await attachMap(page, testInfo, 'page-layout', page)

        expect(apiRequests(requests)).toEqual([{ path: evaluationPath, payload: { latitude: Number(prepared.latitude), longitude: Number(prepared.longitude), durationHours: 2 } }])
        expect(await page.evaluate(() => (window as unknown as { geolocationCalls: number }).geolocationCalls)).toBe(0)
        expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
        expect(location.cartography.foreign).toEqual([])
        location.expectClean()
      })
    }
  })
}
