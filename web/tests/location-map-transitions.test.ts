import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate, LocationEvaluationOutcome } from '../generated/types.gen'
import { GALICIA_VIEW } from '../app/cartography/map-library'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { LOCATION_MAP_POINT_ZOOM, type LocationMapLibraryPort, type LocationMapOptions } from '../app/locationexperience/location-map'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { mapMessages } from '../app/locationexperience/map-messages'

// The mounted consultation drives a local stand-in for the lazily loaded map
// library; imports and weather requests settle only when a test says so.
vi.mock('../app/cartography/map-library', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/cartography/map-library')>(),
  loadMapLibrary: () => library.load(),
}))
vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))

const STYLE_URL = 'https://cartography.example/transitions-style.json'
const A: Coordinate = { latitude: 42.8806, longitude: -8.5457 }
const B: Coordinate = { latitude: 43.1, longitude: -8.2 }
const DAYS = ['2026-10-21', '2026-10-22']

type View = { center: [number, number], zoom: number }
type Listener = (event?: unknown) => void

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
  readonly placements: Array<[number, number]> = []
  shown = false
  constructor(readonly element: HTMLElement) {}
  setLngLat(position: [number, number]) {
    this.placements.push(position)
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

beforeEach(() => {
  weather = []
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate) => new Promise((settle) => {
    weather.push({ coordinate, settle })
  }))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  library = libraryHarness()
  vi.clearAllMocks()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

function ready(coordinate: Coordinate): LocationRequestOutcome {
  const evaluation: LocationEvaluationOutcome = {
    status: 'ready', policyVersion: 'hiking-2026-10',
    forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] },
    point: { forecastCoordinate: coordinate, effectivePoints: [] },
    candidates: DAYS.map((date) => ({
      start: `${date}T10:00:00Z`, end: `${date}T12:00:00Z`, category: 'favorable',
      indicators: (['precipitation', 'wind', 'temperature', 'daylight'] as const).map((indicator) => ({ indicator, category: 'favorable', absences: [] })),
      snowAbsences: [], snowReadings: [], warnings: [],
    })),
  }
  return { kind: 'evaluated', response: { selected: coordinate, durationHours: 2, consultedAt: '2026-10-21T09:00:00Z', evaluation } }
}

async function open(styleUrl = STYLE_URL) {
  history.replaceState(null, '', '/localizacions/')
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: { styleUrl } })
  await flushPromises()
  return wrapper
}

