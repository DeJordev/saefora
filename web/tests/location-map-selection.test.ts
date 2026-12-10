import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, nextTick } from 'vue'
import { renderToString } from 'vue/server-renderer'

import type { Coordinate } from '../generated/types.gen'
import type { Locale } from '../app/i18n/messages'
import LocationMap from '../app/locationexperience/LocationMap.vue'
import { mapMessages } from '../app/locationexperience/map-messages'
import {
  LOCATION_MAP_SELECTION_DELAY_MS,
  type LocationMapLibraryPort,
  type LocationMapOptions,
  type LocationMapPort,
} from '../app/locationexperience/location-map'

// A local stand-in for the loaded library: imports settle when a test says so,
// maps record views and emit test-driven events, markers record placement.
type View = { center: [number, number], zoom: number }

class FakeMap implements LocationMapPort {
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
  click(point: Coordinate) {
    this.emit('click', { lngLat: { lng: point.longitude, lat: point.latitude } })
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
  const pending: Array<(library: LocationMapLibraryPort) => void> = []
  const library: LocationMapLibraryPort = {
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
  const load = vi.fn(() => new Promise<LocationMapLibraryPort>((resolve) => pending.push(resolve)))
  return {
    maps,
    markers,
    load,
    async resolve() {
      pending.shift()!(library)
      await flush()
    },
  }
}

async function flush() {
  for (let turn = 0; turn < 4; turn += 1) {
    await Promise.resolve()
  }
  await nextTick()
}

const STYLE_URL = 'https://tiles.example/style.json'
const santiago: Coordinate = { latitude: 42.88, longitude: -8.54 }
const lugo: Coordinate = { latitude: 43.01, longitude: -7.56 }

let harness = libraryHarness()
let wrapper: VueWrapper | undefined

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  harness = libraryHarness()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

type Props = { locale?: Locale, point?: Coordinate, draft?: Coordinate, onPrepare?: (point: Coordinate) => void }

function mountMap(props: Props = {}) {
  wrapper = mount(LocationMap, {
    props: { locale: 'gl', styleUrl: STYLE_URL, loadLibrary: harness.load, ...props },
    attachTo: document.body,
  })
  return wrapper
}

const control = (map: VueWrapper) => map.get<HTMLButtonElement>('button[data-map-control]')
const status = (map: VueWrapper) => map.get('[role="status"]').text()
const shown = (role: 'confirmed' | 'draft') =>
  harness.markers.filter((marker) => marker.shown && marker.element.dataset.markerRole === role).map((marker) => marker.position)

async function startMap(props: Props) {
  const map = mountMap(props)
  await nextTick()
  await nextTick()
  await harness.resolve()
  return map
}

async function renderMap(map: FakeMap) {
  map.emit('style.load')
  map.emit('render')
  await nextTick()
}

async function readyMap(props: Props) {
  const map = await startMap(props)
  await renderMap(harness.maps.at(-1)!)
  return map
}

async function prepareAt(point: Coordinate, map = harness.maps.at(-1)!) {
  map.click(point)
  vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
  await nextTick()
  await nextTick()
}

describe('LocationMap without point preparation', () => {
  it('keeps the confirmed-point map: no selection, draft marker or preparation text', async () => {
    const map = await readyMap({ point: santiago, draft: lugo })
    expect(harness.maps[0]!.listeners.has('click')).toBe(false)
    expect(shown('confirmed')).toEqual([[santiago.longitude, santiago.latitude]])
    expect(shown('draft')).toEqual([])
    expect(map.text()).toContain(mapMessages.gl.marker)
    expect(map.find('[data-map-legend]').exists()).toBe(false)
  })
})

describe('LocationMap explaining point preparation', () => {
  it.each<Locale>(['gl', 'es'])('explains preparation and both marker roles in generated HTML (%s)', async (locale) => {
    const text = mapMessages[locale]
    const html = document.createElement('div')
    html.innerHTML = await renderToString(createSSRApp(LocationMap, { locale, styleUrl: STYLE_URL, loadLibrary: harness.load, onPrepare: vi.fn() }))
    expect(html.textContent).toContain(text.preparation)
    expect(html.textContent).not.toContain(text.marker)
    const items = [...html.querySelectorAll('[data-map-legend] li')]
    expect(items.map((item) => item.textContent?.trim())).toEqual([text.legend.confirmed, text.legend.draft])
    const swatches = items.map((item) => item.querySelector('[aria-hidden="true"]')!.classList)
    expect(swatches[0]).toContain('location-map-marker')
    expect(swatches[1]).toContain('location-map-marker--draft')
    expect(harness.load).not.toHaveBeenCalled()
  })
})

describe('LocationMap preparing a point', () => {
  it.each<Locale>(['gl', 'es'])('reports a ready-map click once and announces it without moving focus (%s)', async (locale) => {
    const onPrepare = vi.fn()
    const map = await readyMap({ locale, point: santiago, onPrepare })
    await prepareAt(lugo)
    expect(onPrepare).toHaveBeenCalledExactlyOnceWith(lugo)
    expect(status(map)).toBe(mapMessages[locale].prepared)
    expect(document.activeElement).toBe(document.body)
    expect(harness.maps[0]!.jumps).toEqual([])
  })

  it('announces a repeated preparation again', async () => {
    const map = await readyMap({ onPrepare: vi.fn() })
    await prepareAt(lugo)
    harness.maps[0]!.click(santiago)
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    await nextTick()
    expect(status(map)).toBe('')
    await nextTick()
    expect(status(map)).toBe(mapMessages.gl.prepared)
  })

  it('reports nothing before the map is ready', async () => {
    const onPrepare = vi.fn()
    const map = await startMap({ onPrepare })
    await prepareAt(lugo)
    expect(onPrepare).not.toHaveBeenCalled()
    expect(status(map)).toBe(mapMessages.gl.loading)
  })

  it('ignores clicks of a failed attempt after a retry', async () => {
    const onPrepare = vi.fn()
    const map = await readyMap({ onPrepare })
    const old = harness.maps[0]!
    old.emit('webglcontextlost')
    await flush()
    await control(map).trigger('click')
    await nextTick()
    await harness.resolve()
    await renderMap(harness.maps[1]!)
    await prepareAt(lugo, old)
    expect(onPrepare).not.toHaveBeenCalled()
    await prepareAt(santiago)
    expect(onPrepare).toHaveBeenCalledExactlyOnceWith(santiago)
  })

  it('ignores a pending click after the style changes', async () => {
    const onPrepare = vi.fn()
    const map = await readyMap({ onPrepare })
    harness.maps[0]!.click(lugo)
    await map.setProps({ styleUrl: 'https://tiles.example/other.json' })
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(onPrepare).not.toHaveBeenCalled()
    expect(status(map)).toBe('')
  })
})

describe('LocationMap marking the draft', () => {
  it('shows a distinct hidden draft marker that follows the draft without moving the camera', async () => {
    const map = await readyMap({ point: santiago, draft: lugo, onPrepare: vi.fn() })
    expect(shown('confirmed')).toEqual([[santiago.longitude, santiago.latitude]])
    expect(shown('draft')).toEqual([[lugo.longitude, lugo.latitude]])
    const draft = harness.markers.find((marker) => marker.element.dataset.markerRole === 'draft')!.element
    expect(draft.getAttribute('aria-hidden')).toBe('true')
    expect(draft.hasAttribute('tabindex')).toBe(false)
    expect(draft.className).toContain('location-map-marker--draft')
    await map.setProps({ draft: { ...santiago } })
    expect(shown('draft')).toEqual([])
    expect(shown('confirmed')).toEqual([[santiago.longitude, santiago.latitude]])
    await map.setProps({ draft: lugo })
    await map.setProps({ draft: undefined })
    expect(shown('draft')).toEqual([])
    expect(shown('confirmed')).toEqual([[santiago.longitude, santiago.latitude]])
    expect(harness.maps[0]!.jumps).toEqual([])
    expect(status(map)).toBe(mapMessages.gl.ready)
  })

  it('shows only the draft without a confirmed point and keeps it apart from point changes', async () => {
    const map = await readyMap({ draft: lugo, onPrepare: vi.fn() })
    expect(shown('confirmed')).toEqual([])
    expect(shown('draft')).toEqual([[lugo.longitude, lugo.latitude]])
    await map.setProps({ point: santiago })
    expect(shown('draft')).toEqual([[lugo.longitude, lugo.latitude]])
    expect(shown('confirmed')).toEqual([[santiago.longitude, santiago.latitude]])
  })

  it('renders the latest draft received while loading, starting only one attempt', async () => {
    const map = mountMap({ onPrepare: vi.fn() })
    await nextTick()
    await nextTick()
    await map.setProps({ draft: lugo })
    await map.setProps({ draft: santiago })
    expect(harness.load).toHaveBeenCalledTimes(1)
    await harness.resolve()
    await renderMap(harness.maps[0]!)
    expect(shown('draft')).toEqual([[santiago.longitude, santiago.latitude]])
  })
})
