import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate } from '../generated/types.gen'
import {
  LOCATION_MAP_POINT_ZOOM,
  LOCATION_MAP_READY_TIMEOUT_MS,
  openLocationMap,
  type LocationMapLibraryPort,
  type LocationMapOptions,
  type LocationMapPort,
  type LocationMarkerPort,
} from '../app/locationexperience/location-map'
import { GALICIA_VIEW } from '../app/cartography/map-library'

// A local, deterministic stand-in for the loaded library: the import settles
// only when a test says so, maps record views and emit test-driven events.
class FakeMarker implements LocationMarkerPort {
  position: [number, number] | undefined
  shownOn: FakeMap | undefined
  constructor(readonly options: { element: HTMLElement }) {}
  setLngLat(position: [number, number]) {
    this.position = position
    return this
  }
  addTo(map: LocationMapPort) {
    this.shownOn = map as FakeMap
    return this
  }
  remove() {
    this.shownOn = undefined
  }
}

class FakeMap implements LocationMapPort {
  readonly listeners = new Map<string, Set<(event?: unknown) => void>>()
  readonly jumps: Array<{ center: [number, number], zoom: number }> = []
  styleSources: Record<string, string> = {}
  removals = 0
  constructor(readonly options: LocationMapOptions) {}
  on(type: string, listener: (event?: unknown) => void) {
    const set = this.listeners.get(type) ?? new Set()
    set.add(listener)
    this.listeners.set(type, set)
  }
  off(type: string, listener: (event?: unknown) => void) {
    this.listeners.get(type)?.delete(listener)
  }
  emit(type: string, event?: unknown) {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event)
    }
  }
  subscribedTypes() {
    return [...this.listeners].filter(([, set]) => set.size > 0).map(([type]) => type).sort()
  }
  jumpTo(options: { center: [number, number], zoom: number }) {
    this.jumps.push(options)
  }
  getSource(id: string) {
    const type = this.styleSources[id]
    return type ? { type } : undefined
  }
  remove() {
    this.removals += 1
  }
}

function harness(options: { createThrows?: boolean } = {}) {
  const maps: FakeMap[] = []
  const markers: FakeMarker[] = []
  let settle: { resolve(library: LocationMapLibraryPort): void, reject(error: unknown): void } | undefined
  const library: LocationMapLibraryPort = {
    createMap(mapOptions) {
      if (options.createThrows) {
        throw new Error('WebGL unavailable')
      }
      const map = new FakeMap(mapOptions)
      maps.push(map)
      return map
    },
    createMarker(markerOptions) {
      const marker = new FakeMarker(markerOptions)
      markers.push(marker)
      return marker
    },
  }
  const load = vi.fn(() => new Promise<LocationMapLibraryPort>((resolve, reject) => {
    settle = { resolve, reject }
  }))
  return {
    maps,
    markers,
    load,
    async resolve() {
      settle!.resolve(library)
      await Promise.resolve()
      await Promise.resolve()
    },
    async reject() {
      settle!.reject(new Error('chunk failed'))
      await Promise.resolve()
      await Promise.resolve()
    },
  }
}

const markerElement = {} as HTMLElement
const santiago: Coordinate = { latitude: 42.88, longitude: -8.54 }
const lugo: Coordinate = { latitude: 43.01, longitude: -7.56 }

function open(point: Coordinate | undefined, fake = harness()) {
  const callbacks = { ready: vi.fn(), failed: vi.fn() }
  const container = {} as HTMLElement
  const session = openLocationMap(
    { container, styleUrl: 'https://tiles.example/style.json', uiStrings: { 'Map.Title': 'Mapa' }, markerElement, point },
    callbacks,
    fake.load,
  )
  return { session, callbacks, fake, container }
}

