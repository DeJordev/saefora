import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type {
  Coordinate, GeographicNameCandidate, LocationEvaluationOutcome, ResolvedGeographicName,
} from '../generated/types.gen'
import { GALICIA_VIEW } from '../app/cartography/map-library'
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

// Point preparation across map lifecycle transitions in the composed
// consultation. Library imports, weather, search and resolution settle only
// when a test says so; only timers are faked, so the selection delay and the
// readiness timeout elapse on demand and never over a network.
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

const STYLE_URL = 'https://cartography.example/selection-transitions-style.json'
const A: Coordinate = { latitude: 42.8806, longitude: -8.5457 }
const B: Coordinate = { latitude: 43.1, longitude: -8.2 }
const C: Coordinate = { latitude: 42.5, longitude: -8 }
const NAMED_POINT: Coordinate = { latitude: 42.8923, longitude: -9.1372 }
const PINDO: GeographicNameCandidate = {
  source: 'ngbe', id: '000123', name: 'Monte Pindo', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.1, longitude: -9.1 },
}

type View = { center: [number, number], zoom: number }
type Listener = (event?: unknown) => void
type Role = 'confirmed' | 'draft'

class FakeMap {
  readonly listeners = new Map<string, Set<Listener>>()
  readonly jumps: View[] = []
  removed = false
  constructor(readonly options: LocationMapOptions) {}
  on(type: string, listener: Listener) {
    this.listeners.set(type, (this.listeners.get(type) ?? new Set()).add(listener))
  }
  off(type: string, listener: Listener) {
    this.listeners.get(type)?.delete(listener)
  }
  emit(type: string, event?: unknown) {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event)
    }
  }
  subscriptions() {
    return [...this.listeners.values()].reduce((count, listeners) => count + listeners.size, 0)
  }
  jumpTo(view: View) {
    this.jumps.push(view)
  }
  getSource() {
    return undefined
  }
  remove() {
    this.removed = true
  }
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

/** A library whose imports stay pending until `settle` releases the oldest one. */
function libraryHarness() {
  const maps: FakeMap[] = []
  const markers: FakeMarker[] = []
  const imports: Array<() => void> = []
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
  const load = vi.fn(() => new Promise<LocationMapLibraryPort>((resolve) => imports.push(() => resolve(port))))
  return { maps, markers, load, settle: async () => {
    imports.shift()!()
    await flushPromises()
  } }
}

let library = libraryHarness()
let wrapper: VueWrapper | undefined
let weather: Array<{ coordinate: Coordinate, settle: (outcome: LocationRequestOutcome) => void }>
let searches: Array<{ settle: (outcome: NameSearchOutcome) => void }>
let resolutions: Array<{ settle: (outcome: NameResolutionOutcome) => void }>

beforeEach(() => {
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

function evaluated(selected: Coordinate): LocationRequestOutcome {
  const evaluation: LocationEvaluationOutcome = {
    status: 'ready', policyVersion: 'hiking-2026-10',
    forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] },
    point: { forecastCoordinate: selected, effectivePoints: [] },
    candidates: [],
  }
  return { kind: 'evaluated', response: { selected, durationHours: 2, consultedAt: '2026-10-21T09:00:00Z', evaluation } }
}

async function open() {
  history.replaceState(null, '', '/localizacions/')
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: { locale: 'gl', styleUrl: STYLE_URL } })
  await flushPromises()
  return wrapper
}

const control = (view: VueWrapper) => view.get<HTMLButtonElement>('button[data-map-control]')
const mapStatus = (view: VueWrapper) => view.get('[data-location-map] [role="status"]').text()
const field = (view: VueWrapper, axis: 'latitude' | 'longitude') => (view.get(`#location-${axis}`).element as HTMLInputElement).value
const fields = (view: VueWrapper) => [field(view, 'latitude'), field(view, 'longitude')]
const position = (point: Coordinate): [number, number] => [point.longitude, point.latitude]
const startView = (map: FakeMap): View => ({ center: map.options.center, zoom: map.options.zoom })
const pointView = (point: Coordinate): View => ({ center: position(point), zoom: LOCATION_MAP_POINT_ZOOM })
const shown = (role: Role) => library.markers
  .filter((marker) => marker.shown && marker.element.dataset.markerRole === role)
  .map((marker) => marker.position)
