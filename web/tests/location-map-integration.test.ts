import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Component } from 'vue'

import type { Coordinate, GeographicNameCandidate, ResolvedGeographicName } from '../generated/types.gen'
import { GALICIA_VIEW } from '../app/cartography/map-library'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { LOCATION_MAP_POINT_ZOOM, type LocationMapLibraryPort, type LocationMapOptions } from '../app/locationexperience/location-map'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { mapMessages } from '../app/locationexperience/map-messages'
import { requestGeographicNameResolution, type NameResolutionOutcome } from '../app/locationexperience/name-resolution-request'
import { requestGeographicNameSearch, type NameSearchOutcome } from '../app/locationexperience/name-search-request'
import SpanishLocationEntryPage from '../app/pages/es/localizaciones/index.vue'
import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'

// The composed consultation drives a local stand-in for the lazily loaded map
// library; requests are settled by the tests, never by a network.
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

// Deliberately not the deployment default, so only real page wiring can reach the map.
const STYLE_URL = 'https://cartography.example/configured-style.json'
const A: Coordinate = { latitude: 42.8806, longitude: -8.5457 }
const B: Coordinate = { latitude: 43.1, longitude: -8.2 }
const NAMED_POINT: Coordinate = { latitude: 42.8923, longitude: -9.1372 }
const PINDO: GeographicNameCandidate = {
  source: 'ngbe', id: '000123', name: 'Monte Pindo', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.1, longitude: -9.1 },
}

type View = { center: [number, number], zoom: number }
type Listener = (event?: unknown) => void

