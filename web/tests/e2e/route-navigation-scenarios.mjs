// Generated catalogue and route detail scenarios for shareable navigation,
// run by the static proof's lifecycle (route-detail-static.mjs): filters and
// days in URLs, replace-only history, same-tab return with rows, scroll and
// focus, and request counts. The filtered catalogue is served by
// navigationListing; the unfiltered one stays the runner's single page.
import { noHorizonRoute, staticRoute } from './route-detail-evaluation-fixtures.mjs'
import { cancelledCartography } from './route-detail-map-scenarios.mjs'
import { assertFocused, expectText, summary, WAIT_MS } from './route-detail-page.mjs'

const AREA = '-9.3,41.8,-6.7,43.8'
const EMPTY_AREA = '0,0,1,1'
const DURATION = '240'
const PAGE_SIZE = 20

// 45 summaries in three pages; the static route is the sixth row of table page three.
const filler = (index) => ({
  id: `10000000-0000-4000-8000-${String(index).padStart(12, '0')}`,
  name: { gl: `Ruta de exploración ${index}`, es: `Ruta de exploración ${index}` },
  shortDescription: { gl: 'Tarxeta de proba.' }, distanceMeters: 5000, ascentMeters: 100,
  intendedDurationMinutes: 120, bbox: [-8.2, 42.6, -8.1, 42.7],
})
const listing = Array.from({ length: 45 }, (_, index) => (index === 25
  ? { ...staticRoute, bbox: [-8.2, 42.6, -8.1, 42.7] }
  : filler(index)))
const cursors = { 'nav-2': 1, 'nav-3': 2 }

/**
 * The fixture answer to a list request carrying navigation parameters, or
 * undefined for the plain catalogue. Any first page lists the same routes; a
 * continuation must repeat the filtered catalogue's area and duration,
 * otherwise it is rejected as the API would reject a mismatched cursor.
 */
export function navigationListing(url) {
  const bbox = url.searchParams.get('bbox')
  const cursor = url.searchParams.get('cursor')
  if (bbox === null && cursor === null && !url.searchParams.has('maxDurationMinutes')) return undefined
  if (bbox === EMPTY_AREA) return { status: 200, body: { items: [] } }
  // A repaired link retains duration alone, with no area-bound cursor.
  if (bbox === null && cursor === null && url.searchParams.get('maxDurationMinutes') === DURATION) {
    return { status: 200, body: { items: listing } }
  }
  const pageIndex = cursor === null ? 0 : cursors[cursor]
  const repeated = cursor === null || (bbox === AREA && url.searchParams.get('maxDurationMinutes') === DURATION)
  if (pageIndex === undefined || !repeated) {
    return { status: 400, body: { code: 'invalid_request' } }
  }
  const items = listing.slice(pageIndex * PAGE_SIZE, (pageIndex + 1) * PAGE_SIZE)
  const nextCursor = Object.keys(cursors).find((key) => cursors[key] === pageIndex + 1)
  return { status: 200, body: nextCursor === undefined ? { items } : { items, nextCursor } }
}

const filtered = (prefix) => `${prefix}/rutas/?bbox=${AREA}&maxDurationMinutes=${DURATION}`
const detail = (prefix, item) => `${prefix}/rutas/${item.id}/`
const rows = (page) => page.locator('main tbody [data-route-link]')
const nextPage = (page, prefix) => page.getByRole('button', { name: prefix ? 'Página siguiente' : 'Páxina seguinte' })
const historyLength = (page) => page.evaluate(() => history.length)
const scrollY = (page) => page.evaluate(() => window.scrollY)

// Records list and evaluation requests from now on.
function requests(page) {
  const seen = { list: [], evaluation: [] }
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === '/api/v1/routes') seen.list.push(url)
    if (url.pathname.endsWith('/evaluation')) seen.evaluation.push(url)
  })
  return seen
}

async function expectCount(locator, count) {
  for (let waited = 0; waited < WAIT_MS; waited += 100) {
    if (await locator.count() === count) return
    await new Promise((resolveWait) => setTimeout(resolveWait, 100))
  }
  throw new Error(`expected ${count} elements, found ${await locator.count()}`)
}

async function expectScroll(page, expected) {
  for (let waited = 0; waited < WAIT_MS; waited += 100) {
    if (Math.abs(await scrollY(page) - expected) <= 2) return
    await new Promise((resolveWait) => setTimeout(resolveWait, 100))
  }
  throw new Error(`scroll ${await scrollY(page)} instead of ${expected}`)
}

