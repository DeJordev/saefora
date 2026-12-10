import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

import RouteDetail from '../app/routeexperience/RouteDetail.vue'
import { messages } from '../app/i18n/messages'
import { getRouteEvaluation } from '../generated'
import type { RouteDetail as PublicRoute } from '../generated/types.gen'
import { deferredLibrary, render, type FakeMap, type FakeMapLibrary } from './support/fake-map-library'

const library = vi.hoisted(() => ({ current: undefined as FakeMapLibrary | undefined }))

vi.mock('../generated', () => ({
  getRouteEvaluation: vi.fn(),
}))

vi.mock('../app/cartography/map-library', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../app/cartography/map-library')>()),
  loadMapLibrary: () => library.current!.load(),
}))

const mockedGetRouteEvaluation = vi.mocked(getRouteEvaluation)

type EvaluationResult = Awaited<ReturnType<typeof getRouteEvaluation>>

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const OTHER_ID = '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22'
const TOKEN = 'A'.repeat(42) + '_'
const NEW_TOKEN = 'C'.repeat(42) + '-'
const STYLE_URL = 'https://tiles.example/style.json'
const TEXT = messages.gl.routeMap

function route(overrides: Partial<PublicRoute> = {}): PublicRoute {
  return {
    id: ROUTE_ID,
    name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
    shortDescription: { gl: 'Camiño entre carballos.', es: 'Camino entre robles.' },
    distanceMeters: 12345,
    ascentMeters: 846,
    intendedDurationMinutes: 220,
    rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'CC BY 4.0' },
    accessReviewedOn: '2026-09-05',
    evaluationPoints: [{ order: 1, latitude: 42.69, longitude: -8.21 }],
    track: { type: 'LineString', coordinates: [[-8.21, 42.69], [-8.2, 42.7]] },
    ...overrides,
  }
}

const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', runAgeSeconds: 3600, warnings: [] }
const FAVORABLE = { category: 'favorable', worstKnown: 'favorable', absences: [] }
const CANDIDATE = {
  start: '2026-10-04T08:00:00Z',
  end: '2026-10-04T12:00:00Z',
  category: 'favorable',
  indicators: (['precipitation', 'wind', 'temperature', 'daylight'] as const).map((indicator) => ({ indicator, ...FAVORABLE })),
  snowAbsences: [],
  snowReadings: [],
  warnings: [],
}
const READY = { status: 'ready', policyVersion: 'hiking-2026-09', forecast: RUN, points: [], candidates: [CANDIDATE] }

function response(overrides: Record<string, unknown> = {}) {
  return {
    route: route(),
    publicationToken: TOKEN,
    consultedAt: '2026-10-04T07:12:00Z',
    evaluationDurationHours: 4,
    evaluation: READY,
    ...overrides,
  }
}

function success(body: unknown): EvaluationResult {
  return { data: body, error: undefined, response: new Response(null, { status: 200 }) } as EvaluationResult
}

function failure(status: number): EvaluationResult {
  return {
    data: undefined,
    error: { code: 'error', message: 'internal detail' },
    response: new Response(null, { status }),
  } as unknown as EvaluationResult
}

// Each consultation returns a promise the test settles explicitly.
function deferredRequests() {
  const settlements: Array<(result: EvaluationResult) => void> = []
  mockedGetRouteEvaluation.mockImplementation(() => new Promise<EvaluationResult>((resolve) => {
    settlements.push(resolve)
  }) as ReturnType<typeof getRouteEvaluation>)
  return settlements
}

const STATIC = { route: route(), publicationToken: TOKEN }

let wrapper: VueWrapper | undefined

function mountDetail(props: { routeId?: string; mapStyleUrl?: string } = {}) {
  wrapper = mount(RouteDetail, {
    props: { locale: 'gl', routeId: ROUTE_ID, initial: STATIC, mapStyleUrl: STYLE_URL, ...props },
    attachTo: document.body,
  })
  return wrapper
}

function mapBlock(detail: VueWrapper) {
  return detail.find('section[data-route-map]')
}

function mapControl(detail: VueWrapper) {
  return mapBlock(detail).get<HTMLButtonElement>('button[data-map-control]')
}

function mapStatus(detail: VueWrapper) {
  return mapBlock(detail).get('[role="status"]').text()
}

function refreshControl(detail: VueWrapper) {
  return detail.get('section[aria-labelledby="route-forecast-context-title"] button')
}

// Opens a detail whose first consultation settled, with its map drawn.
async function withReadyMap(first: EvaluationResult = success(response())) {
  const settlements = deferredRequests()
  const detail = mountDetail()
  settlements[0]!(first)
  await flushPromises()
  await library.current!.resolve()
  const map = library.current!.maps[0]!
  render(map)
  await nextTick()
  return { detail, settlements, map }
}

function focusMapDescendant(detail: VueWrapper, map: FakeMap) {
  const zoom = document.createElement('button')
  mapBlock(detail).get('[data-map-canvas]').element.append(zoom)
  zoom.focus()
  map.remove = () => {
    map.removals += 1
    zoom.remove()
  }
}

beforeEach(() => {
  mockedGetRouteEvaluation.mockReset()
  library.current = deferredLibrary()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})

