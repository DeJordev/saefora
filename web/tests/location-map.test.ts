import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, nextTick } from 'vue'
import { renderToString } from 'vue/server-renderer'

import type { Coordinate } from '../generated/types.gen'
import type { Locale } from '../app/i18n/messages'
import LocationMap from '../app/locationexperience/LocationMap.vue'
import { mapMessages } from '../app/locationexperience/map-messages'
import {
  LOCATION_MAP_POINT_ZOOM,
  LOCATION_MAP_READY_TIMEOUT_MS,
  type LocationMapLibraryPort,
  type LocationMapOptions,
  type LocationMapPort,
} from '../app/locationexperience/location-map'
import { GALICIA_VIEW } from '../app/cartography/map-library'

// A local stand-in for the loaded library: imports settle when a test says so,
// maps record views and emit test-driven events, markers record placement.
type View = { center: [number, number], zoom: number }

class FakeMap implements LocationMapPort {
  readonly listeners = new Map<string, Set<(event?: unknown) => void>>()
  readonly jumps: View[] = []
  removals = 0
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
  remove() {
    this.removals += 1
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

function libraryHarness() {
  const maps: FakeMap[] = []
  const markers: FakeMarker[] = []
  const pending: Array<{ resolve(library: LocationMapLibraryPort): void, reject(error: unknown): void }> = []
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
  const load = vi.fn(() => new Promise<LocationMapLibraryPort>((resolve, reject) => pending.push({ resolve, reject })))
  async function settle(action: (entry: (typeof pending)[number]) => void) {
    action(pending.shift()!)
    await flush()
  }
  return {
    maps,
    markers,
    load,
    resolve: () => settle((entry) => entry.resolve(library)),
    reject: () => settle((entry) => entry.reject(new Error('chunk failed'))),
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

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  harness = libraryHarness()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

type MapProps = { locale?: Locale, point?: Coordinate, styleUrl?: string, draft?: Coordinate, onPrepare?: (point: Coordinate) => void }

function mountMap(props: MapProps = {}) {
  wrapper = mount(LocationMap, {
    props: { locale: 'gl', styleUrl: STYLE_URL, loadLibrary: harness.load, ...props },
    attachTo: document.body,
  })
  return wrapper
}

const control = (map: VueWrapper) => map.get<HTMLButtonElement>('button[data-map-control]')
const status = (map: VueWrapper) => map.get('[role="status"]').text()
const canvas = (map: VueWrapper) => map.find('[data-map-canvas]')

/** Lets the session opened on mount reach its container. */
async function opened() {
  await nextTick()
  await nextTick()
}

async function readyMap(props: Parameters<typeof mountMap>[0] = {}) {
  const map = mountMap(props)
  await opened()
  await harness.resolve()
  harness.maps[0]!.emit('style.load')
  harness.maps[0]!.emit('render')
  await nextTick()
  return map
}

describe('LocationMap generated HTML and mounting', () => {
  it.each<Locale>(['gl', 'es'])('explains the external IGN connection and reserves the map without loading it (%s)', async (locale) => {
    const text = mapMessages[locale]
    const html = await renderToString(createSSRApp(LocationMap, { locale, point: santiago, styleUrl: STYLE_URL, loadLibrary: harness.load }))
    expect(html).toContain(text.notice)
    expect(html).toContain(text.marker)
    expect(html).toContain('data-map-canvas')
    expect(html).not.toContain('data-map-control')
    expect(html).not.toContain(text.loading)
    expect(harness.load).not.toHaveBeenCalled()
  })

  it.each<Locale>(['gl', 'es'])('names the block and starts one attempt on mount without a control (%s)', async (locale) => {
    const text = mapMessages[locale]
    const map = mountMap({ locale, point: santiago })
    expect(map.get('h2').text()).toBe(text.title)
    expect(map.get('section').attributes('aria-labelledby')).toBe(map.get('h2').attributes('id'))
    await opened()
    expect(harness.load).toHaveBeenCalledTimes(1)
    expect(map.find('[data-map-control]').exists()).toBe(false)
    expect(status(map)).toBe(text.loading)
    expect(canvas(map).exists()).toBe(true)
  })

  it.each<Locale>(['gl', 'es'])('credits the IGN in HTML with protected links (%s)', (locale) => {
    const credit = mountMap({ locale }).get('[data-map-credit]')
    expect(credit.text()).toContain('© Instituto Geográfico Nacional')
    expect(credit.text()).toContain('CC BY 4.0')
    const links = credit.findAll('a').map((link) => [link.text(), link.attributes('href'), link.attributes('rel')])
    expect(links).toEqual([
      ['scne.es', 'https://www.scne.es/', 'noreferrer noopener'],
      [mapMessages[locale].dataPolicy, 'https://www.ign.es/web/ign/portal/politica-datos', 'noreferrer noopener'],
    ])
  })
})

describe('LocationMap loading', () => {
  it('announces loading then ready without moving focus or loading again', async () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    outside.focus()
    const map = await readyMap({ point: santiago })
    expect(status(map)).toBe(mapMessages.gl.ready)
    expect(document.activeElement).toBe(outside)
    await map.setProps({ point: lugo })
    expect(harness.load).toHaveBeenCalledTimes(1)
  })

  it.each<Locale>(['gl', 'es'])('centres the configured style on the confirmed point with a hidden marker (%s)', async (locale) => {
    const map = await readyMap({ locale, point: santiago })
    const options = harness.maps[0]!.options
    expect(options.container).toBe(canvas(map).element)
    expect(options.style).toBe(STYLE_URL)
    expect(options.locale).toEqual(mapMessages[locale].controls)
    expect(options.center).toEqual([santiago.longitude, santiago.latitude])
    expect(options.zoom).toBe(LOCATION_MAP_POINT_ZOOM)
    const marker = harness.markers[0]!
    expect(marker.shown).toBe(true)
    expect(marker.position).toEqual([santiago.longitude, santiago.latitude])
    expect(marker.element.getAttribute('aria-hidden')).toBe('true')
    expect(marker.element.hasAttribute('tabindex')).toBe(false)
  })

  it('shows Galicia without a marker when no point is confirmed', async () => {
    await readyMap()
    expect(harness.maps[0]!.options.center).toEqual(GALICIA_VIEW.center)
    expect(harness.maps[0]!.options.zoom).toBe(GALICIA_VIEW.zoom)
    expect(harness.markers).toHaveLength(0)
  })

  it.each([undefined, ''])('fails safely without loading anything when the style is %j', async (styleUrl) => {
    const map = mountMap({ styleUrl, point: santiago })
    await opened()
    expect(status(map)).toBe(mapMessages.gl.failed)
    expect(control(map).text()).toBe(mapMessages.gl.retry)
    expect(harness.load).not.toHaveBeenCalled()
  })
})

describe('LocationMap following the confirmed point', () => {
  it('moves the marker on the same map, returns to Galicia without a point and keeps equal values', async () => {
    const map = await readyMap({ point: santiago })
    await map.setProps({ point: lugo })
    await map.setProps({ point: { ...lugo } })
    expect(harness.maps[0]!.jumps).toEqual([{ center: [lugo.longitude, lugo.latitude], zoom: LOCATION_MAP_POINT_ZOOM }])
    expect(harness.markers[0]!.position).toEqual([lugo.longitude, lugo.latitude])
    await map.setProps({ point: undefined })
    expect(harness.maps[0]!.jumps.at(-1)).toEqual(GALICIA_VIEW)
    expect(harness.markers[0]!.shown).toBe(false)
    expect(harness.maps).toHaveLength(1)
    expect(status(map)).toBe(mapMessages.gl.ready)
  })

  it('starts at the latest point confirmed while the library loads', async () => {
    const map = mountMap({ point: santiago })
    await opened()
    await map.setProps({ point: lugo })
    await harness.resolve()
    expect(harness.maps[0]!.options.center).toEqual([lugo.longitude, lugo.latitude])
  })
})

describe('LocationMap failure and retry', () => {
  it.each<Locale>(['gl', 'es'])('offers a retry with safe text when the map fails (%s)', async (locale) => {
    const map = await readyMap({ locale, point: santiago })
    harness.maps[0]!.emit('error', { error: new Error('https://tiles.example/secret.pbf 500') })
    await nextTick()
    expect(status(map)).toBe(mapMessages[locale].failed)
    expect(map.text()).not.toContain('tiles.example')
    expect(control(map).text()).toBe(mapMessages[locale].retry)
    expect(control(map).attributes('aria-disabled')).toBeUndefined()
    expect(canvas(map).exists()).toBe(false)
    expect(harness.maps[0]!.removals).toBe(1)
  })

  it('fails at the readiness bound without retrying on its own', async () => {
    vi.useFakeTimers()
    const map = mountMap()
    await opened()
    vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS)
    await nextTick()
    expect(status(map)).toBe(mapMessages.gl.failed)
    vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS * 4)
    expect(harness.load).toHaveBeenCalledTimes(1)
  })

  it('retries with a new map at the latest confirmed point, keeping the focused control', async () => {
    const map = mountMap({ point: santiago })
    await opened()
    await harness.reject()
    await map.setProps({ point: lugo })
    control(map).element.focus()
    await control(map).trigger('click')
    await nextTick()
    await control(map).trigger('click')
    expect(harness.load).toHaveBeenCalledTimes(2)
    expect(status(map)).toBe(mapMessages.gl.loading)
    expect(document.activeElement).toBe(control(map).element)
    expect(control(map).attributes('aria-disabled')).toBe('true')
    await harness.resolve()
    expect(harness.maps[0]!.options.center).toEqual([lugo.longitude, lugo.latitude])
  })

  it('removes both markers on failure, keeps the draft and retries with the latest draft and point', async () => {
    const map = await readyMap({ point: santiago, draft: lugo, onPrepare: vi.fn() })
    expect(harness.markers.filter((marker) => marker.shown)).toHaveLength(2)
    harness.maps[0]!.emit('webglcontextlost')
    await flush()
    expect(harness.markers.filter((marker) => marker.shown)).toHaveLength(0)
    expect(status(map)).toBe(mapMessages.gl.failed)
    await map.setProps({ point: lugo, draft: santiago })
    await control(map).trigger('click')
    await nextTick()
    await harness.resolve()
    expect(harness.maps[1]!.options.center).toEqual([lugo.longitude, lugo.latitude])
    const shown = harness.markers.slice(2).filter((marker) => marker.shown).map((marker) => [marker.element.dataset.markerRole, marker.position])
    expect(shown).toEqual([['confirmed', [lugo.longitude, lugo.latitude]], ['draft', [santiago.longitude, santiago.latitude]]])
  })

  it('moves focus to the retry control when a failure removes a focused map descendant', async () => {
    const map = await readyMap()
    const zoom = document.createElement('button')
    canvas(map).element.append(zoom)
    zoom.focus()
    harness.maps[0]!.remove = () => zoom.remove()
    harness.maps[0]!.emit('webglcontextlost')
    await flush()
    expect(document.activeElement).toBe(control(map).element)
  })

  it('moves focus to the retry control when the browser reports focus leaving the descendant being removed', async () => {
    const map = await readyMap()
    const zoom = document.createElement('button')
    canvas(map).element.append(zoom)
    zoom.focus()
    // Chromium dispatches focusout, with no related target, on a focused element as it is removed.
    harness.maps[0]!.remove = () => {
      zoom.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }))
      zoom.remove()
    }
    harness.maps[0]!.emit('webglcontextlost')
    await flush()
    expect(document.activeElement).toBe(control(map).element)
  })

  it('moves no focus on failure when focus had already left the map for no element', async () => {
    const map = await readyMap()
    const zoom = document.createElement('button')
    canvas(map).element.append(zoom)
    zoom.focus()
    zoom.blur()
    zoom.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: null }))
    await flush()
    harness.maps[0]!.emit('webglcontextlost')
    await flush()
    expect(document.activeElement).toBe(document.body)
  })

  it('never takes focus from another control on failure', async () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    mountMap()
    await opened()
    outside.focus()
    await harness.reject()
    expect(document.activeElement).toBe(outside)
  })

  it('moves no focus on failure when the map never held it', async () => {
    mountMap()
    await opened()
    await harness.reject()
    expect(document.activeElement).toBe(document.body)
  })
})

