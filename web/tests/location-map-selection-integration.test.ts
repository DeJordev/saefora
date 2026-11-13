import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type {
  Coordinate, GeographicNameCandidate, LocationEvaluationOutcome, ResolvedGeographicName,
} from '../generated/types.gen'
import type { Locale } from '../app/i18n/messages'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import {
  LOCATION_MAP_POINT_ZOOM,
  LOCATION_MAP_SELECTION_DELAY_MS,
  type LocationMapLibraryPort,
  type LocationMapOptions,
} from '../app/locationexperience/location-map'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { mapMessages } from '../app/locationexperience/map-messages'
import { requestGeographicNameResolution, type NameResolutionOutcome } from '../app/locationexperience/name-resolution-request'
import { requestGeographicNameSearch, type NameSearchOutcome } from '../app/locationexperience/name-search-request'

// The composed consultation prepares points on a local stand-in for the map
// library; requests settle only when a test says so, never over a network.
vi.mock('../app/cartography/map-library', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/cartography/map-library')>(),
  loadMapLibrary: () => library.load(),
}))
vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))
vi.mock('../app/locationexperience/name-search-request', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/locationexperience/name-search-request')>(),
  requestGeographicNameSearch: vi.fn(),
}))
vi.mock('../app/locationexperience/name-resolution-request', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/locationexperience/name-resolution-request')>(),
  requestGeographicNameResolution: vi.fn(),
}))

const STYLE_URL = 'https://cartography.example/configured-style.json'
const A: Coordinate = { latitude: 42.8806, longitude: -8.5457 }
const B: Coordinate = { latitude: 43.1, longitude: -8.2 }
const NAMED_POINT: Coordinate = { latitude: 42.8923, longitude: -9.1372 }
const PINDO: GeographicNameCandidate = {
  source: 'ngbe', id: '000123', name: 'Monte Pindo', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.1, longitude: -9.1 },
}

type View = { center: [number, number], zoom: number }
type Role = 'confirmed' | 'draft'

class FakeMap {
  readonly listeners = new Map<string, Set<(event?: unknown) => void>>()
  readonly jumps: View[] = []
  constructor(readonly options: LocationMapOptions) {}
  on(type: string, listener: (event?: unknown) => void) {
    this.listeners.set(type, (this.listeners.get(type) ?? new Set()).add(listener))
  }
  off(type: string, listener: (event?: unknown) => void) {
    this.listeners.get(type)?.delete(listener)
  }
  emit(type: string, event?: unknown) {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event)
    }
  }
  jumpTo(view: View) {
    this.jumps.push(view)
  }
  getSource() {
    return undefined
  }
  remove() {}
}

class FakeMarker {
  position: [number, number] | undefined
  shown = false
  constructor(readonly element: HTMLElement) {}
  setLngLat(position: [number, number]) {
    this.position = position
    return this
  }
  addTo() {
    this.shown = true
    return this
  }
  remove() {
    this.shown = false
  }
}

function libraryHarness() {
  const maps: FakeMap[] = []
  const markers: FakeMarker[] = []
  const port: LocationMapLibraryPort = {
    createMap(options) {
      const map = new FakeMap(options)
      maps.push(map)
      return map
    },
    createMarker({ element }) {
      const marker = new FakeMarker(element)
      markers.push(marker)
      return marker
    },
  }
  return { maps, markers, load: vi.fn(async () => port) }
}

let library = libraryHarness()
let wrapper: VueWrapper | undefined
let weather: Array<{ coordinate: Coordinate, settle: (outcome: LocationRequestOutcome) => void }>
let searches: Array<{ settle: (outcome: NameSearchOutcome) => void }>
let resolutions: Array<{ settle: (outcome: NameResolutionOutcome) => void }>

beforeEach(() => {
  // Only timers are faked: the selection delay elapses when a test advances it.
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  weather = []
  searches = []
  resolutions = []
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate) => new Promise((settle) => {
    weather.push({ coordinate, settle })
  }))
  vi.mocked(requestGeographicNameSearch).mockImplementation(() => new Promise((settle) => {
    searches.push({ settle })
  }))
  vi.mocked(requestGeographicNameResolution).mockImplementation(() => new Promise((settle) => {
    resolutions.push({ settle })
  }))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  library = libraryHarness()
  vi.useRealTimers()
  vi.clearAllMocks()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

function evaluated(selected: Coordinate, forecastCoordinate: Coordinate = selected): LocationRequestOutcome {
  const evaluation: LocationEvaluationOutcome = {
    status: 'ready', policyVersion: 'hiking-2026-10',
    forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] },
    point: { forecastCoordinate, effectivePoints: [] },
    candidates: [],
  }
  return { kind: 'evaluated', response: { selected, durationHours: 2, consultedAt: '2026-10-21T09:00:00Z', evaluation } }
}

