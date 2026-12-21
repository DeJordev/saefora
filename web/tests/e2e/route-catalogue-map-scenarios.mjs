// Generated catalogue scenarios for the optional catalogue map, run by the
// static proof's lifecycle (route-detail-static.mjs). They drive the real
// MapLibre bundle in Chromium over the intercepted deterministic cartography
// of the detail map scenarios. List requests carrying an area are answered
// here with the first route of the plain catalogue, so any visible area is
// deterministic; the plain catalogue stays the runner's single page.
import { fixtureStates } from './route-detail-evaluation-fixtures.mjs'
import { cancelledCartography, guardGeolocation, interceptCartography, STYLE_PATH } from './route-detail-map-scenarios.mjs'
import { assertFocused, expectText, focusByTab, WAIT_MS } from './route-detail-page.mjs'

const routeCount = fixtureStates().serving.listed.length
const LINKED_AREA = '-9.3,41.8,-6.7,43.8'

const mapBlock = (page) => page.locator('section[data-catalogue-map]')
const mapControl = (page) => mapBlock(page).locator('button[data-map-control]')
const mapStatus = (page) => mapBlock(page).getByRole('status')
const areaState = (page) => mapBlock(page).locator('[data-area-state]')
const searchControl = (page) => mapBlock(page).locator('button[data-area-search]')
const resetControl = (page) => mapBlock(page).locator('button[data-area-reset]')
const markers = (page) => mapBlock(page).locator('.catalogue-map-marker')
const rows = (page) => page.locator('main tbody tr')
const routeLinks = (page) => page.locator('main tbody [data-route-link]')

// Records list requests and answers those with an area deterministically.
async function listRequests(page, base) {
  const seen = []
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === '/api/v1/routes') seen.push(url)
  })
  await page.route((url) => url.pathname === '/api/v1/routes' && url.searchParams.has('bbox'), async (route) => {
    const plain = await route.fetch({ url: `${base}/api/v1/routes?limit=100` })
    const { items } = await plain.json()
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ items: items.slice(0, 1) }) })
  })
  return seen
}

function assertArea(url, text) {
  const area = url.searchParams.get('bbox')?.split(',').map(Number) ?? []
  const [west, south, east, north] = area
  const valid = area.length === 4 && area.every(Number.isFinite) && west < east && south < north
    && west >= -180 && east <= 180 && south >= -90 && north <= 90
  if (!valid) throw new Error(`${text}: area ${url.searchParams.get('bbox')}`)
}

function assertPrivate(cartography) {
  if (cartography.foreign.length > 0) throw new Error(`unexpected external requests ${cartography.foreign}`)
  if (!cartography.requests.some((request) => request.endsWith(STYLE_PATH))) throw new Error('the configured style was not used')
  // Catalogue URLs carry no route, but a query could carry an area: the
  // referrer must never expose more than the site origin.
  const leaked = cartography.referrers.find((referrer) => referrer !== '' && new URL(referrer).pathname !== '/')
  if (leaked) throw new Error(`cartography referrer ${leaked}`)
}

// A marker's offset within the map, which only the same view reproduces.
const markerOffset = (page) => markers(page).first().evaluate((marker) => {
  const own = marker.getBoundingClientRect()
  const map = marker.closest('.maplibregl-map').getBoundingClientRect()
  return [own.left - map.left, own.top - map.top]
})

async function assertInViewport(locator) {
  const box = await locator.evaluate((element) => {
    const { top, bottom } = element.getBoundingClientRect()
    return { top, bottom, height: window.innerHeight, scroll: window.scrollY }
  })
  // Scroll offsets are whole pixels while layout is fractional.
  if (box.top < -1 || box.bottom > box.height + 1) throw new Error(`selected row is not scrolled into view ${JSON.stringify(box)}`)
}