function expectEqual(actual, expected, what) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) {
    throw new Error(`${what}: ${JSON.stringify(actual)} instead of ${JSON.stringify(expected)}`)
  }
}

// The API drains three pages independently of local table pagination.
function expectDrain(seen) {
  expectEqual(seen.list.map(({ searchParams: params }) =>
    ['limit', 'bbox', 'maxDurationMinutes', 'cursor'].map(key => params.get(key))),
  [null, 'nav-2', 'nav-3'].map(cursor => ['100', AREA, DURATION, cursor]), 'filtered requests')
}

async function exploreAndOpen(page, base, prefix) {
  const seen = requests(page)
  await page.goto(`${base}${filtered(prefix)}`)
  await expectText(page.locator('main'), '1–10 de 45')
  expectDrain(seen)
  for (const range of ['11–20', '21–30']) {
    await nextPage(page, prefix).press('Enter')
    await expectText(page.locator('main'), range + ' de 45')
  }
  await expectCount(rows(page), 10)
  expectDrain(seen)
  const link = page.getByRole('link', { name: staticRoute.name.gl })
  await link.focus()
  const left = await scrollY(page)
  if (left < 100) throw new Error(`catalogue scrolled only ${left} px before leaving`)
  await Promise.all([page.waitForURL(`${base}${detail(prefix, staticRoute)}**`), page.keyboard.press('Enter')])
  await expectText(page.locator('h1'), staticRoute.name.gl)
  await page.locator('[data-route-map] canvas').waitFor({ timeout: WAIT_MS })
  return { left, link }
}

// The return shows the explored list at once: no request, same filters and
// cursor, the saved scroll offset and focus back on the followed link.
async function expectRestored(page, base, prefix, seen, left) {
  await page.waitForURL(`${base}${filtered(prefix)}`)
  await expectCount(rows(page), 10)
  await expectScroll(page, left)
  await assertFocused(page.getByRole('link', { name: staticRoute.name.gl }))
  if ((await page.getByLabel('Duración máxima').inputValue()) !== DURATION) throw new Error('duration filter not restored')
  expectEqual(seen.list.length, 0, 'list requests on return')
  await nextPage(page, prefix).press('Enter')
  await expectText(page.locator('main'), '31–40 de 45')
  await nextPage(page, prefix).press('Enter')
  await expectCount(rows(page), 5)
  expectEqual(seen.list.length, 0, 'local pagination requests')
}

const backRestores = (base, prefix) => async (page) => {
  const { left } = await exploreAndOpen(page, base, prefix)
  const seen = requests(page)
  await page.goBack()
  await expectRestored(page, base, prefix, seen, left)
}

const linkRestores = (base, prefix, linkName) => async (page) => {
  const { left } = await exploreAndOpen(page, base, prefix)
  const back = page.getByRole('link', { name: linkName })
  expectEqual(await back.getAttribute('href'), filtered(prefix), 'catalogue link href')
  const entries = await historyLength(page)
  const seen = requests(page)
  await back.focus()
  await page.keyboard.press('Enter')
  await expectRestored(page, base, prefix, seen, left)
  expectEqual(await historyLength(page), entries, 'history entries after the catalogue link')
}

