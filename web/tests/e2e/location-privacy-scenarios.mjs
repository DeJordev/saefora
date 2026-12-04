// Scenario assertions of the location privacy proof (location-privacy.mjs).
// Each scenario drives a generated location page against the real proxied
// API; it never intercepts the application's own responses. It records every
// same-origin API request, every request that leaves the site with the
// headers Chromium sent, and browser storage before and after the map, and
// returns the completed steps for the Go owner to check.

// Sentinels shared with internal/platform/app/location_privacy_browser_test.go.
export const SEARCH_TEXT = 'Sentinela Ourensá'
export const FAILING_SEARCH = 'Fonte privada caída'
export const VISITOR_COOKIE = 'privacy-browser-cookie'
export const VISITOR_AGENT = 'privacy-browser-agent'
const INTERIOR = { latitude: '42.8806137', longitude: '-8.5449173' }
const EXTERIOR = { latitude: '42.5466183', longitude: '-6.5980271' }
const RESOLVED_NAME = 'San Martiño'
const HOSTILE = ['hostile.test', '987654321', '42.7654321']
const SEARCH_PATH = '/api/v1/geographic-name-searches'
const RESOLUTION_PATH = '/api/v1/geographic-name-resolutions'
const EVALUATION_PATH = '/api/v1/location-evaluations'
// The only failed loads a scenario provokes: the failing search and the refusal.
// Headless WebGL also reports GPU performance stalls, which concern no request.
const EXPECTED_CONSOLE = /^(Failed to load resource: the server responded with a status of (422|503) |\[\.WebGL-0x[0-9a-f]+\]GL Driver Message \(OpenGL, Performance, )/
const QUIET_MS = 400

export const privacyScenarios = [
  { name: 'gl-desktop', path: '/localizacions/', locale: 'gl-ES', viewport: { width: 1280, height: 800 }, touch: false },
  { name: 'gl-narrow', path: '/localizacions/', locale: 'gl-ES', viewport: { width: 375, height: 812 }, touch: true },
  { name: 'es-desktop', path: '/es/localizaciones/', locale: 'es-ES', viewport: { width: 1280, height: 800 }, touch: false },
  { name: 'es-narrow', path: '/es/localizaciones/', locale: 'es-ES', viewport: { width: 375, height: 812 }, touch: true },
]

function expect(condition, message) {
  if (!condition) throw new Error(message)
}

// carries reports whether text holds any value, raw or URI-encoded.
function carries(text, values) {
  return values.some((value) => text.includes(value) || text.includes(encodeURIComponent(value)))
}

// Watches the page; `phase` labels each external request by when it left.
function observe(page, origin) {
  const seen = { api: [], external: [], pending: [], problems: [], phase: 'before-map' }
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.protocol === 'data:' || url.protocol === 'blob:') return
    if (request.resourceType() === 'ping') seen.problems.push(`beacon ${request.url()}`)
    if (url.origin === origin) {
      if (url.pathname.startsWith('/api/')) {
        seen.api.push({ method: request.method(), path: url.pathname, query: url.search, body: request.postData() ?? '' })
      }
      return
    }
    const call = { url: request.url(), phase: seen.phase, referer: '', cookie: '' }
    seen.external.push(call)
    seen.pending.push(request.allHeaders().then((headers) => {
      call.referer = headers.referer ?? ''
      call.cookie = headers.cookie ?? ''
    }))
  })
  page.on('console', (message) => {
    if (['error', 'warning'].includes(message.type()) && !EXPECTED_CONSOLE.test(message.text())) {
      seen.problems.push(`console ${message.type()}: ${message.text()}`)
    }
  })
  page.on('pageerror', (error) => seen.problems.push(`page error: ${error.message}`))
  return seen
}

const count = (seen, path) => seen.api.filter((call) => call.path === path).length

async function storage(page) {
  return page.evaluate(async () => ({
    local: Object.entries(localStorage),
    session: Object.entries(sessionStorage),
    cookies: document.cookie.split(';').map((cookie) => cookie.trim().split('=')[0]).filter(Boolean),
    indexedDB: (await indexedDB.databases()).map((database) => database.name),
    caches: await caches.keys(),
    beacons: window.__privacyBeacons,
    geolocation: window.__privacyGeolocation,
  }))
}

async function fill(page, point) {
  await page.locator('#location-latitude').fill(point.latitude)
  await page.locator('#location-longitude').fill(point.longitude)
}

async function submit(page, button, path) {
  const [response] = await Promise.all([page.waitForResponse((answer) => new URL(answer.url()).pathname === path), button.click()])
  return response
}