// The generated catalogue discloses the map and loads nothing; once hydrated,
// the map at `width` loads by itself without a control. Then wheel scrolling
// on the page,
// keyboard marker selection, a pending zoom without requests, area search
// and reset with focus kept, never geolocating or overflowing.
const catalogueMapUse = (base, prefix, text, width) => async (page) => {
  const url = `${base}${prefix}/rutas/`
  const html = await (await fetch(url)).text()
  if (!html.includes(text.notice) || html.includes('data-map-control') || html.includes('maplibre')) {
    throw new Error('generated catalogue does not disclose the map without loading it')
  }
  const cartography = await interceptCartography(page, base)
  const lists = await listRequests(page, base)
  await guardGeolocation(page)
  await page.setViewportSize({ width, height: 800 })
  await page.goto(url)
  await routeLinks(page).first().waitFor({ timeout: WAIT_MS })
  await expectText(mapStatus(page), text.ready)
  if (await mapControl(page).count() !== 0) throw new Error('a loaded map offers a control')
  await expectText(areaState(page), text.allRoutes)
  const loaded = await rows(page).count()
  if (await markers(page).count() !== routeCount) throw new Error(`${await markers(page).count()} markers for ${routeCount} routes`)
  // Hovering scrolls the canvas into view, so the wheel is measured from there.
  await mapBlock(page).locator('canvas').hover()
  const before = await page.evaluate(() => window.scrollY)
  await page.mouse.wheel(0, 300)
  await page.waitForFunction((start) => window.scrollY > start, before, { timeout: WAIT_MS })

  const requested = lists.length
  await focusByTab(page, markers(page).nth(1))
  await page.keyboard.press('Enter')
  await expectText(rows(page).nth(1), text.selected)
  await assertFocused(markers(page).nth(1))
  if (await markers(page).nth(1).getAttribute('aria-pressed') !== 'true') throw new Error('selected marker is not pressed')
  if (await rows(page).nth(1).getAttribute('data-selected') !== 'true') throw new Error('selected row is not highlighted')
  await assertInViewport(rows(page).nth(1))

  // Every loaded route is a marker stop before the zoom controls.
  await mapBlock(page).getByRole('button', { name: text.zoomIn }).focus()
  await page.keyboard.press('Enter')
  await expectText(areaState(page), text.pendingArea)
  if (lists.length !== requested) throw new Error('selecting or zooming requested routes')
  const query = page.url()

  await searchControl(page).focus()
  const [search] = await Promise.all([page.waitForRequest((request) => new URL(request.url()).searchParams.has('bbox')), page.keyboard.press('Enter')])
  assertArea(new URL(search.url()), 'search')
  await expectText(areaState(page), text.appliedArea)
  await page.waitForFunction(() => document.querySelectorAll('main tbody tr').length === 1, null, { timeout: WAIT_MS })
  if (await markers(page).count() !== 1) throw new Error('markers do not follow the searched results')
  await assertFocused(searchControl(page))
  if (!new URL(page.url()).searchParams.has('bbox') || page.url() === query) throw new Error('search did not share its area')

  await focusByTab(page, resetControl(page))
  const [reset] = await Promise.all([page.waitForRequest((request) => new URL(request.url()).pathname === '/api/v1/routes'), page.keyboard.press('Enter')])
  if (new URL(reset.url()).searchParams.has('bbox')) throw new Error('reset kept the area')
  await page.waitForFunction((count) => document.querySelectorAll('main tbody tr').length === count, loaded, { timeout: WAIT_MS })
  await assertFocused(resetControl(page))
  if (new URL(page.url()).searchParams.has('bbox')) throw new Error('reset kept the area in the URL')
  if (await page.evaluate(() => window.__geolocationCalls) !== 0) throw new Error('the map requested geolocation')
  if (await page.evaluate(() => document.documentElement.scrollWidth) > width) throw new Error(`page overflows at ${width} px`)
  assertPrivate(cartography)
}

// A map that fails while loading keeps the linked catalogue usable without
// taking focus, removes the linked area by keyboard without any map, and
// recovers on an explicit retry that keeps focus.
const catalogueMapFailure = (base, prefix, text) => async (page) => {
  const cartography = await interceptCartography(page, base)
  cartography.failStyle = true
  const lists = await listRequests(page, base)
  await page.goto(`${base}${prefix}/rutas/?bbox=${LINKED_AREA}`)
  await rows(page).first().waitFor({ timeout: WAIT_MS })
  assertArea(lists[0], 'linked')
  await expectText(areaState(page), text.appliedArea)
  await expectText(mapStatus(page), text.failed)
  if (await mapControl(page).evaluate((control) => control === document.activeElement)) throw new Error('failure took focus')
  if ((await mapControl(page).innerText()).trim() !== text.retry) throw new Error('failed map offers no retry')
  if (await page.locator('.maplibregl-map').count() !== 0) throw new Error('failed map stays mounted')
  await focusByTab(page, resetControl(page))
  const [reset] = await Promise.all([page.waitForRequest((request) => new URL(request.url()).pathname === '/api/v1/routes'), page.keyboard.press('Enter')])
  if (new URL(reset.url()).searchParams.has('bbox')) throw new Error('reset kept the area')
  await assertFocused(resetControl(page))
  await page.waitForFunction(() => document.querySelectorAll('main tbody tr').length > 1, null, { timeout: WAIT_MS })
  cartography.failStyle = false
  await mapControl(page).focus()
  await page.keyboard.press('Enter')
  await expectText(mapStatus(page), text.ready)
  await assertFocused(mapControl(page))
  if (await markers(page).count() !== routeCount) throw new Error('recovered map lost markers')
}

