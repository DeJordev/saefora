/**
 * Page and control support of the real location browser smoke. It reads the
 * Go owner's manifests, advances the owner's ordered control phases from the
 * Node test process only, observes every browser request and operates the
 * localized location page with the keyboard. Expected text is literal locale
 * text or manifest values; nothing is computed with the application's
 * formatters, and no request is fulfilled or replaced: the page talks to the
 * real proxy, API and database.
 */
import { readFileSync } from 'node:fs'

import { expect, type Locator, type Page } from '@playwright/test'

import type { LocationEvaluationResponse } from '../../generated/types.gen'
import { CARTOGRAPHY_HOSTS, serveBlankCartography, STYLE_PATH } from '../e2e/route-detail-map-scenarios.mjs'

import {
  parseLocationSmokeControl,
  parseLocationSmokeManifest,
  type LocationSmokeControl,
  type LocationSmokeManifest,
  type SmokeCategory,
  type SmokeCoordinate,
  type SmokeJourney,
  type SmokeJourneyId,
  type SmokeSearch,
} from './location-smoke-manifest'

export const evaluationPath = '/api/v1/location-evaluations'
export const searchPath = '/api/v1/geographic-name-searches'
export const resolutionPath = '/api/v1/geographic-name-resolutions'
const apiPosts = new Set([evaluationPath, searchPath, resolutionPath])
// The owner bounds each phase's storage work at 10 s; this also covers the request.
const CONTROL_TIMEOUT_MS = 15_000
// Coordinates are compared numerically after parsing the visible decimal text.
const COORDINATE_TOLERANCE = 1e-9
// Longer than Chromium's one-second type-ahead window of a closed list.
const TYPE_AHEAD_LAPSE_MS = 1_100

/** Reviewed locale text the smoke reads. */
export const smokeLocales = {
  gl: {
    path: '/localizacions/',
    disclosure: 'Ao premer «Buscar», o texto envíase a CartoCiudad',
    searchLabel: 'Nome do lugar',
    found: (count: number) => `Atopáronse ${count} lugares.`,
    results: 'Resultados da busca',
    resolved: 'Preparouse o punto do lugar escollido. Aínda non se consultou o tempo.',
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    duration: 'Duración das xanelas',
    day: 'Día',
    confirm: 'Consultar o punto',
    refresh: 'Actualizar',
    retry: 'Reintentar',
    loaded: /^Valoración cargada: \d+ xanelas candidatas en total\.$/,
    temporaryFailure: 'Non foi posible valorar a predición neste momento. Téntao de novo.',
    previousResult: 'Este é o resultado da consulta anterior, conservado durante a actualización ou tras un fallo temporal.',
    consulted: 'Consulta feita o ',
    candidates: (hours: number) => `Tramos do día ${hours} h`,
    run: 'Predición WRF 1km da execución do ',
    selected: 'Punto escollido',
    queried: 'Punto consultado na predición',
    categories: { favorable: 'Favorable', mixed: 'Mixta', unfavorable: 'Desfavorable', incomplete: 'Valoración incompleta' },
    variables: {
      'Temperatura do aire': 'air_temperature',
      'Precipitación nunha hora': 'hourly_precipitation',
      'Velocidade do vento': 'wind_speed',
      'Dirección do vento': 'wind_direction',
      'Cota de neve': 'snow_level',
    },
  },
  es: {
    path: '/es/localizaciones/',
    disclosure: 'Al pulsar «Buscar», el texto se envía a CartoCiudad',
    searchLabel: 'Nombre del lugar',
    found: (count: number) => `Se han encontrado ${count} lugares.`,
    results: 'Resultados de la búsqueda',
    resolved: 'Se ha preparado el punto del lugar elegido. Todavía no se ha consultado el tiempo.',
    latitude: 'Latitud',
    longitude: 'Longitud',
    duration: 'Duración de las ventanas',
    day: 'Día',
    confirm: 'Consultar el punto',
    refresh: 'Actualizar',
    retry: 'Reintentar',
    loaded: /^Valoración cargada: \d+ ventanas candidatas en total\.$/,
    temporaryFailure: 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.',
    previousResult: 'Este es el resultado de la consulta anterior, conservado durante la actualización o tras un fallo temporal.',
    consulted: 'Consulta realizada el ',
    candidates: (hours: number) => `Tramos del día ${hours} h`,
    run: 'Predicción WRF 1km de la ejecución del ',
    selected: 'Punto elegido',
    queried: 'Punto consultado en la predicción',
    categories: { favorable: 'Favorable', mixed: 'Mixta', unfavorable: 'Desfavorable', incomplete: 'Valoración incompleta' },
    variables: {
      'Temperatura del aire': 'air_temperature',
      'Precipitación en una hora': 'hourly_precipitation',
      'Velocidad del viento': 'wind_speed',
      'Dirección del viento': 'wind_direction',
      'Cota de nieve': 'snow_level',
    },
  },
} as const