async function confirm(page, expected) {
  const response = await submit(page, page.locator('[data-coordinate-form] button[type="submit"]'), EVALUATION_PATH)
  if (expected === 'ready') {
    const body = await response.json()
    expect(response.status() === 200 && body.evaluation?.status === 'ready', `evaluation ${response.status()} ${body.evaluation?.status}`)
    await page.locator('[data-confirmed-point]').waitFor()
  } else {
    expect(response.status() === 422 && (await response.text()).includes(expected), `refusal ${response.status()}`)
  }
}

async function search(page, text) {
  await page.locator('#location-search-text').fill(text)
  return submit(page, page.locator('[data-search-form] button[type="submit"]'), SEARCH_PATH)
}

function addressOf(page) {
  return page.evaluate(() => `${location.href} ${JSON.stringify(history.state)}`)
}

// The steps, in the order the Go owner requires; each throws on a failure.
const steps = {
  async 'disclosed'({ page, origin, scenario, seen }) {
    await page.goto(origin + scenario.path)
    await page.locator('#location-search-text').waitFor()
    expect(await page.locator('[data-search-attribution]').isVisible(), 'name sources undisclosed before search')
    expect((await page.locator('[data-location-map]').innerText()).includes('IGN'), 'map connection undisclosed')
    expect(await page.locator('[data-map-canvas]').count() === 0, 'map loaded without a request')
    expect(seen.api.length === 0, 'the page called the API on load')
  },
  async 'typed-without-submit'({ page, seen }) {
    await page.locator('#location-search-text').pressSequentially(FAILING_SEARCH)
    await page.waitForTimeout(QUIET_MS)
    expect(seen.api.length === 0, 'typing sent a request')
  },
  async 'safe-name-error'({ page }) {
    const response = await submit(page, page.locator('[data-search-form] button[type="submit"]'), SEARCH_PATH)
    expect(response.status() === 503 && !carries(await response.text(), HOSTILE), `failing search ${response.status()}`)
    await page.locator('[data-search-retry]').waitFor()
    const shown = await page.locator('body').innerText()
    expect(!carries(shown, HOSTILE), 'the page shows source failure details')
  },
  async 'name-resolved-draft'({ page, seen }) {
    expect((await search(page, SEARCH_TEXT)).status() === 200, 'search failed')
    const choice = page.locator('[data-search-results] input[type="radio"]').first()
    await choice.waitFor()
    const [resolution] = await Promise.all([page.waitForResponse((answer) => answer.url().endsWith(RESOLUTION_PATH)), choice.click()])
    expect(resolution.status() === 200, `resolution ${resolution.status()}`)
    await page.locator('[data-resolution-review]').waitFor()
    expect((await page.locator('#location-latitude').inputValue()) !== '', 'resolution prepared no draft')
    await page.waitForTimeout(QUIET_MS)
    expect(count(seen, EVALUATION_PATH) === 0 && (await page.evaluate(() => location.hash)) === '', 'resolution consulted or linked')
  },
  async 'confirmed-name-point'({ page }) {
    await confirm(page, 'ready')
    await page.waitForFunction(() => location.hash.includes('lat'))
    expect(!carries(await addressOf(page), [SEARCH_TEXT, RESOLVED_NAME]), 'a name entered the address or history')
  },
  async 'weather-refusal'({ page }) {
    await fill(page, EXTERIOR)
    await confirm(page, 'outside_galicia')
    expect((await page.locator('[data-consultation-status]').innerText()).trim() !== '', 'refusal not shown')
    expect(await page.locator('[data-map-canvas]').count() === 0, 'refusal needed the map')
  },
  async 'confirmed-manual-point'({ page }) {
    await fill(page, INTERIOR)
    await confirm(page, 'ready')
    await page.waitForFunction((latitude) => location.hash.includes(latitude), INTERIOR.latitude)
  },
  async 'shared-confirmed'({ page, origin, scenario }) {
    await page.locator('[data-share] button').click()
    await page.waitForFunction(() => document.querySelector('[data-share-status]')?.textContent?.trim())
    const manual = page.locator('#location-share-url')
    const link = (await manual.count()) > 0 ? await manual.inputValue() : await page.evaluate(() => navigator.clipboard.readText())
    const shared = new URL(link)
    expect(shared.origin + shared.pathname === origin + scenario.path && link.includes(INTERIOR.latitude), `shared ${shared.pathname}`)
    expect(!carries(link, [SEARCH_TEXT, RESOLVED_NAME, VISITOR_COOKIE]) && shared.search === '', 'shared link carries more than the point')
  },
  async 'map-activated'(state) {
    const { page, seen } = state
    await Promise.all(seen.pending)
    expect(seen.external.length === 0, `requests left the site before the map: ${seen.external.map((call) => call.url)}`)
    state.storage.before = await storage(page)
    seen.phase = 'map'
    await page.locator('[data-map-control]').click()
    await page.locator('[data-map-canvas] canvas').waitFor()
    await page.waitForFunction(() => [...document.querySelectorAll('[data-location-map] [role="status"]')]
      .some((status) => status.textContent.trim() === 'Mapa cargado.'))
    for (let waited = 0; !seen.external.some((call) => call.url.endsWith('.pbf')); waited += 100) {
      expect(waited < 10_000, 'the ready map requested no tile')
      await page.waitForTimeout(100)
    }
  },
  async 'map-prepared-without-consultation'(state) {
    const { page, seen, scenario } = state
    const before = { evaluations: count(seen, EVALUATION_PATH), hash: await page.evaluate(() => location.hash) }
    const latitude = await page.locator('#location-latitude').inputValue()
    const canvas = page.locator('[data-map-canvas] canvas')
    await canvas.scrollIntoViewIfNeeded()
    const box = await canvas.boundingBox()
    const [x, y] = [box.x + box.width * 0.3, box.y + box.height * 0.4]
    await (scenario.touch ? page.touchscreen.tap(x, y) : page.mouse.click(x, y))
    await page.waitForFunction((old) => document.getElementById('location-latitude').value !== old, latitude)
    await page.locator('[data-marker-role="draft"]').first().waitFor({ state: 'attached' })
    await page.waitForTimeout(QUIET_MS)
    expect(count(seen, EVALUATION_PATH) === before.evaluations, 'map preparation consulted the weather')
    expect((await page.evaluate(() => location.hash)) === before.hash, 'map preparation changed the link')
    state.storage.afterMap = await storage(page)
  },
  async 'external-navigation'(state) {
    const { page, seen } = state
    seen.phase = 'navigation'
    await Promise.all([page.waitForURL('https://www.scne.es/**'), page.locator('[data-map-credit] a').first().click()])
    seen.phase = 'after'
  },
}