const lngLat = (point: Coordinate) => ({ lngLat: { lng: point.longitude, lat: point.latitude } })

/** The map loads on mount; after a failure, this retries it from its control. */
async function ensureSession(view: VueWrapper) {
  if (view.find('button[data-map-control]').exists()) {
    control(view).element.focus()
    await control(view).trigger('click')
  }
  await flushPromises()
}

async function render(map: FakeMap) {
  map.emit('style.load')
  map.emit('render')
  await flushPromises()
}

async function ensureReady(view: VueWrapper) {
  await ensureSession(view)
  await library.settle()
  await render(library.maps.at(-1)!)
}

async function prepareOnMap(map: FakeMap, point: Coordinate) {
  map.emit('click', lngLat(point))
  vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
  await flushPromises()
}

async function type(view: VueWrapper, latitude: string, longitude: string) {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await flushPromises()
}

async function confirm(view: VueWrapper, latitude: string, longitude: string) {
  await type(view, latitude, longitude)
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

async function answerLatest() {
  const request = weather.at(-1)!
  request.settle(evaluated(request.coordinate))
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

describe('preparation while the map imports and styles', () => {
  it('marks the latest draft typed during the import, starting at the confirmed point', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await ensureSession(view)
    await type(view, '42,7', '-8,3')
    await type(view, '43,1', '-8,2')

    await library.settle()

    const map = library.maps[0]!
    expect(startView(map)).toEqual(pointView(A))
    expect(shown('confirmed')).toEqual([position(A)])
    expect(shown('draft')).toEqual([position(B)])
    expect(map.jumps).toEqual([])
  })

  it('shows a name resolved during the import as the draft over Galicia', async () => {
    const view = await open()
    await chooseName(view)
    await ensureSession(view)
    await settleResolution()

    await library.settle()

    expect(startView(library.maps[0]!)).toEqual(GALICIA_VIEW)
    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([position(NAMED_POINT)])
  })

  it('prepares nothing from clicks before the styled map first renders', async () => {
    const view = await open()
    await ensureSession(view)
    await library.settle()
    const map = library.maps[0]!

    await prepareOnMap(map, B)
    map.emit('style.load')
    await prepareOnMap(map, B)

    expect(fields(view)).toEqual(['', ''])
    expect(shown('draft')).toEqual([])

    map.emit('render')
    await flushPromises()
    await prepareOnMap(map, B)
    expect(fields(view)).toEqual(['43.1', '-8.2'])
  })
})

describe('preparation beside other consultation transitions', () => {
  it.each([B, A])('withdraws the preparation instruction after confirming $latitude, $longitude', async (point) => {
    const view = await open()
    await confirm(view, '42.8806', '-8.5457')
    await ensureReady(view)
    await prepareOnMap(library.maps[0]!, point)
    expect(mapStatus(view)).toBe(mapMessages.gl.prepared)

    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(mapStatus(view)).toBe(mapMessages.gl.ready)
    expect(shown('confirmed')).toEqual([position(point)])
    expect(shown('draft')).toEqual([])
    expect(weather.map((request) => request.coordinate)).toEqual([A, point])
  })

  it('withdraws the preparation instruction when history resets the consultation', async () => {
    const view = await open()
    await confirm(view, '42.8806', '-8.5457')
    await ensureReady(view)
    await prepareOnMap(library.maps[0]!, B)
    expect(mapStatus(view)).toBe(mapMessages.gl.prepared)

    await back()

    expect(mapStatus(view)).toBe(mapMessages.gl.ready)
    expect(fields(view)).toEqual(['', ''])
    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([])
  })

  it('lets a map choice supersede the coordinate of a resolved name, and a later name supersede it', async () => {
    const view = await open()
    await ensureReady(view)
    const map = library.maps[0]!
    await chooseName(view)
    await settleResolution()

    await prepareOnMap(map, B)
    expect(view.find('[data-resolution-review]').exists()).toBe(false)
    expect(shown('draft')).toEqual([position(B)])

    await chooseName(view)
    await settleResolution()
    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
    expect(shown('draft')).toEqual([position(NAMED_POINT)])
    expect(map.jumps).toEqual([])
  })

  it('keeps the confirmed result arriving after a preparation, without consulting the draft', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await ensureReady(view)
    const map = library.maps[0]!
    const consulted = view.get('[data-confirmed-point]').text()

    await prepareOnMap(map, B)
    await answerLatest()

    expect(view.get('[data-confirmed-point]').text()).toBe(consulted)
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBeUndefined()
    expect(fields(view)).toEqual(['43.1', '-8.2'])
    expect(shown('confirmed')).toEqual([position(A)])
    expect(shown('draft')).toEqual([position(B)])
    expect(weather.map((request) => request.coordinate)).toEqual([A])
    expect(map.jumps).toEqual([])
  })

  it('shows one confirmed marker when the confirmed point is prepared again', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await ensureReady(view)
    const map = library.maps[0]!
    await prepareOnMap(map, B)

    await prepareOnMap(map, A)

    expect(fields(view)).toEqual(['42.8806', '-8.5457'])
    expect(shown('confirmed')).toEqual([position(A)])
    expect(shown('draft')).toEqual([])
    expect(mapStatus(view)).toBe(mapMessages.gl.prepared)
    expect(weather).toHaveLength(1)
  })

  it('removes the prepared draft when history restores an entry without a point during the import', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await ensureSession(view)
    await type(view, '43,1', '-8,2')

    await back()
    await library.settle()

    expect(fields(view)).toEqual(['', ''])
    expect(startView(library.maps[0]!)).toEqual(GALICIA_VIEW)
    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([])
  })
})