async function open(locale: Locale = 'gl') {
  history.replaceState(null, '', locale === 'gl' ? '/localizacions/' : '/es/localizaciones/')
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: { locale, styleUrl: STYLE_URL } })
  await flushPromises()
  return wrapper
}

const control = (view: VueWrapper) => view.get<HTMLButtonElement>('button[data-map-control]')
const mapStatus = (view: VueWrapper) => view.get('[data-location-map] [role="status"]').text()
const currentMap = () => library.maps.at(-1)!
const field = (view: VueWrapper, axis: 'latitude' | 'longitude') => (view.get(`#location-${axis}`).element as HTMLInputElement).value
const fields = (view: VueWrapper) => [field(view, 'latitude'), field(view, 'longitude')]
const position = (point: Coordinate): [number, number] => [point.longitude, point.latitude]
const shown = (role: Role) => library.markers
  .filter((marker) => marker.shown && marker.element.dataset.markerRole === role)
  .map((marker) => marker.position)
const pointView = (point: Coordinate): View => ({ center: [point.longitude, point.latitude], zoom: LOCATION_MAP_POINT_ZOOM })

async function activateReady(view: VueWrapper) {
  control(view).element.focus()
  await control(view).trigger('click')
  await flushPromises()
  currentMap().emit('style.load')
  currentMap().emit('render')
  await flushPromises()
}

async function prepareOnMap(point: Coordinate, map = currentMap()) {
  map.emit('click', { lngLat: { lng: point.longitude, lat: point.latitude } })
  vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
  await flushPromises()
}

async function type(view: VueWrapper, latitude: string, longitude: string) {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await flushPromises()
}