async function confirm(view: VueWrapper, point: Coordinate) {
  await view.get('#location-latitude').setValue(String(point.latitude))
  await view.get('#location-longitude').setValue(String(point.longitude))
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

async function answerLatest() {
  const request = weather.at(-1)!
  request.settle(ready(request.coordinate))
  await flushPromises()
}

/** Retries a failed map from its retry control. */
async function retry(view: VueWrapper) {
  control(view).element.focus()
  await control(view).trigger('click')
  await flushPromises()
}

async function render(map: FakeMap) {
  map.emit('style.load')
  map.emit('render')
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

const control = (view: VueWrapper) => view.get<HTMLButtonElement>('button[data-map-control]')
const mapStatus = (view: VueWrapper) => view.get('[data-location-map] [role="status"]').text()
const startView = (map: FakeMap): View => ({ center: map.options.center, zoom: map.options.zoom })
const pointView = (point: Coordinate): View => ({ center: [point.longitude, point.latitude], zoom: LOCATION_MAP_POINT_ZOOM })
const position = (point: Coordinate): [number, number] => [point.longitude, point.latitude]
const markersOf = (role: 'confirmed' | 'draft') => library.markers.filter((marker) => marker.element.dataset.markerRole === role)

describe('stale map sessions in the mounted consultation', () => {
  it('keeps the map session and draft when toggled without consulting or navigating', async () => {
    const view = await open()
    await library.settle()
    const map = library.maps[0]!
    await render(map)
    const toggle = view.get<HTMLButtonElement>('button[aria-controls="location-map"]')
    const panel = view.get('#location-map')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(toggle.text()).toBe('Ocultar o mapa')
    toggle.element.focus()
    await toggle.trigger('click')
    expect(panel.isVisible()).toBe(false)
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toBe('Mostrar o mapa')
    await view.get('#location-latitude').setValue(String(A.latitude))
    await view.get('#location-longitude').setValue(String(A.longitude))
    await toggle.trigger('click')
    expect(panel.isVisible()).toBe(true)
    expect(document.activeElement).toBe(toggle.element)
    expect(map.removed).toBe(false)
    expect(markersOf('draft')[0]?.placements.at(-1)).toEqual(position(A))
    expect(weather).toHaveLength(0)
    expect(location.href).toBe(new URL('/localizacions/', location.origin).href)
  })

  it('starts at the latest confirmed point when history moves during the import', async () => {
    const view = await open()
    await confirm(view, A)
    await confirm(view, B)

    await back()
    await library.settle()

    expect(startView(library.maps[0]!)).toEqual(pointView(A))
    expect(markersOf('confirmed').map((marker) => marker.placements)).toEqual([[position(A)]])
    expect(markersOf('draft')).toEqual([])
    expect(library.maps[0]!.jumps).toEqual([])
  })

  it('starts at Galicia without a marker when history leaves no point during the import', async () => {
    const view = await open()
    await confirm(view, A)

    await back()
    await library.settle()
    await render(library.maps[0]!)

    expect(startView(library.maps[0]!)).toEqual({ center: GALICIA_VIEW.center, zoom: GALICIA_VIEW.zoom })
    expect(library.markers).toEqual([])
    expect(mapStatus(view)).toBe(mapMessages.gl.ready)
  })

  it('ignores a failed session once a retry at the latest point is running', async () => {
    const view = await open()
    await confirm(view, A)
    await library.settle()
    const failed = library.maps[0]!
    failed.emit('webglcontextlost')
    await flushPromises()
    expect(failed).toMatchObject({ removed: true })
    expect(failed.subscriptions()).toBe(0)

    await confirm(view, B)
    await retry(view)
    await library.settle()
    failed.emit('error', { error: new Error('late') })
    await render(library.maps[1]!)

    expect(startView(library.maps[1]!)).toEqual(pointView(B))
    expect(mapStatus(view)).toBe(mapMessages.gl.ready)
    expect(library.load).toHaveBeenCalledTimes(2)
  })

  it('creates nothing from an import replaced by a style change or by unmounting', async () => {
    const view = await open()
    await view.setProps({ styleUrl: 'https://cartography.example/other-style.json' })
    await flushPromises()
    await library.settle()

    expect(library.maps).toEqual([])
    expect(library.load).toHaveBeenCalledTimes(2)
    expect(mapStatus(view)).toBe(mapMessages.gl.loading)

    view.unmount()
    wrapper = undefined
    await library.settle()

    expect(library.maps).toEqual([])
  })
})

describe('the map beside a consultation that keeps its point', () => {
  it('keeps the viewport through duration, day, refresh and reconfirmation', async () => {
    const view = await open()
    await confirm(view, A)
    await answerLatest()
    await library.settle()
    await render(library.maps[0]!)

    await view.get('#location-duration').setValue('4')
    await answerLatest()
    await view.get(`#location-day button[data-day-date="${DAYS[1]}"]`).trigger('click')
    await flushPromises()
    await view.get('[data-refresh]').trigger('click')
    await answerLatest()
    await confirm(view, A)
    await answerLatest()

    expect(weather.map((request) => request.coordinate)).toEqual([A, A, A, A])
    expect(library.maps).toHaveLength(1)
    expect(library.maps[0]!.jumps).toEqual([])
    expect(markersOf('confirmed').map((marker) => marker.placements)).toEqual([[position(A)]])
    expect(markersOf('draft')).toEqual([])
    expect(mapStatus(view)).toBe(mapMessages.gl.ready)
  })
})

describe('a failed map after readiness', () => {
  it('moves focus from the map to the retry control and leaves the consultation result in place', async () => {
    const view = await open()
    await confirm(view, A)
    await answerLatest()
    await library.settle()
    await render(library.maps[0]!)
    const inside = document.createElement('button')
    view.get('[data-map-canvas]').element.append(inside)
    inside.focus()
    const result = view.get('[data-consultation-status]').text()

    library.maps[0]!.emit('error', { error: new Error('tile failed') })
    await flushPromises()

    expect(view.find('[data-map-canvas]').exists()).toBe(false)
    expect(document.activeElement).toBe(control(view).element)
    expect(control(view).text()).toBe(mapMessages.gl.retry)
    expect(mapStatus(view)).toBe(mapMessages.gl.failed)
    expect(view.get('[data-consultation-status]').text()).toBe(result)
    expect(view.get('[data-confirmed-point]').exists()).toBe(true)
    expect(weather).toHaveLength(1)
  })
})

describe('teardown of the mounted consultation', () => {
  it('removes a ready map and its subscriptions, then ignores its late events', async () => {
    const view = await open()
    await confirm(view, A)
    await library.settle()
    const map = library.maps[0]!
    await render(map)

    view.unmount()
    wrapper = undefined
    map.emit('error', { error: new Error('late') })
    map.emit('render')

    expect(map.removed).toBe(true)
    expect(map.subscriptions()).toBe(0)
    expect(markersOf('confirmed').map((marker) => marker.shown)).toEqual([false])
  })
})
