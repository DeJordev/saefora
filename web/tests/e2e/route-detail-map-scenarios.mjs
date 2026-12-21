// Generated route detail scenarios for the optional route map, run by the
// static proof's lifecycle (route-detail-static.mjs). They drive the real
// MapLibre bundle in Chromium against the generated pages' default IGN style
// URL, whose hosts are intercepted with a small deterministic style and empty
// tiles, so no scenario depends on the official service. Any other external
// request fails the scenario. The official smoke is separate and opt-in.
import { crc32, deflateSync } from 'node:zlib'

import { staticRoute, tokens } from './route-detail-evaluation-fixtures.mjs'
import { assertFocused, expectText, focusByTab, summary, WAIT_MS } from './route-detail-page.mjs'

export const STYLE_PATH = '/files/styles/mapaBase_scn_color1_CNIG.json'
export const CARTOGRAPHY_HOSTS = ['vt-mapabase.idee.es', 'xyz-mdt.idee.es']
const BACKGROUND = '#e8efe0'

// A minimal style-spec 8 document: a background, an IGN-hosted vector source
// and one fill layer, so tiles are really requested and parsed, plus a relief
// source whose neighbouring tiles differ in size, so it keeps emitting the
// official relief's `dem dimension mismatch` errors at every zoom.
const fixtureStyle = {
  version: 8,
  name: 'fixture',
  sources: {
    base: { type: 'vector', tiles: ['https://vt-mapabase.idee.es/1.0.0/mapabase/{z}/{x}/{y}.pbf'], maxzoom: 14 },
    relief: { type: 'raster-dem', tiles: ['https://xyz-mdt.idee.es/1.0.0/raster-dem/{z}/{x}/{y}.png'], minzoom: 5, maxzoom: 15 },
  },
  layers: [
    { id: 'background', type: 'background', paint: { 'background-color': BACKGROUND } },
    { id: 'water', type: 'fill', source: 'base', 'source-layer': 'water', paint: { 'fill-color': '#9ec9e8' } },
    { id: 'relief', type: 'hillshade', source: 'relief', paint: { 'hillshade-exaggeration': 0.1 } },
  ],
}

// A flat terrain-RGB tile (0 m) of `size` pixels, encoded as a PNG.
function terrainTile(size) {
  const row = Buffer.concat([Buffer.from([0]), Buffer.from(Array.from({ length: size }, () => [1, 134, 160, 255]).flat())])
  const chunk = (type, data) => {
    const body = Buffer.concat([Buffer.from(type), data])
    const length = Buffer.alloc(4)
    length.writeUInt32BE(data.length)
    const checksum = Buffer.alloc(4)
    checksum.writeUInt32BE(crc32(body))
    return Buffer.concat([length, body, checksum])
  }
  const header = Buffer.alloc(13)
  header.writeUInt32BE(size, 0)
  header.writeUInt32BE(size, 4)
  header.set([8, 6, 0, 0, 0], 8)
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header),
    chunk('IDAT', deflateSync(Buffer.concat(Array.from({ length: size }, () => row)))),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

const reliefTiles = [terrainTile(256), terrainTile(512)]

const blankStyle = {
  version: 8,
  name: 'blank',
  sources: {},
  layers: [{ id: 'background', type: 'background', paint: { 'background-color': BACKGROUND } }],
}

/**
 * Answers the IGN style the generated pages embed with a background-only
 * style, so a page whose map loads on opening renders it without network or
 * failed requests. Scenarios that observe or fail the cartography intercept
 * it again; their handler takes precedence.
 */
export async function serveBlankCartography(page) {
  await page.route(`https://${CARTOGRAPHY_HOSTS[0]}${STYLE_PATH}`, (route) => route.fulfill({
    status: 200, contentType: 'application/json', body: JSON.stringify(blankStyle),
  }))
}

const mapBlock = (page) => page.locator('section[data-route-map]')
const mapControl = (page) => mapBlock(page).locator('button[data-map-control]')
const mapStatus = (page) => mapBlock(page).getByRole('status')