class FakeMap {
  readonly listeners = new Map<string, Set<Listener>>()
  readonly jumps: View[] = []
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
  weather = []
  searches = []
  resolutions = []
  vi.stubGlobal('useHead', () => {})
  vi.stubGlobal('useRuntimeConfig', () => ({ public: { routeMapStyleUrl: STYLE_URL } }))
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
  vi.unstubAllGlobals()
  vi.clearAllMocks()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

const hydratedClientOnly = { template: '<div><slot /></div>' }

async function openPage(page: Component, address = '/localizacions/') {
  history.replaceState(null, '', address)
  wrapper = mount(page, { attachTo: document.body, global: { stubs: { ClientOnly: hydratedClientOnly } } })
  await flushPromises()
  return wrapper
}

const control = (view: VueWrapper) => view.get<HTMLButtonElement>('button[data-map-control]')
const mapStatus = (view: VueWrapper) => view.get('[data-location-map] [role="status"]').text()
const currentMap = () => library.maps.at(-1)!
// Each role's visible marker positions; the map may create one marker per role.
const shown = (role: 'confirmed' | 'draft') => library.markers
  .filter((marker) => marker.shown && marker.element.dataset.markerRole === role)
  .map((marker) => marker.position)
const position = (point: Coordinate): [number, number] => [point.longitude, point.latitude]
const shownView = (map: FakeMap): View => map.jumps.at(-1) ?? { center: map.options.center, zoom: map.options.zoom }
const pointView = (point: Coordinate): View => ({ center: [point.longitude, point.latitude], zoom: LOCATION_MAP_POINT_ZOOM })

async function activateReady(view: VueWrapper) {
  control(view).element.focus()
  await control(view).trigger('click')
  await flushPromises()
  currentMap().emit('style.load')
  currentMap().emit('render')
  await flushPromises()
}

async function confirm(view: VueWrapper, latitude = '42,8806', longitude = '-8,5457') {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

async function chooseResolvedName(view: VueWrapper) {
  await view.get('[data-search-form] input').setValue('Monte Pindo')
  await view.get('[data-search-form]').trigger('submit')
  searches.at(-1)!.settle({ kind: 'found', response: { results: [PINDO], mayBeIncomplete: false } })
  await flushPromises()
  await view.get('[data-search-results] input[type="radio"]').setValue(true)
  await flushPromises()
  resolutions.at(-1)!.settle({ kind: 'resolved', name: { ...PINDO, coordinate: NAMED_POINT } as ResolvedGeographicName })
  await flushPromises()
}

const once = (type: 'popstate' | 'hashchange') => new Promise<void>((resolve) => {
  addEventListener(type, () => resolve(), { once: true })
})

async function traverseBack() {
  const events = [once('popstate'), once('hashchange')]
  history.back()
  await Promise.all(events)
  await flushPromises()
}

describe('location entry pages with optional cartography', () => {
  it.each([
    ['gl', GalicianLocationEntryPage, '/localizacions/'],
    ['es', SpanishLocationEntryPage, '/es/localizaciones/'],
  ] as const)('connect the configured style only on explicit activation (%s)', async (locale, page, address) => {
    const view = await openPage(page, address)

    expect(view.get('[data-location-map] h2').text()).toBe(mapMessages[locale].title)
    expect(view.find('[data-coordinate-form] [data-location-map]').exists()).toBe(false)
    await confirm(view)
    await view.get('#location-duration').setValue('4')
    await flushPromises()
    expect(library.load).not.toHaveBeenCalled()

    await activateReady(view)

    expect(library.load).toHaveBeenCalledTimes(1)
    expect(currentMap().options.style).toBe(STYLE_URL)
    expect(mapStatus(view)).toBe(mapMessages[locale].ready)
    expect(shown('confirmed')).toEqual([position(A)])
  })
})

describe('the map in the composed consultation', () => {
  it('marks a named draft as pending, without moving the camera, until it is confirmed', async () => {
    const view = await openPage(GalicianLocationEntryPage)
    await activateReady(view)
    expect(shownView(currentMap())).toEqual({ center: GALICIA_VIEW.center, zoom: GALICIA_VIEW.zoom })
    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([])

    await chooseResolvedName(view)
    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([position(NAMED_POINT)])
    expect(shownView(currentMap())).toEqual({ center: GALICIA_VIEW.center, zoom: GALICIA_VIEW.zoom })

    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(library.maps).toHaveLength(1)
    expect(shown('confirmed')).toEqual([position(NAMED_POINT)])
    expect(shown('draft')).toEqual([])
    expect(shownView(currentMap())).toEqual(pointView(NAMED_POINT))
  })

  it('follows history to a previous point and to an entry without coordinates', async () => {
    const view = await openPage(GalicianLocationEntryPage)
    await confirm(view)
    await confirm(view, '43,1', '-8,2')
    await activateReady(view)
    expect(shown('confirmed')).toEqual([position(B)])

    await traverseBack()
    expect(shown('confirmed')).toEqual([position(A)])
    expect(shown('draft')).toEqual([])
    expect(shownView(currentMap())).toEqual(pointView(A))

    await traverseBack()
    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([])
    expect(shownView(currentMap())).toEqual({ center: GALICIA_VIEW.center, zoom: GALICIA_VIEW.zoom })
    expect(library.maps).toHaveLength(1)
    expect(library.load).toHaveBeenCalledTimes(1)
  })

  it('changes no consultation, address or focus through map interaction', async () => {
    const view = await openPage(GalicianLocationEntryPage)
    await confirm(view)
    const pushState = vi.spyOn(history, 'pushState')
    const replaceState = vi.spyOn(history, 'replaceState')
    const consulted = weather.length
    const address = location.href

    await activateReady(view)
    for (const type of ['render', 'style.load', 'render']) {
      currentMap().emit(type)
    }
    await flushPromises()

    expect(weather).toHaveLength(consulted)
    expect(pushState).not.toHaveBeenCalled()
    expect(replaceState).not.toHaveBeenCalled()
    expect(location.href).toBe(address)
    expect(document.activeElement).toBe(control(view).element)
  })

  it('keeps name and coordinate consultation usable after a failed map', async () => {
    library.load.mockRejectedValueOnce(new Error('chunk failed'))
    const view = await openPage(GalicianLocationEntryPage)

    await control(view).trigger('click')
    await flushPromises()
    expect(mapStatus(view)).toBe(mapMessages.gl.failed)
    expect(control(view).text()).toBe(mapMessages.gl.retry)

    await chooseResolvedName(view)
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(weather.map((request) => request.coordinate)).toEqual([NAMED_POINT])
    expect(view.get('[data-confirmed-point]').exists()).toBe(true)
    expect(library.load).toHaveBeenCalledTimes(1)
  })

  it('cannot invent a style when mounted directly without one', async () => {
    history.replaceState(null, '', '/localizacions/')
    wrapper = mount(LocationConsultation, { attachTo: document.body })
    await flushPromises()

    await control(wrapper).trigger('click')
    await flushPromises()

    expect(library.load).not.toHaveBeenCalled()
    expect(mapStatus(wrapper)).toBe(mapMessages.gl.failed)
  })
})