// Back from a route followed with a ready map recreates it at its view with
// the selection, keeps the list, its scroll and the followed link's focus, and
// requests no list again.
const catalogueMapReturn = (base, prefix, text) => async (page) => {
  const cartography = await interceptCartography(page, base)
  const lists = await listRequests(page, base)
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto(`${base}${prefix}/rutas/`)
  await routeLinks(page).first().waitFor({ timeout: WAIT_MS })
  await expectText(mapStatus(page), text.ready)
  await mapBlock(page).getByRole('button', { name: text.zoomIn }).click()
  await expectText(areaState(page), text.pendingArea)
  await markers(page).nth(1).focus()
  await page.keyboard.press('Enter')
  await expectText(rows(page).nth(1), text.selected)
  // The first row is the fully evaluated static route.
  const followed = routeLinks(page).nth(0)
  await followed.scrollIntoViewIfNeeded()
  const scroll = await page.evaluate(() => window.scrollY)
  const offset = await markerOffset(page)
  const requested = lists.length
  const name = await followed.innerText()
  await followed.click()
  await expectText(page.locator('h1'), name)
  await Promise.all([page.waitForURL(`${base}${prefix}/rutas/`), page.goBack()])
  await expectText(mapStatus(page), text.ready)
  await expectText(areaState(page), text.pendingArea)
  const restoredOffset = await markerOffset(page)
  if (restoredOffset.some((value, index) => Math.abs(value - offset[index]) > 1)) {
    throw new Error(`recreated marker at ${restoredOffset}, left at ${offset}`)
  }
  if (await rows(page).nth(1).getAttribute('data-selected') !== 'true') throw new Error('selection was not restored')
  await assertFocused(routeLinks(page).nth(0))
  const restored = await page.evaluate(() => window.scrollY)
  if (Math.abs(restored - scroll) > 1) throw new Error(`scroll ${restored}, left at ${scroll}`)
  if (lists.length !== requested) throw new Error('return requested the list again')
  if (await markers(page).count() !== routeCount) throw new Error('recreated map lost markers')
  assertPrivate(cartography)
}

const text = {
  gl: {
    notice: 'A táboa de rutas funciona igual sen o mapa', retry: 'Reintentar mapa',
    ready: 'Mapa listo coas rutas da táboa.', failed: 'Non puidemos mostrar o mapa. As rutas seguen dispoñibles na táboa.', zoomIn: 'Achegar',
    selected: 'Seleccionada no mapa', allRoutes: 'A táboa inclúe todas as rutas, non só as da zona visible.',
    pendingArea: 'Moveches o mapa respecto á zona actual. Preme «Buscar nesta zona» para actualizala.', appliedArea: 'Resultados limitados á zona buscada no mapa.',
  },
  es: {
    notice: 'La tabla de rutas funciona igual sin el mapa', retry: 'Reintentar mapa',
    ready: 'Mapa listo con las rutas de la tabla.', failed: 'No pudimos mostrar el mapa. Las rutas siguen disponibles en la tabla.', zoomIn: 'Acercar',
    selected: 'Seleccionada en el mapa', allRoutes: 'La tabla incluye todas las rutas, no solo las de la zona visible.',
    pendingArea: 'Has movido el mapa respecto a la zona actual. Pulsa «Buscar en esta zona» para actualizarla.', appliedArea: 'Resultados limitados a la zona buscada en el mapa.',
  },
}

/** Deterministic catalogue map scenarios as [name, expected problems, body]. */
export function catalogueMapScenarios(base) {
  return [
    ['gl catalogue map selects, searches and resets its area by keyboard', [cancelledCartography], catalogueMapUse(base, '', text.gl, 1280)],
    ['es catalogue map at 320 px selects, searches and resets its area by keyboard', [cancelledCartography], catalogueMapUse(base, '/es', text.es, 320)],
    ['es catalogue map failure keeps a linked area removable', [`500 ${STYLE_PATH}`, cancelledCartography], catalogueMapFailure(base, '/es', text.es)],
    ['gl catalogue map returns with its view and selection after Back', [cancelledCartography], catalogueMapReturn(base, '', text.gl)],
  ]
}