// Serves the intercepted cartography and records every request that leaves
// the site. `cartography.failStyle` makes the style answer 500.
export async function interceptCartography(page, base) {
  const cartography = { failStyle: false, reliefMismatches: 0, requests: [], referrers: [], foreign: [] }
  const site = new URL(base).host
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.protocol === 'data:' || url.protocol === 'blob:' || url.host === site) return
    ;(CARTOGRAPHY_HOSTS.includes(url.host) ? cartography.requests : cartography.foreign).push(request.url())
    cartography.referrers.push(request.headers().referer ?? '')
  })
  await page.route((url) => CARTOGRAPHY_HOSTS.includes(url.host), (route) => {
    const url = new URL(route.request().url())
    if (url.pathname === STYLE_PATH) {
      return cartography.failStyle
        ? route.fulfill({ status: 500, body: '' })
        : route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(fixtureStyle) })
    }
    if (url.host === 'xyz-mdt.idee.es') {
      const column = Number(url.pathname.split('/').at(-2))
      cartography.reliefMismatches += column % 2
      return route.fulfill({ status: 200, contentType: 'image/png', body: reliefTiles[column % 2] })
    }
    return route.fulfill({ status: 200, contentType: 'application/x-protobuf', body: '' })
  })
  return cartography
}

// Counts geolocation calls; the map must never make one.
export async function guardGeolocation(page) {
  await page.addInitScript(() => {
    window.__geolocationCalls = 0
    for (const method of ['getCurrentPosition', 'watchPosition']) {
      navigator.geolocation[method] = () => {
        window.__geolocationCalls += 1
      }
    }
  })
}

// Decodes a screenshot of the map in the page and bounds the pixels drawn in
// the route colour (#b0004f), which no fixture layer uses.
export async function routePixels(page) {
  const png = await mapBlock(page).locator('canvas').screenshot()
  return page.evaluate(async (data) => {
    const image = new Image()
    image.src = `data:image/png;base64,${data}`
    await image.decode()
    const canvas = document.createElement('canvas')
    canvas.width = image.width
    canvas.height = image.height
    const context = canvas.getContext('2d')
    context.drawImage(image, 0, 0)
    const pixels = context.getImageData(0, 0, canvas.width, canvas.height).data
    const found = { count: 0, minX: Infinity, minY: Infinity, maxX: -1, maxY: -1, width: canvas.width, height: canvas.height }
    for (let index = 0; index < pixels.length; index += 4) {
      const [red, green, blue] = [pixels[index], pixels[index + 1], pixels[index + 2]]
      if (red > 140 && green < 60 && blue > 40 && blue < 130) {
        const x = (index / 4) % canvas.width
        const y = Math.floor(index / 4 / canvas.width)
        found.count += 1
        found.minX = Math.min(found.minX, x)
        found.maxX = Math.max(found.maxX, x)
        found.minY = Math.min(found.minY, y)
        found.maxY = Math.max(found.maxY, y)
      }
    }
    return found
  }, png.toString('base64'))
}

// The whole diagonal fixture track is drawn, fitted inside the padding and
// spans most of the fitted extent.
export async function assertWholeTrack(page) {
  const drawn = await routePixels(page)
  const inside = drawn.minX > 8 && drawn.minY > 8 && drawn.maxX < drawn.width - 8 && drawn.maxY < drawn.height - 8
  const spans = drawn.maxX - drawn.minX > drawn.width / 3 || drawn.maxY - drawn.minY > drawn.height / 3
  if (drawn.count < 50 || !inside || !spans) throw new Error(`route pixels ${JSON.stringify(drawn)}`)
}

function assertPrivateRequests(cartography) {
  if (cartography.foreign.length > 0) throw new Error(`unexpected external requests ${cartography.foreign}`)
  // The referrer is checked too: the detail URL itself names the route.
  const leaked = [...cartography.requests, ...cartography.referrers]
    .find((value) => value.includes(staticRoute.id) || value.includes(tokens[staticRoute.id]))
  if (leaked) throw new Error(`cartography request names the route: ${leaked}`)
}

async function waitForSummary(page, text) {
  await summary(page).getByRole('group', { name: text.day }).getByRole('button').first().waitFor({ timeout: WAIT_MS })
}