// checkStorage reports personal or new storage: only the visitor cookie and
// the visual theme preference (`saefora-theme`) may exist, nothing may hold an
// input, and the map may add no site storage.
function checkStorage({ before, afterMap }) {
  const problems = []
  for (const [name, snapshot] of Object.entries({ before, afterMap })) {
    if (carries(JSON.stringify(snapshot), [SEARCH_TEXT, RESOLVED_NAME, INTERIOR.latitude, INTERIOR.longitude])) problems.push(`${name} storage holds an input`)
    const nonThemeLocal = snapshot.local.filter(([key, value]) => !(key === 'saefora-theme' && (value === 'light' || value === 'dark')))
    if (nonThemeLocal.length + snapshot.session.length + snapshot.indexedDB.length !== 0) problems.push(`${name} storage has non-theme entries`)
    if (snapshot.cookies.join() !== 'visitor' || snapshot.beacons !== 0 || snapshot.geolocation !== 0) problems.push(`${name} cookies, beacons or geolocation`)
  }
  if (JSON.stringify(afterMap.caches) !== JSON.stringify(before.caches)) problems.push(`map added caches ${afterMap.caches}`)
  return problems
}

/**
 * Runs one scenario in its own context and returns its report entry; a
 * failed step throws after the context is closed.
 */
export async function runPrivacyScenario(browser, origin, scenario) {
  const context = await browser.newContext({
    locale: scenario.locale, viewport: scenario.viewport, hasTouch: scenario.touch, isMobile: scenario.touch,
    userAgent: VISITOR_AGENT, ignoreHTTPSErrors: true, permissions: ['clipboard-read', 'clipboard-write'], serviceWorkers: 'block',
  })
  try {
    await context.addCookies([{ name: 'visitor', value: VISITOR_COOKIE, url: origin }])
    await context.addInitScript(() => {
      window.__privacyBeacons = 0
      window.__privacyGeolocation = 0
      navigator.sendBeacon = () => { window.__privacyBeacons += 1; return false }
      for (const method of ['getCurrentPosition', 'watchPosition']) navigator.geolocation[method] = () => { window.__privacyGeolocation += 1 }
    })
    const page = await context.newPage()
    page.setDefaultTimeout(15_000)
    const state = { page, origin, scenario, seen: observe(page, origin), storage: {} }
    const completed = []
    for (const [name, step] of Object.entries(steps)) {
      try {
        await step(state)
      } catch (error) {
        throw new Error(`${scenario.name} ${name}: ${error.message}`, { cause: error })
      }
      completed.push(name)
    }
    await Promise.all(state.seen.pending)
    const { api, external, problems } = state.seen
    return { name: scenario.name, viewport: `${scenario.viewport.width}x${scenario.viewport.height}`, touch: scenario.touch,
      steps: completed, api, external, storage: state.storage, problems: [...problems, ...checkStorage(state.storage)] }
  } finally {
    await context.close()
  }
}