export type SmokeCopy = (typeof smokeLocales)[keyof typeof smokeLocales]

/** The owner's manifests, read once from the paths its runner passed. */
export function loadSmokeManifests(): { manifest: LocationSmokeManifest, control: LocationSmokeControl } {
  const manifest = parseLocationSmokeManifest(readFileSync(process.env.E2E_LOCATION_SMOKE_MANIFEST!, 'utf8'))
  const control = parseLocationSmokeControl(readFileSync(process.env.E2E_LOCATION_SMOKE_CONTROL!, 'utf8'), manifest)
  return { manifest, control }
}

/** The manifest's journey `id`. */
export function smokeJourney(manifest: LocationSmokeManifest, id: SmokeJourneyId): SmokeJourney {
  return manifest.cases.find((journey) => journey.id === id)!
}

export type SmokePhase = { phase: 'begin' | 'arm' | 'recover' | 'finish' } | { phase: 'checkpoint', stage: 'cold' | 'durations' | 'refresh' }

/**
 * Asks the owner to apply the journey's next phase. Only 204 advances it; a
 * refusal names the phase and status, never the token.
 */
export async function advanceSmoke(control: LocationSmokeControl, journey: SmokeJourneyId, step: SmokePhase): Promise<void> {
  const answer = await fetch(`${control.origin}/control`, {
    method: 'POST',
    headers: { 'Authorization': `Bearer ${control.token}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({ run: control.run, case: journey, ...step }),
    signal: AbortSignal.timeout(CONTROL_TIMEOUT_MS),
  })
  await answer.body?.cancel()
  if (answer.status !== 204) {
    throw new Error(`The location smoke owner refused ${journey} ${step.phase}${'stage' in step ? ` ${step.stage}` : ''} with ${answer.status}.`)
  }
}

/** One observed evaluation exchange: the sent body, its bounds and the API answer. */
export type SmokeExchange = { body: unknown, sent: number, received: number, status: number, answer: Record<string, unknown> }

const mapStyleURL = `https://${CARTOGRAPHY_HOSTS[0]}${STYLE_PATH}`

/** Everything the page requested, and every failure signal the smoke must not see. */
export type SmokeObservation = {
  /** Every API POST in request order: name searches, resolutions and evaluations. */
  posts: { path: string, body: unknown }[]
  evaluations: SmokeExchange[]
  unexpected: string[]
  failures: string[]
}

/**
 * Observes the page. Only same-origin GETs outside the API, POSTs to the
 * search, resolution and evaluation paths and the map style, answered with a
 * blank style because maps load on opening, are expected; any other request,
 * any failed request or error status, console error or page error is
 * recorded as a failure.
 */
export async function observeSmokePage(page: Page, origin: string): Promise<SmokeObservation> {
  const observation: SmokeObservation = { posts: [], evaluations: [], unexpected: [], failures: [] }
  await page.context().addCookies([{ name: 'visitor', value: 'privacy-cookie', url: origin }])
  await page.addInitScript(() => {
    const reportGeolocation = () => console.error('Unexpected geolocation call')
    navigator.geolocation.getCurrentPosition = reportGeolocation
    navigator.geolocation.watchPosition = () => {
      reportGeolocation()
      return 0
    }
  })
  await page.route('**/*', async (route) => {
    if (new URL(route.request().url()).origin !== origin) {
      await route.abort()
      return
    }
    await route.continue()
  })
  await serveBlankCartography(page)
  const sent = new Map<object, number>()
  page.on('request', (request) => {
    const url = new URL(request.url())
    const post = request.method() === 'POST' && apiPosts.has(url.pathname)
    const asset = request.method() === 'GET' && !url.pathname.startsWith('/api/')
    if (request.url() === mapStyleURL) return
    if (url.origin !== origin || !(post || asset)) observation.unexpected.push(`${request.method()} ${url.origin}${url.pathname}`)
    if (post) observation.posts.push({ path: url.pathname, body: request.postDataJSON() })
    if (post && url.pathname === evaluationPath) sent.set(request, Date.now())
  })
  page.on('response', async (response) => {
    const request = response.request()
    const path = new URL(response.url()).pathname
    if (response.status() >= 400) observation.failures.push(`${response.status()} ${path}`)
    if (request.method() === 'POST' && apiPosts.has(path) && response.headers()['cache-control'] !== 'no-store') {
      observation.failures.push(`missing Cache-Control: no-store on ${path}`)
    }
    if (!sent.has(request)) return
    const exchange = { body: request.postDataJSON(), sent: sent.get(request)!, received: Date.now(), status: response.status(), answer: {} }
    observation.evaluations.push(exchange)
    exchange.answer = await response.json() as Record<string, unknown>
  })
  page.on('requestfailed', (request) => observation.failures.push(`failed ${new URL(request.url()).pathname}`))
  page.on('console', (message) => {
    if (message.type() === 'error') observation.failures.push(`console ${message.text()}`)
  })
  page.on('pageerror', (error) => observation.failures.push(`page ${error.message}`))
  return observation
}

const status = (page: Page) => page.locator('[data-consultation-status]')
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] [data-candidate-row]')
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const TAB_CYCLE_LIMIT = 80

/**
 * Presses Tab until `target` has focus, failing after a bounded number of
 * steps. The bound must exceed one full tab cycle of a loaded result, whose
 * candidate list adds one stop per window of a real forecast day.
 */
async function focusByKeyboard(page: Page, target: Locator): Promise<void> {
  for (let step = 0; step < TAB_CYCLE_LIMIT; step++) {
    if (await target.evaluate((element) => element === document.activeElement)) return
    await page.keyboard.press('Tab')
  }
  await expect(target).toBeFocused()
}

/** Performs `action` and requires the next answer from `path` to be a 200. */
async function answers(page: Page, path: string, action: () => Promise<void>): Promise<void> {
  const answered = page.waitForResponse((response) => new URL(response.url()).pathname === path)
  await action()
  expect((await answered).status()).toBe(200)
}

/** Waits for the next evaluation answer the action causes, and the loaded result. */
async function settles(page: Page, copy: SmokeCopy, hours: number, action: () => Promise<void>): Promise<void> {
  await answers(page, evaluationPath, action)
  await expect(status(page)).toHaveText(copy.loaded)
  await expect(page.getByRole('heading', { name: copy.candidates(hours), exact: true })).toBeVisible()
}

/** Types the selected point, keeps the default 2 hours and confirms with Enter. */
export async function confirmCoordinate(page: Page, copy: SmokeCopy, point: SmokeCoordinate): Promise<void> {
  await focusByKeyboard(page, field(page, copy.latitude))
  await page.keyboard.type(String(point.latitude))
  await page.keyboard.press('Tab')
  await expect(field(page, copy.longitude)).toBeFocused()
  await page.keyboard.type(String(point.longitude))
  await page.keyboard.press('Tab')
  await expect(field(page, copy.duration)).toHaveValue('2')
  await page.keyboard.press('Tab')
  await expect(page.getByRole('button', { name: copy.confirm, exact: true })).toBeFocused()
  await settles(page, copy, 2, () => page.keyboard.press('Enter'))
}

const searchResults = (page: Page, copy: SmokeCopy) =>
  page.getByRole('group', { name: copy.results, exact: true }).getByRole('radio')

/**
 * Submits the disclosed search with Enter. Typing sends nothing; the real
 * sources' results appear in the manifest's order with their literal names,
 * and none is chosen.
 */
export async function searchName(page: Page, copy: SmokeCopy, observation: SmokeObservation, search: SmokeSearch): Promise<void> {
  await expect(page.getByText(copy.disclosure, { exact: false })).toBeVisible()
  await focusByKeyboard(page, field(page, copy.searchLabel))
  await page.keyboard.type(search.text)
  // Leave the search unsubmitted long enough to expose a debounced request.
  await page.waitForTimeout(1_100)
  expect(observation.posts).toEqual([])
  await answers(page, searchPath, () => page.keyboard.press('Enter'))
  await expect(page.locator('[data-search-status]')).toHaveText(copy.found(search.results.length))
  const radios = searchResults(page, copy)
  await expect(radios).toHaveCount(search.results.length)
  const shown = await radios.evaluateAll((items) => items.map((item) => ({
    value: (item as HTMLInputElement).value, checked: (item as HTMLInputElement).checked, label: item.parentElement?.textContent?.trim() ?? '' })))
  expect(shown.map(({ value, checked }) => ({ value, checked }))).toEqual(search.results.map(({ source, id }) => ({ value: `${source}:${id}`, checked: false })))
  search.results.forEach((result, index) => expect(shown[index]!.label.startsWith(`${result.name} — `), result.name).toBe(true))
}

/**
 * Chooses the manifest's explicit result with the keyboard. Focus alone on
 * the first result chooses nothing; ArrowUp then moves to the last result,
 * which must be the non-first choice, so no other result is resolved on the
 * way. Its resolution prepares the point for review and consults nothing.
 */
export async function chooseResult(page: Page, copy: SmokeCopy, observation: SmokeObservation, search: SmokeSearch, point: SmokeCoordinate): Promise<void> {
  const index = search.results.findIndex(({ source, id }) => source === search.choice.source && id === search.choice.id)
  expect(index, 'the choice is the last, non-first result').toBe(search.results.length - 1)
  expect(index).toBeGreaterThan(0)
  const radios = searchResults(page, copy)
  await focusByKeyboard(page, radios.first())
  await expect(radios.first()).not.toBeChecked()
  await answers(page, resolutionPath, () => page.keyboard.press('ArrowUp'))
  await expect(radios.nth(index)).toBeChecked()
  await expect(radios.nth(index)).toBeFocused()
  await expect(page.locator('[data-resolution-status]')).toHaveText(copy.resolved)
  await expect(page.locator('[data-resolution-review]')).toContainText(search.results[index]!.name)
  await expect(field(page, copy.latitude)).toHaveValue(String(point.latitude))
  await expect(field(page, copy.longitude)).toHaveValue(String(point.longitude))
  await expect(page.locator('[data-confirmed-point]')).toHaveCount(0)
  expect(observation.posts).toEqual([{ path: searchPath, body: { text: search.text } }, { path: resolutionPath, body: search.choice }])
}

/** Confirms the prepared point with the default 2 hours from its button. */
export async function confirmPrepared(page: Page, copy: SmokeCopy): Promise<void> {
  await expect(field(page, copy.duration)).toHaveValue('2')
  await focusByKeyboard(page, page.getByRole('button', { name: copy.confirm, exact: true }))
  await settles(page, copy, 2, () => page.keyboard.press('Enter'))
}

/** Selects the dated button by keyboard and verifies its localized weekday. */
export async function chooseDay(page: Page, copy: SmokeCopy, locale: 'gl' | 'es', day: string): Promise<void> {
  const button = page.getByRole('group', { name: copy.day }).locator(`[data-day-date="${day}"]`)
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'long', timeZone: 'UTC' }).format(new Date(`${day}T12:00:00Z`))
  await expect(button).toContainText(weekday)
  await focusByKeyboard(page, button)
  await page.keyboard.press('Enter')
  await expect(button).toHaveAttribute('aria-pressed', 'true')
}

/**
 * Chooses `hours` by type-ahead in the duration list; the selected day stays.
 * Chromium joins keys typed into one list within a second into a single
 * search ("4" then "6" seeks "46"), so the earlier search must lapse first.
 */
export async function chooseDuration(page: Page, copy: SmokeCopy, hours: 4 | 6, day: string): Promise<void> {
  await page.waitForTimeout(TYPE_AHEAD_LAPSE_MS)
  await focusByKeyboard(page, field(page, copy.duration))
  await settles(page, copy, hours, () => page.keyboard.type(String(hours)))
  await expect(page.getByRole('group', { name: copy.day }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', day)
}

/** Activates Update with the keyboard and waits for the refreshed result. */
export async function refresh(page: Page, copy: SmokeCopy, hours: number): Promise<void> {
  const update = page.getByRole('button', { name: copy.refresh, exact: true })
  await focusByKeyboard(page, update)
  await settles(page, copy, hours, () => page.keyboard.press('Enter'))
  await expect(update).toBeFocused()
}

const previousResult = (page: Page) => page.locator('[data-previous-result]')

/**
 * Activates the focused Update again after the owner armed an actual miss
 * against a failing source. The real API's safe temporary answer keeps the
 * previous result: its notice, unchanged consultation time, duration and day
 * remain, Update keeps focus and Retry is offered.
 */
export async function refreshFails(page: Page, copy: SmokeCopy, hours: number, day: string): Promise<void> {
  const update = page.getByRole('button', { name: copy.refresh, exact: true })
  await expect(update).toBeFocused()
  const consulted = page.locator('[data-consultation-context]').getByText(copy.consulted, { exact: false })
  const consultedBefore = await consulted.innerText()
  await answers(page, evaluationPath, () => page.keyboard.press('Enter'))
  await expect(status(page)).toHaveText(copy.temporaryFailure)
  await expect(previousResult(page)).toHaveText(copy.previousResult)
  await expect(consulted).toHaveText(consultedBefore)
  await expect(field(page, copy.duration)).toHaveValue(String(hours))
  await expect(page.getByRole('group', { name: copy.day }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', day)
  await expect(update).toBeFocused()
  await expect(page.getByRole('button', { name: copy.retry, exact: true })).toBeVisible()
}

/**
 * Moves from Update back to the Retry control just before it and activates
 * it: a fresh result replaces the previous one for the same day, and Retry
 * keeps focus.
 */
export async function retryRefill(page: Page, copy: SmokeCopy, hours: number, day: string): Promise<void> {
  const retry = page.getByRole('button', { name: copy.retry, exact: true })
  await page.keyboard.press('Shift+Tab')
  await expect(retry).toBeFocused()
  await settles(page, copy, hours, () => page.keyboard.press('Enter'))
  await expect(previousResult(page)).toHaveCount(0)
  await expect(page.getByRole('group', { name: copy.day }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', day)
  await expect(retry).toBeFocused()
}

/** The selected day's rows equal the manifest's windows: instants, order and category. */
export async function expectWindows(page: Page, copy: SmokeCopy, expected: { start: string, end: string, category: SmokeCategory }[]): Promise<void> {
  const update = page.getByRole('button', { name: copy.refresh, exact: true })
  const fromUpdate = await update.evaluate(element => element === document.activeElement)
  const groups = page.locator('[data-candidate-master-detail] ol [data-night-group-toggle]')
  for (const toggle of await groups.all()) {
    if (await toggle.getAttribute('aria-expanded') === 'false') await toggle.press('Enter')
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  }
  // Expanding a night moves focus to its toggle. Return by keyboard for the next update.
  if (fromUpdate) await focusByKeyboard(page, update)
  const shown = await rows(page).evaluateAll((items) => items.map((item) => {
    const [start, end] = [...item.querySelectorAll('time')]
    return { start: start?.getAttribute('datetime'), end: end?.getAttribute('datetime'), summary: item.querySelector('.category-mark')?.textContent?.trim() ?? '' }
  }))
  expect(shown.map(({ start, end }) => ({ start, end }))).toEqual(expected.map(({ start, end }) => ({ start, end })))
  expected.forEach((window, index) => {
    // Compact rows name the category without the explanation after its colon.
    expect(shown[index]!.summary, `${window.start} category`).toBe(copy.categories[window.category].split(':')[0])
  })
}

function decimals(text: string): SmokeCoordinate {
  const [latitude, longitude] = [...text.matchAll(/-?\d+(?:\.\d+)?/g)].map((match) => Number(match[0]))
  return { latitude: latitude!, longitude: longitude! }
}

function expectNear(actual: SmokeCoordinate, expected: SmokeCoordinate, what: string): void {
  expect(Math.abs(actual.latitude - expected.latitude), `${what} latitude`).toBeLessThanOrEqual(COORDINATE_TOLERANCE)
  expect(Math.abs(actual.longitude - expected.longitude), `${what} longitude`).toBeLessThanOrEqual(COORDINATE_TOLERANCE)
}

/**
 * The visible run, policy and point provenance equal the manifest: selected,
 * normalized and each variable's effective coordinate, each exactly once.
 */
export async function expectProvenance(page: Page, copy: SmokeCopy, manifest: LocationSmokeManifest, journey: SmokeJourney): Promise<void> {
  const context = page.locator('[data-consultation-context]')
  const disclosure = context.locator('details').filter({ has: page.locator('[data-provenance]') })
  if (await disclosure.getAttribute('open') === null) await disclosure.locator(':scope > summary').press('Enter')
  const run = context.getByText(copy.run, { exact: false })
  await expect(run).toBeVisible()
  const instant = new Date(manifest.provenance.modelRun)
  const date = new Intl.DateTimeFormat(journey.locale, { timeZone: 'Europe/Madrid', day: 'numeric', month: 'numeric', year: 'numeric' }).format(instant)
  const clock = new Intl.DateTimeFormat('en-GB', { timeZone: 'Europe/Madrid', hourCycle: 'h23', hour: '2-digit', minute: '2-digit', timeZoneName: 'longOffset' }).formatToParts(instant)
  const part = (type: Intl.DateTimeFormatPartTypes) => clock.find((value) => value.type === type)!.value
  await expect(run).toContainText(`${date}, ${part('hour')}:${part('minute')} (${part('timeZoneName').replace('GMT', 'UTC')})`)
  await expect(page.locator('[data-methodology-identity]')).toContainText(manifest.provenance.policy)
  const selected = await page.locator('[data-provenance-selected]').innerText()
  expect(selected.startsWith(copy.selected)).toBe(true)
  expectNear(decimals(selected), journey.point.selected, 'selected point')
  const queried = await page.locator('[data-provenance-queried]').innerText()
  expect(queried.startsWith(copy.queried)).toBe(true)
  expectNear(decimals(queried), journey.point.centre, 'queried point')
  const effective = await page.locator('[data-provenance-effective]').evaluateAll((pairs) => pairs.map((pair) => (
    [pair.querySelector('dt')?.textContent?.trim() ?? '', pair.querySelector('dd')?.textContent?.trim() ?? '']
  )))
  const variables: Record<string, string> = copy.variables
  const shown = effective.map(([label = '', rest = '']) => ({ variable: variables[label], coordinate: decimals(rest) }))
  expect(shown.map((entry) => entry.variable).sort()).toEqual(journey.point.effective.map((entry) => entry.variable).sort())
  for (const expected of journey.point.effective) {
    expectNear(shown.find((entry) => entry.variable === expected.variable)!.coordinate, expected.coordinate, expected.variable)
  }
}

/** Where a journey's single expected temporary-failure exchange occurs, if anywhere. */
export type SmokeEvaluationOptions = { temporaryFailureAt?: number }

/**
 * Every evaluation exchange was a 200 answer for the journey's point at the
 * expected durations, consulted within its own request's bounds: the safe
 * temporary failure at `temporaryFailureAt`, a ready evaluation elsewhere.
 */
export function expectEvaluations(observation: SmokeObservation, manifest: LocationSmokeManifest, journey: SmokeJourney, durations: number[], options: SmokeEvaluationOptions = {}): void {
  const point = journey.point.selected
  expect(observation.evaluations.map((exchange) => exchange.body)).toEqual(
    durations.map((durationHours) => ({ latitude: point.latitude, longitude: point.longitude, durationHours })))
  observation.evaluations.forEach(({ status, answer, body, sent, received }, index) => {
    expect(status).toBe(200)
    const response = answer as LocationEvaluationResponse
    expectNear(response.selected, point, 'API selected point')
    expect(response.durationHours).toBe((body as { durationHours: number }).durationHours)
    const consulted = Date.parse(response.consultedAt)
    expect(consulted).toBeGreaterThanOrEqual(Math.floor(sent / 1000) * 1000)
    expect(consulted).toBeLessThanOrEqual(received)
    if (index === options.temporaryFailureAt) {
      expect(response.evaluation).toEqual({ status: 'temporary_failure' })
      return
    }
    expectReady(response, manifest, journey)
  })
}

/** A ready evaluation with the manifest's point anchors, run, model, grid and policy. */
function expectReady(response: LocationEvaluationResponse, manifest: LocationSmokeManifest, journey: SmokeJourney): void {
  const evaluation = response.evaluation
  if (evaluation.status !== 'ready') throw new Error(`Expected a ready evaluation, got ${evaluation.status}.`)
  expectNear(evaluation.point.forecastCoordinate, journey.point.centre, 'API queried point')
  const effective = evaluation.point.effectivePoints
  expect(effective.map((entry) => entry.variable).sort()).toEqual(journey.point.effective.map((entry) => entry.variable).sort())
  for (const expected of journey.point.effective) {
    expectNear(effective.find((entry) => entry.variable === expected.variable)!.coordinate, expected.coordinate, `API ${expected.variable}`)
  }
  expect(evaluation.policyVersion).toBe(manifest.provenance.policy)
  expect(evaluation.forecast).toMatchObject({ model: manifest.provenance.model, grid: manifest.provenance.grid, referenceTime: manifest.provenance.modelRun })
}