describe('preparation authority of replaced or failed maps', () => {
  it('revokes a click pending when the map fails and ignores the failed map after a retry', async () => {
    const view = await open()
    await ensureReady(view)
    const failed = library.maps[0]!
    failed.emit('click', lngLat(B))
    failed.emit('webglcontextlost')
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    await flushPromises()
    expect(fields(view)).toEqual(['', ''])

    await ensureReady(view)
    const retried = library.maps[1]!
    await prepareOnMap(failed, B)
    expect(fields(view)).toEqual(['', ''])

    await prepareOnMap(retried, C)
    expect(fields(view)).toEqual(['42.5', '-8'])
    expect(shown('draft')).toEqual([position(C)])
  })

  it('keeps drafts unmarked and error-free while failed, and marks only the latest valid one on retry', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await ensureReady(view)
    library.maps[0]!.emit('error', { error: new Error('tile failed') })
    await flushPromises()
    const markers = library.markers.length

    await type(view, '43,1', '-8,2')
    await type(view, '43,', '-8,2')
    expect(library.markers.filter((marker) => marker.shown)).toEqual([])
    expect(library.markers).toHaveLength(markers)
    expect(view.find('[aria-invalid="true"]').exists()).toBe(false)

    await ensureReady(view)
    expect(shown('confirmed')).toEqual([position(A)])
    expect(shown('draft')).toEqual([])

    await type(view, '42,5', '-8')
    expect(shown('draft')).toEqual([position(C)])
    expect(weather).toHaveLength(1)
  })

  it('prepares nothing once a style change disposes the map during the selection delay', async () => {
    const view = await open()
    await ensureReady(view)
    const map = library.maps[0]!

    map.emit('click', lngLat(B))
    await view.setProps({ styleUrl: 'https://cartography.example/other-style.json' })
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    await flushPromises()

    expect(fields(view)).toEqual(['', ''])
    expect(map.removed).toBe(true)
    expect(map.subscriptions()).toBe(0)
    expect(library.markers.filter((marker) => marker.shown)).toEqual([])
    expect(library.load).toHaveBeenCalledTimes(2)
  })

  it('leaves no timer, subscription or marker after unmounting during the selection delay', async () => {
    const view = await open()
    await confirm(view, '42,8806', '-8,5457')
    await ensureReady(view)
    const map = library.maps[0]!
    await type(view, '43,1', '-8,2')
    map.emit('click', lngLat(C))
    const pushState = vi.spyOn(history, 'pushState')

    view.unmount()
    wrapper = undefined
    map.emit('click', lngLat(C))

    expect(vi.getTimerCount()).toBe(0)
    expect(map.removed).toBe(true)
    expect(map.subscriptions()).toBe(0)
    expect(library.markers.filter((marker) => marker.shown)).toEqual([])
    expect(pushState).not.toHaveBeenCalled()
    expect(weather).toHaveLength(1)
  })
})