/** The navigation scenarios, as [name, expected problems, body] entries. */
export function navigationScenarios(base, shellPayload) {
  return [
    ['gl Back restores a filtered catalogue on page three with scroll and focus', [], backRestores(base, '')],
    ['es catalogue link restores a filtered catalogue on page three', [], linkRestores(base, '/es', 'Volver al catálogo de rutas')],
    ['gl shared filtered link and reload drain all pages once each', [], async (page) => {
      const seen = requests(page)
      await page.goto(`${base}${filtered('')}`)
      await expectText(page.locator('main'), '1–10 de 45')
      expectDrain(seen)
      seen.list.length = 0
      await page.reload()
      await expectText(page.locator('main'), '1–10 de 45')
      expectDrain(seen)
      expectEqual(await page.locator('link[rel="canonical"]').getAttribute('href'), 'https://saefora.com/rutas/', 'canonical')
      expectEqual(await page.locator('link[rel="alternate"][hreflang="es"]').getAttribute('href'), 'https://saefora.com/es/rutas/', 'alternate')
    }],
    ['es malformed link filters are announced and repaired', [], async (page) => {
      const entries = await historyLength(page)
      await page.goto(`${base}/es/rutas/?bbox=1,2,3&maxDurationMinutes=${DURATION}&ref=correo`)
      await expectText(page.locator('[data-link-notices] p'), 'La zona del enlace no es válida y no se ha aplicado.')
      await page.waitForURL(`${base}/es/rutas/?ref=correo&maxDurationMinutes=${DURATION}`)
      expectEqual(await historyLength(page), entries + 1, 'history entries after repair')
      await assertFocused(page.locator('body'))
    }],
    ['gl empty linked area is explained', [], async (page) => {
      await page.goto(`${base}/rutas/?bbox=${EMPTY_AREA}`)
      await expectText(page.locator('section > [role="status"]').first(), 'Non hai rutas na zona visible do mapa.')
    }],
    // Going back can leave before the route map has loaded its style.
    ['gl day changes replace history and Back returns to the catalogue', [cancelledCartography], async (page) => {
      await page.goto(`${base}/rutas/`)
      // Only the live catalogue, not the generated listing, navigates in place.
      const link = page.locator('[data-route-link]', { hasText: staticRoute.name.gl })
      await link.focus()
      const seen = requests(page)
      await Promise.all([page.waitForURL(`${base}${detail('', staticRoute)}?date=2026-10-05`), page.keyboard.press('Enter')])
      const entries = await historyLength(page)
      await summary(page).locator('[data-day-date="2026-10-06"]').press('Enter')
      await page.waitForURL(`${base}${detail('', staticRoute)}?date=2026-10-06`)
      expectEqual(await historyLength(page), entries, 'history entries after a day change')
      expectEqual(seen.evaluation.length, 1, 'evaluation consultations')
      await page.goBack()
      await page.waitForURL(`${base}/rutas/`)
      await assertFocused(page.getByRole('link', { name: staticRoute.name.gl }))
      expectEqual(seen.list.length, 0, 'list requests on return')
    }],
    ['es expired linked day falls back with an explanation', [], async (page) => {
      await page.goto(`${base}${detail('/es', staticRoute)}?date=2026-10-01`)
      await expectText(summary(page).locator('[data-day-status]'),
        'El día del enlace no tiene tramos; se muestra el primero disponible.')
      await page.waitForURL(`${base}${detail('/es', staticRoute)}?date=2026-10-05`)
      expectEqual(await summary(page).locator('[data-day-date][aria-pressed="true"]').getAttribute('data-day-date'), '2026-10-05', 'selected day')
      expectEqual(await page.locator('link[rel="canonical"]').getAttribute('href'),
        `https://saefora.com${detail('/es', staticRoute)}`, 'canonical')
    }],
    ['gl linked day without candidates is kept or dropped', [shellPayload('')], async (page) => {
      await page.goto(`${base}${detail('', noHorizonRoute)}?date=2026-10-07`)
      await expectText(summary(page).locator('[data-day-status]'),
        'O día da ligazón non ten tramos dispoñibles.')
      expectEqual(new URL(page.url()).searchParams.get('date'), '2026-10-07', 'kept valid day')
      await page.goto(`${base}${detail('', noHorizonRoute)}?date=2026-02-30`)
      await expectText(summary(page).locator('[data-day-status]'), 'O día da ligazón non é válido.')
      await page.waitForURL(`${base}${detail('', noHorizonRoute)}`)
    }],
    ['gl new tab and direct entry do not inherit the catalogue origin', [], async (page) => {
      await exploreAndOpen(page, base, '')
      await page.goBack()
      await expectCount(rows(page), 10)
      const link = page.getByRole('link', { name: staticRoute.name.gl })
      const [opened] = await Promise.all([page.context().waitForEvent('page'), link.click({ modifiers: ['ControlOrMeta'] })])
      await expectText(opened.locator('h1'), staticRoute.name.gl)
      const back = opened.getByRole('link', { name: 'Volver ao catálogo de rutas' })
      expectEqual(await back.getAttribute('href'), '/rutas/', 'new tab catalogue link')
      expectEqual(page.url(), `${base}${filtered('')}`, 'origin tab URL')
      await opened.locator('[data-route-map] canvas').waitFor({ timeout: WAIT_MS })
      await opened.close()
      await page.goto(`${base}${detail('', staticRoute)}`)
      await page.locator('[data-route-map] canvas').waitFor({ timeout: WAIT_MS })
      const direct = page.getByRole('link', { name: 'Volver ao catálogo de rutas' })
      expectEqual(await direct.getAttribute('href'), '/rutas/', 'direct catalogue link')
      const seen = requests(page)
      await direct.focus()
      await Promise.all([page.waitForURL(`${base}/rutas/`), page.keyboard.press('Enter')])
      await page.getByRole('link', { name: staticRoute.name.gl }).waitFor({ timeout: WAIT_MS })
      expectEqual(seen.list.map((url) => url.search), ['?limit=100'], 'initial catalogue request')
    }],
  ]
}