function shownPosition(fake: ReturnType<typeof harness>) {
  const marker = fake.markers[0]
  return marker?.shownOn === undefined ? undefined : marker.position
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('openLocationMap creation', () => {
  it('loads the library once and creates nothing until the import settles', () => {
    const { fake } = open(santiago)
    expect(fake.load).toHaveBeenCalledTimes(1)
    expect(fake.maps).toHaveLength(0)
    expect(fake.markers).toHaveLength(0)
  })

  it('centres a confirmed point without animation and marks it with a plain marker', async () => {
    const { fake, container } = open(santiago)
    await fake.resolve()
    expect(fake.maps[0]!.options).toMatchObject({
      container,
      style: 'https://tiles.example/style.json',
      center: [-8.54, 42.88],
      zoom: LOCATION_MAP_POINT_ZOOM,
      scrollZoom: false,
      cooperativeGestures: true,
      dragRotate: false,
      pitchWithRotate: false,
      touchPitch: false,
      maxPitch: 0,
      locale: { 'Map.Title': 'Mapa' },
    })
    expect(fake.markers).toHaveLength(1)
    expect(fake.markers[0]!.options).toEqual({ element: markerElement })
    expect(shownPosition(fake)).toEqual([-8.54, 42.88])
  })

  it('shows Galicia with no marker when no point is confirmed', async () => {
    const { fake } = open(undefined)
    await fake.resolve()
    expect(fake.maps[0]!.options).toMatchObject({ center: GALICIA_VIEW.center, zoom: GALICIA_VIEW.zoom })
    expect(shownPosition(fake)).toBeUndefined()
  })

  it('subscribes to no click, drag or move event unless a caller asks to prepare points', async () => {
    const { fake } = open(santiago)
    await fake.resolve()
    expect(fake.maps[0]!.subscribedTypes()).toEqual(['error', 'render', 'style.load', 'webglcontextlost'])
    expect(fake.markers.map((marker) => marker.options.element)).toEqual([markerElement])
  })
})

describe('openLocationMap readiness', () => {
  it('reports ready once, at the first render after the style loads', async () => {
    const { fake, callbacks } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    map.emit('render')
    expect(callbacks.ready).not.toHaveBeenCalled()
    map.emit('style.load')
    map.emit('render')
    map.emit('render')
    expect(callbacks.ready).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS)
    expect(callbacks.failed).not.toHaveBeenCalled()
  })

  it('tolerates relief (raster-dem) errors before and after readiness', async () => {
    const { fake, callbacks } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    map.styleSources = { relief: 'raster-dem' }
    map.emit('error', { sourceId: 'relief' })
    map.emit('style.load')
    map.emit('render')
    map.emit('error', { sourceId: 'relief' })
    expect(callbacks.failed).not.toHaveBeenCalled()
    expect(map.removals).toBe(0)
  })
})

describe('openLocationMap failures', () => {
  it.each([
    ['import', async (fake: ReturnType<typeof harness>) => fake.reject()],
    ['timeout', async () => vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS)],
  ] as const)('fails with %s before a map exists', async (reason, act) => {
    const { fake, callbacks } = open(santiago)
    await act(fake)
    expect(callbacks.failed).toHaveBeenCalledWith(reason)
    expect(callbacks.failed).toHaveBeenCalledTimes(1)
  })

  it('fails with create when the map cannot start, leaving nothing behind', async () => {
    const fake = harness({ createThrows: true })
    const { callbacks } = open(santiago, fake)
    await fake.resolve()
    expect(callbacks.failed).toHaveBeenCalledWith('create')
    expect(fake.markers).toHaveLength(0)
    vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS)
    expect(callbacks.failed).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['resource', 'error', { sourceId: 'base' }],
    ['resource', 'error', new Error('style document')],
    ['context-lost', 'webglcontextlost', undefined],
  ] as const)('fails with %s on %s even after readiness, removing map and marker', async (reason, type, event) => {
    const { fake, callbacks } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    map.styleSources = { base: 'vector' }
    map.emit('style.load')
    map.emit('render')
    map.emit(type, event)
    expect(callbacks.failed).toHaveBeenCalledWith(reason)
    expect(map.removals).toBe(1)
    expect(map.subscribedTypes()).toEqual([])
    expect(shownPosition(fake)).toBeUndefined()
  })

  it('fails with timeout when the style never renders and removes the map', async () => {
    const { fake, callbacks } = open(santiago)
    await fake.resolve()
    vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS - 1)
    expect(callbacks.failed).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(callbacks.failed).toHaveBeenCalledWith('timeout')
    expect(fake.maps[0]!.removals).toBe(1)
  })

  it('reports a single failure and ignores later events, renders and updates', async () => {
    const { fake, callbacks, session } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    map.emit('webglcontextlost')
    map.emit('error', {})
    map.emit('style.load')
    map.emit('render')
    session.update(lugo)
    expect(callbacks.failed).toHaveBeenCalledTimes(1)
    expect(callbacks.ready).not.toHaveBeenCalled()
    expect(map.jumps).toEqual([])
  })
})