describe('RouteDetail map placement', () => {
  it('pairs the facts with the map in one overview before the windows and loads the map once', async () => {
    const settlements = deferredRequests()
    const detail = mountDetail()
    settlements[0]!(success(response()))
    await flushPromises()
    const overview = detail.get('[data-route-overview]')
    const [facts, map] = [...overview.element.children]
    expect(facts!.textContent).toContain(messages.gl.detail.accessNote)
    expect(map).toBe(mapBlock(detail).element)
    const article = [...detail.get('article').element.children]
    const summary = detail.get('section[aria-labelledby="route-evaluation-title"]').element
    expect(article.indexOf(summary)).toBeGreaterThan(article.indexOf(overview.element))
    expect(overview.classes()).toContain('lg:grid-cols-12')
    expect(mapBlock(detail).find('[data-map-control]').exists()).toBe(false)
    expect(library.current!.load).toHaveBeenCalledTimes(1)
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
  })

  it('shows no map without a configured style', async () => {
    const settlements = deferredRequests()
    const detail = mountDetail({ mapStyleUrl: undefined })
    settlements[0]!(success(response()))
    await flushPromises()
    expect(mapBlock(detail).exists()).toBe(false)
    expect(detail.get('[data-route-overview]').classes()).not.toContain('lg:grid-cols-12')
  })

  it('draws the shown publication track from the configured style', async () => {
    const { map } = await withReadyMap()
    expect(map.options.style).toBe(STYLE_URL)
    const source = map.sources[0]!.source as { data: { geometry: { coordinates: unknown } } }
    expect(source.data.geometry.coordinates).toEqual(route().track.coordinates)
  })

  it('never consults the route again when the map fails', async () => {
    const { detail, map } = await withReadyMap()
    map.emit('error', {})
    await flushPromises()
    expect(mapStatus(detail)).toBe(TEXT.failed)
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    expect(detail.text()).toContain('Fervenza do Toxa')
  })
})

describe('RouteDetail map across consultations', () => {
  it('keeps the map through a pending and a failed refresh', async () => {
    const { detail, settlements, map } = await withReadyMap()
    await refreshControl(detail).trigger('click')
    await flushPromises()
    expect(map.removals).toBe(0)
    settlements[1]!(failure(503))
    await flushPromises()
    expect(map.removals).toBe(0)
    expect(mapStatus(detail)).toBe(TEXT.ready)
  })

  it('keeps the map and its viewport after an accepted refresh of the same publication', async () => {
    const { detail, settlements, map } = await withReadyMap()
    await refreshControl(detail).trigger('click')
    settlements[1]!(success(response({ consultedAt: '2026-10-04T08:30:00Z' })))
    await flushPromises()
    expect(map.removals).toBe(0)
    expect(map.fits).toHaveLength(1)
    expect(mapStatus(detail)).toBe(TEXT.ready)
  })

  it('replaces the map when an accepted refresh carries another publication', async () => {
    const { detail, settlements, map } = await withReadyMap()
    await refreshControl(detail).trigger('click')
    settlements[1]!(success(response({ publicationToken: NEW_TOKEN })))
    await flushPromises()
    expect(map.removals).toBe(1)
    expect(library.current!.load).toHaveBeenCalledTimes(2)
    expect(mapStatus(detail)).toBe(TEXT.loading)
  })

  it('replaces a map opened on the static publication when the live one differs', async () => {
    const settlements = deferredRequests()
    mountDetail()
    await flushPromises()
    await library.current!.resolve()
    const map = library.current!.maps[0]!
    render(map)
    await nextTick()
    settlements[0]!(success(response({ publicationToken: NEW_TOKEN })))
    await flushPromises()
    expect(map.removals).toBe(1)
    expect(library.current!.load).toHaveBeenCalledTimes(2)
  })

  it('removes the map on route change', async () => {
    const { detail, map } = await withReadyMap()
    deferredRequests()
    await detail.setProps({ routeId: OTHER_ID })
    await flushPromises()
    expect(map.removals).toBe(1)
  })

  it('removes the map on unmount', async () => {
    const { detail, map } = await withReadyMap()
    detail.unmount()
    wrapper = undefined
    expect(map.removals).toBe(1)
  })
})

describe('RouteDetail map focus on withdrawal', () => {
  it('moves focus from a removed map descendant to the unavailable status', async () => {
    const { detail, settlements, map } = await withReadyMap()
    await refreshControl(detail).trigger('click')
    focusMapDescendant(detail, map)
    settlements[1]!(failure(404))
    await flushPromises()
    expect(map.removals).toBe(1)
    expect(mapBlock(detail).exists()).toBe(false)
    expect(document.activeElement).toBe(detail.get('article > [role="status"]').element)
  })

  it('moves focus from the map retry control to the unavailable status', async () => {
    const { detail, settlements, map } = await withReadyMap()
    map.emit('error', {})
    await flushPromises()
    await refreshControl(detail).trigger('click')
    mapControl(detail).element.focus()
    settlements[1]!(failure(404))
    await flushPromises()
    expect(document.activeElement).toBe(detail.get('article > [role="status"]').element)
  })

  it('leaves focus on another control when the route is withdrawn', async () => {
    const { detail, settlements } = await withReadyMap()
    await refreshControl(detail).trigger('click')
    const catalogue = detail.findAll('a').at(-1)!.element as HTMLAnchorElement
    catalogue.focus()
    settlements[1]!(failure(404))
    await flushPromises()
    expect(document.activeElement).toBe(catalogue)
  })
})