// The generated page discloses the map and loads nothing; once hydrated, the
// map at `width` loads by itself and draws and fits the whole track without a
// control, localizes the zoom controls, lets the keyboard leave the map, keeps
// wheel scrolling on the page, never geolocates and does not overflow
// horizontally.
const mapLoading = (base, path, prefix, text, width) => async (page) => {
  const url = `${base}${path(prefix, staticRoute)}`
  const html = await (await fetch(url)).text()
  if (!html.includes(text.notice) || html.includes('data-map-control') || html.includes('maplibre')) {
    throw new Error('generated page does not disclose the map without loading it')
  }
  const cartography = await interceptCartography(page, base)
  const styles = []
  page.on('request', (request) => request.url().includes('maplibre-gl') && styles.push(request.url()))
  await guardGeolocation(page)
  await page.setViewportSize({ width, height: 800 })
  await page.goto(url)
  await waitForSummary(page, text)
  await expectText(mapStatus(page), text.ready)
  if (await mapControl(page).count() !== 0) throw new Error('a loaded map offers a control')
  if (styles.length === 0) throw new Error('the map library was never loaded')
  await assertWholeTrack(page)
  const zoomIn = mapBlock(page).getByRole('button', { name: text.zoomIn })
  await focusByTab(page, zoomIn)
  await page.keyboard.press('Enter')
  await expectText(mapStatus(page), text.ready)
  await focusByTab(page, summary(page).getByRole('group', { name: text.day }).getByRole('button').first())
  // Hovering scrolls the canvas into view, so the wheel is measured from there.
  await mapBlock(page).locator('canvas').hover()
  const before = await page.evaluate(() => window.scrollY)
  await page.mouse.wheel(0, 400)
  await page.waitForFunction((start) => window.scrollY > start, before, { timeout: WAIT_MS })
  if (await page.evaluate(() => window.__geolocationCalls) !== 0) throw new Error('the map requested geolocation')
  assertPrivateRequests(cartography)
  if (!cartography.requests.some((request) => request.endsWith(STYLE_PATH))) throw new Error('the configured style was not used')
  if (cartography.reliefMismatches === 0) throw new Error('the mismatched relief was never requested')
  if (await page.evaluate(() => document.documentElement.scrollWidth) > width) throw new Error(`page overflows at ${width} px`)
}

// A map that fails while loading keeps every route control usable, offers an
// explicit retry without taking focus, and recovers without consulting the
// route again, keeping focus on the retry control.
const mapFailure = (base, path, prefix, text) => async (page) => {
  const cartography = await interceptCartography(page, base)
  cartography.failStyle = true
  const consultations = []
  page.on('request', (request) => request.url().endsWith('/evaluation') && consultations.push(request.url()))
  await page.goto(`${base}${path(prefix, staticRoute)}`)
  await waitForSummary(page, text)
  await expectText(mapStatus(page), text.failed)
  if (await mapControl(page).evaluate((control) => control === document.activeElement)) throw new Error('failure took focus')
  if ((await mapControl(page).innerText()).trim() !== text.retry) throw new Error('failed map offers no retry')
  if (await page.locator('.maplibregl-map').count() !== 0) throw new Error('failed map stays mounted')
  await summary(page).getByRole('group', { name: text.day }).locator('[data-day-date="2026-10-06"]').press('Enter')
  await expectText(summary(page).locator('[data-day-status]'), text.dayStatus)
  cartography.failStyle = false
  await mapControl(page).focus()
  await page.keyboard.press('Enter')
  await expectText(mapStatus(page), text.ready)
  await assertFocused(mapControl(page))
  await assertWholeTrack(page)
  if (consultations.length !== 1) throw new Error(`${consultations.length} evaluation consultations`)
  assertPrivateRequests(cartography)
}

// Leaving the route removes its map; the catalogue loads its own, so the only
// map left is the catalogue's and cartography settles once it is ready.
// MapLibre keeps its one pooled worker for the page once loaded (its global
// dispatcher holds the pool), so the proof bounds workers instead: returning,
// which loads the route map again, must not add any.
export const MAPLIBRE_POOL_WORKERS = 1

async function openThenLeave(page, cartography, text) {
  await waitForSummary(page, text)
  await expectText(mapStatus(page), text.ready)
  await page.getByRole('link', { name: text.catalogueLink }).click()
  await page.getByRole('heading', { level: 1, name: text.catalogueTitle }).waitFor({ timeout: WAIT_MS })
  await expectText(page.locator('[data-catalogue-map] [role="status"]'), text.catalogueReady)
  await page.waitForFunction(() => document.querySelector('[data-route-map]') === null
    && [...document.querySelectorAll('.maplibregl-map')].every((map) => map.closest('[data-catalogue-map]') !== null), null, { timeout: WAIT_MS })
  await settled(cartography)
  if (page.workers().length > MAPLIBRE_POOL_WORKERS) throw new Error(`${page.workers().length} map workers after leaving`)
}

// Waits until no cartography request has started for half a second.
async function settled(cartography) {
  for (let waited = 0; ; waited += 500) {
    if (waited >= WAIT_MS) throw new Error('cartography requests never settled after leaving')
    const before = cartography.requests.length
    await new Promise((resolve) => setTimeout(resolve, 500))
    if (cartography.requests.length === before) return
  }
}