describe('LocationMap ownership', () => {
  it('loads the new style when the style changes and ignores the old import', async () => {
    const map = mountMap({ point: santiago })
    await opened()
    await map.setProps({ styleUrl: 'https://tiles.example/other.json' })
    await opened()
    await harness.resolve()
    expect(harness.maps).toHaveLength(0)
    expect(harness.load).toHaveBeenCalledTimes(2)
    await harness.resolve()
    expect(harness.maps).toHaveLength(1)
    expect(harness.maps[0]!.options.style).toBe('https://tiles.example/other.json')
    expect(harness.maps[0]!.options.container).toBe(canvas(map).element)
    expect(status(map)).toBe(mapMessages.gl.loading)
  })

  it('replaces a ready map when the style changes, moving focus it held to the block heading', async () => {
    const map = await readyMap()
    const zoom = document.createElement('button')
    canvas(map).element.append(zoom)
    zoom.focus()
    harness.maps[0]!.remove = () => {
      harness.maps[0]!.removals += 1
      zoom.remove()
    }
    await map.setProps({ styleUrl: 'https://tiles.example/other.json' })
    await flush()
    expect(harness.maps[0]!.removals).toBe(1)
    expect(harness.load).toHaveBeenCalledTimes(2)
    expect(document.activeElement).toBe(map.get('h2').element)
  })

  it('disposes the map on unmount and creates nothing from a late import', async () => {
    const map = await readyMap()
    map.unmount()
    wrapper = undefined
    expect(harness.maps[0]!.removals).toBe(1)
    const late = mountMap()
    await opened()
    late.unmount()
    wrapper = undefined
    await harness.resolve()
    expect(harness.maps).toHaveLength(1)
  })

  it('opens nothing when unmounted before the mount tick settles', async () => {
    const map = mountMap()
    map.unmount()
    wrapper = undefined
    await nextTick()
    expect(harness.load).not.toHaveBeenCalled()
  })
})