describe('openLocationMap disposal', () => {
  it('is idempotent and silent, removing map, subscriptions and marker once', async () => {
    const { fake, callbacks, session } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    session.dispose()
    session.dispose()
    expect(map.removals).toBe(1)
    expect(map.subscribedTypes()).toEqual([])
    expect(shownPosition(fake)).toBeUndefined()
    vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS)
    expect(callbacks.failed).not.toHaveBeenCalled()
    expect(callbacks.ready).not.toHaveBeenCalled()
  })

  it.each(['resolve', 'reject'] as const)('ignores an import that settles (%s) after disposal', async (settle) => {
    const { fake, callbacks, session } = open(santiago)
    session.dispose()
    await fake[settle]()
    expect(fake.maps).toHaveLength(0)
    expect(fake.markers).toHaveLength(0)
    expect(callbacks.failed).not.toHaveBeenCalled()
  })

  it('ignores updates after disposal', async () => {
    const { fake, session } = open(santiago)
    await fake.resolve()
    session.dispose()
    session.update(lugo)
    expect(fake.maps[0]!.jumps).toEqual([])
  })
})

describe('openLocationMap point updates', () => {
  it('keeps only the latest point confirmed while the library imports', async () => {
    const { fake, session } = open(santiago)
    session.update(lugo)
    session.update(undefined)
    session.update(lugo)
    await fake.resolve()
    expect(fake.maps[0]!.options).toMatchObject({ center: [-7.56, 43.01], zoom: LOCATION_MAP_POINT_ZOOM })
    expect(shownPosition(fake)).toEqual([-7.56, 43.01])
  })

  it('creates no marker when the latest point before creation is none', async () => {
    const { fake, session } = open(santiago)
    session.update(undefined)
    await fake.resolve()
    expect(fake.maps[0]!.options).toMatchObject({ center: GALICIA_VIEW.center })
    expect(shownPosition(fake)).toBeUndefined()
  })

  it('moves the marker and recentres without animation on a different point while loading', async () => {
    const { fake, session } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    session.update(lugo)
    map.emit('style.load')
    expect(map.jumps).toEqual([{ center: [-7.56, 43.01], zoom: LOCATION_MAP_POINT_ZOOM }])
    expect(shownPosition(fake)).toEqual([-7.56, 43.01])
    expect(fake.markers).toHaveLength(1)
  })

  it('keeps the same map on a different point once ready', async () => {
    const { fake, session, callbacks } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    map.emit('style.load')
    map.emit('render')
    session.update(lugo)
    expect(fake.maps).toHaveLength(1)
    expect(map.jumps).toEqual([{ center: [-7.56, 43.01], zoom: LOCATION_MAP_POINT_ZOOM }])
    expect(shownPosition(fake)).toEqual([-7.56, 43.01])
    expect(callbacks.ready).toHaveBeenCalledTimes(1)
  })

  it('preserves the viewport when the same coordinate values are confirmed again', async () => {
    const { fake, session } = open(santiago)
    await fake.resolve()
    session.update({ latitude: 42.88, longitude: -8.54 })
    expect(fake.maps[0]!.jumps).toEqual([])
  })

  it('removes the marker and returns to Galicia when no point remains, then marks a new one', async () => {
    const { fake, session } = open(santiago)
    await fake.resolve()
    const map = fake.maps[0]!
    session.update(undefined)
    expect(shownPosition(fake)).toBeUndefined()
    expect(map.jumps).toEqual([{ center: GALICIA_VIEW.center, zoom: GALICIA_VIEW.zoom }])
    session.update(undefined)
    expect(map.jumps).toHaveLength(1)
    session.update(lugo)
    expect(shownPosition(fake)).toEqual([-7.56, 43.01])
    expect(fake.markers).toHaveLength(1)
  })

  it('marks a point confirmed after starting without one', async () => {
    const { fake, session } = open(undefined)
    await fake.resolve()
    session.update(santiago)
    expect(fake.maps[0]!.jumps).toEqual([{ center: [-8.54, 42.88], zoom: LOCATION_MAP_POINT_ZOOM }])
    expect(shownPosition(fake)).toEqual([-8.54, 42.88])
  })
})