const mapCleanup = (base, path, prefix, text) => async (page) => {
  const cartography = await interceptCartography(page, base)
  const detail = `${base}${path(prefix, staticRoute)}`
  await page.goto(detail)
  await openThenLeave(page, cartography, text)
  await page.goBack()
  if (!page.url().startsWith(detail)) throw new Error(`back returned to ${page.url()}`)
  await openThenLeave(page, cartography, text)
  assertPrivateRequests(cartography)
}

const text = {
  gl: {
    day: 'Día', notice: 'O mapa carga a cartografía do Instituto Geográfico Nacional',
    retry: 'Reintentar mapa', ready: 'Mapa listo co trazado completo da ruta.', failed: 'Non puidemos mostrar o mapa.',
    zoomIn: 'Achegar', dayStatus: 'martes, 6/10/2026', catalogueLink: 'Volver ao catálogo de rutas',
    catalogueTitle: 'Rutas de sendeirismo', catalogueReady: 'Mapa listo coas rutas da táboa.',
  },
  es: {
    day: 'Día', notice: 'El mapa carga la cartografía del Instituto Geográfico Nacional',
    retry: 'Reintentar mapa', ready: 'Mapa listo con el trazado completo de la ruta.', failed: 'No pudimos mostrar el mapa.',
    zoomIn: 'Acercar', dayStatus: 'martes, 6/10/2026', catalogueLink: 'Volver al catálogo de rutas',
    catalogueTitle: 'Rutas de senderismo', catalogueReady: 'Mapa listo con las rutas de la tabla.',
  },
}

// MapLibre aborts cartography requests it no longer needs after a fit or a
// zoom; how many depends on timing, so only those cancellations are allowed.
// A cartography request the browser abandoned: MapLibre cancels tiles it no
// longer needs, and leaving a page while its map loads aborts the style.
export const abortedCartography = (url, errorText) => errorText === 'net::ERR_ABORTED'
  && CARTOGRAPHY_HOSTS.includes(new URL(url).host)
export const cancelledCartography = (problem) => /^failed https:\/\/(vt-mapabase|xyz-mdt)\.idee\.es\/\S+ net::ERR_ABORTED$/.test(problem)
const styleFailure = [`500 ${STYLE_PATH}`, cancelledCartography]

/** Deterministic map scenarios as [name, expected problems, body]. */
export function mapScenarios(base, path) {
  return [
    ['gl map loads once hydrated and draws the whole track, zooming by keyboard', [cancelledCartography], mapLoading(base, path, '', text.gl, 1280)],
    ['es map at 320 px loads once hydrated and fits the whole track, zooming by keyboard', [cancelledCartography], mapLoading(base, path, '/es', text.es, 320)],
    ['gl map failure keeps the route usable and retries by keyboard', styleFailure, mapFailure(base, path, '', text.gl)],
    ['es map is removed on leaving and adds no worker when loaded again', [cancelledCartography], mapCleanup(base, path, '/es', text.es)],
  ]
}

// The official IGN style, tiles, sprites, glyphs and terrain, without
// interception. It proves feasibility against the live service; an outage is
// reported as a provider failure, never as deterministic acceptance.
const officialSmoke = (base, path) => async (page) => {
  // The runner answers the style for every scenario; this one needs the real service.
  await page.unrouteAll({ behavior: 'ignoreErrors' })
  const failures = []
  page.on('response', (answer) => {
    if (CARTOGRAPHY_HOSTS.includes(new URL(answer.url()).host) && answer.status() >= 400) failures.push(`${answer.status()} ${answer.url()}`)
  })
  await page.goto(`${base}${path('', staticRoute)}`)
  await waitForSummary(page, text.gl)
  await mapStatus(page).filter({ hasText: /Mapa listo|Non puidemos/ }).waitFor({ timeout: 20_000 })
  const outcome = (await mapStatus(page).innerText()).trim()
  if (outcome !== text.gl.ready) throw new Error(`official cartography: ${outcome}; failures ${failures.join(', ') || 'none'}`)
  await assertWholeTrack(page)
  await expectText(mapBlock(page).locator('[data-map-credit]'), '© Instituto Geográfico Nacional')
}

/** The opt-in official-service smoke as [name, expected problems, body]. */
export function officialMapSmoke(base, path) {
  return [['gl map draws the track over the official IGN cartography', [cancelledCartography], officialSmoke(base, path)]]
}