async function confirm(view: VueWrapper, latitude?: string, longitude?: string) {
  if (latitude !== undefined && longitude !== undefined) {
    await type(view, latitude, longitude)
  }
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

async function chooseName(view: VueWrapper) {
  await view.get('[data-search-form] input').setValue('Monte Pindo')
  await view.get('[data-search-form]').trigger('submit')
  searches.at(-1)!.settle({ kind: 'found', response: { results: [PINDO], mayBeIncomplete: false } })
  await flushPromises()
  await view.get('[data-search-results] input[type="radio"]').setValue(true)
  await flushPromises()
}

async function settleResolution() {
  resolutions.at(-1)!.settle({ kind: 'resolved', name: { ...PINDO, coordinate: NAMED_POINT } as ResolvedGeographicName })
  await flushPromises()
}

async function back() {
  const events = ['popstate', 'hashchange'].map((type) => new Promise<void>((resolve) => {
    addEventListener(type, () => resolve(), { once: true })
  }))
  history.back()
  await Promise.all(events)
  await flushPromises()
}

describe('preparing a point on the composed map', () => {
  it.each(['gl', 'es'] as const)('keeps weather at A while B is prepared, edited and confirmed (%s)', async (locale) => {
    const view = await open(locale)
    await confirm(view, '42,8806', '-8,5457')
    weather.at(-1)!.settle(evaluated(A))
    await flushPromises()
    await activateReady(view)
    const pushState = vi.spyOn(history, 'pushState')
    const replaceState = vi.spyOn(history, 'replaceState')
    const result = view.get('[data-confirmed-point]').text()
    const jumps = currentMap().jumps.length

    await prepareOnMap(B)

    expect(fields(view)).toEqual(['43.1', '-8.2'])
    expect(shown('confirmed')).toEqual([position(A)])
    expect(shown('draft')).toEqual([position(B)])
    expect(mapStatus(view)).toBe(mapMessages[locale].prepared)
    expect(view.get('[data-confirmed-point]').text()).toBe(result)
    expect(document.activeElement).toBe(control(view).element)

    await type(view, '43,2', '-8,2')

    expect(shown('draft')).toEqual([position({ latitude: 43.2, longitude: -8.2 })])
    expect(currentMap().jumps).toHaveLength(jumps)
    expect(weather).toHaveLength(1)
    expect(pushState).not.toHaveBeenCalled()
    expect(replaceState).not.toHaveBeenCalled()

    await confirm(view)

    expect(weather.map((request) => request.coordinate)).toEqual([A, { latitude: 43.2, longitude: -8.2 }])
    expect(pushState).toHaveBeenCalledTimes(1)
    expect(shown('confirmed')).toEqual([position({ latitude: 43.2, longitude: -8.2 })])
    expect(shown('draft')).toEqual([])
    expect(currentMap().jumps.at(-1)).toEqual(pointView({ latitude: 43.2, longitude: -8.2 }))
  })

  it('shows only the draft before any confirmation and never activates the map', async () => {
    const view = await open()
    await type(view, '43,1', '-8,2')
    expect(library.load).not.toHaveBeenCalled()

    await activateReady(view)

    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([position(B)])
  })

  it('removes only the draft marker for incomplete or malformed fields, reporting no errors', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await activateReady(view)
    await prepareOnMap(B)
    expect(shown('draft')).toEqual([position(B)])

    await type(view, '43,', '-8,2')
    expect(shown('draft')).toEqual([])
    await type(view, 'norte', '-8,2')
    expect(shown('draft')).toEqual([])
    expect(shown('confirmed')).toEqual([position(A)])
    expect(view.find('[aria-invalid="true"]').exists()).toBe(false)

    await type(view, '42.8806', '-8.5457')
    expect(shown('draft')).toEqual([])
    expect(shown('confirmed')).toEqual([position(A)])
  })

  it('withdraws a pending name so its late resolution cannot replace the map choice', async () => {
    const view = await open()
    await activateReady(view)
    await chooseName(view)

    await prepareOnMap(B)
    await settleResolution()

    expect(fields(view)).toEqual(['43.1', '-8.2'])
    expect(view.find('[data-resolution-review]').exists()).toBe(false)
    expect(shown('draft')).toEqual([position(B)])
    await confirm(view)
    expect(weather.map((request) => request.coordinate)).toEqual([B])
  })

  it('shows a resolved name as the draft and withdraws it when the same point is chosen', async () => {
    const view = await open()
    await activateReady(view)
    await chooseName(view)
    await settleResolution()
    expect(view.find('[data-resolution-review]').exists()).toBe(true)
    expect(shown('draft')).toEqual([position(NAMED_POINT)])

    await prepareOnMap(NAMED_POINT)

    expect(view.find('[data-resolution-review]').exists()).toBe(false)
    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
    expect(shown('draft')).toEqual([position(NAMED_POINT)])
    expect(weather).toEqual([])
  })

  it('marks the selected point, not the forecast coordinate, once a prepared point is evaluated', async () => {
    const view = await open()
    await activateReady(view)
    await prepareOnMap(B)
    await confirm(view)

    weather.at(-1)!.settle(evaluated(B, { latitude: 43.104, longitude: -8.196 }))
    await flushPromises()

    expect(shown('confirmed')).toEqual([position(B)])
    expect(shown('draft')).toEqual([])
  })

  it('keeps a refused prepared point editable and retries the same geographic validation', async () => {
    const view = await open()
    await activateReady(view)
    const outside: Coordinate = { latitude: 40.4, longitude: -3.7 }
    await prepareOnMap(outside)
    expect(shown('draft')).toEqual([position(outside)])
    expect(weather).toEqual([])

    await confirm(view)
    weather.at(-1)!.settle({ kind: 'refused', code: 'outside_galicia' })
    await flushPromises()

    expect(fields(view)).toEqual(['40.4', '-3.7'])
    expect(shown('confirmed')).toEqual([position(outside)])
    expect(shown('draft')).toEqual([])

    await prepareOnMap(B)
    await confirm(view)
    expect(weather.map((request) => request.coordinate)).toEqual([outside, B])
  })

  it('replaces a prepared point through history and clears it for an entry without one', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await confirm(view, '43,1', '-8,2')
    await activateReady(view)
    await prepareOnMap({ latitude: 42.5, longitude: -8 })
    expect(shown('draft')).toEqual([position({ latitude: 42.5, longitude: -8 })])

    await back()
    expect(fields(view)).toEqual(['42.8806', '-8.5457'])
    expect(shown('draft')).toEqual([])
    expect(shown('confirmed')).toEqual([position(A)])

    await prepareOnMap(B)
    expect(shown('draft')).toEqual([position(B)])
    await back()
    expect(fields(view)).toEqual(['', ''])
    expect(shown('draft')).toEqual([])
    expect(shown('confirmed')).toEqual([])
  })

  it('keeps fields, name state and confirmation after the map fails', async () => {
    const view = await open()
    await activateReady(view)
    const failed = currentMap()
    await prepareOnMap(B)

    failed.emit('error', { error: new Error('tile failed') })
    await flushPromises()
    await prepareOnMap(A, failed)

    expect(mapStatus(view)).toBe(mapMessages.gl.failed)
    expect(fields(view)).toEqual(['43.1', '-8.2'])
    await confirm(view)
    expect(weather.map((request) => request.coordinate)).toEqual([B])
  })
})
