import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  ROUTE_MAP_READY_TIMEOUT_MS,
  openRouteMap,
  type MapLibraryPort,
  type MapPort,
  type RouteMapOptions,
  type RouteMapRequest,
} from '../app/routeexperience/route-map'
import type { RouteMapTrack } from '../app/routeexperience/route-map-track'

const track: RouteMapTrack = {
  coordinates: [
    [-8.5, 42.8],
    [-8.2, 42.6],
    [-8.9, 43.1],
  ],
  bounds: [-8.9, 42.6, -8.2, 43.1],
}

/** A map that records what the adapter asks of it and lets tests emit events. */
class FakeMap implements MapPort {
  readonly listeners = new Map<string, Set<(event?: unknown) => void>>()
  readonly sources: Array<{ id: string; source: unknown }> = []
  readonly layers: Array<Record<string, unknown>> = []
  readonly fits: Array<{ bounds: unknown; options: unknown }> = []
  removals = 0

  constructor(readonly options: RouteMapOptions) {}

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

  subscriptionCount() {
    return [...this.listeners.values()].reduce((total, set) => total + set.size, 0)
  }

  addSource(id: string, source: unknown) {
    this.sources.push({ id, source })
  }

  addLayer(layer: Record<string, unknown>) {
    this.layers.push(layer)
  }

  fitBounds(bounds: unknown, options: unknown) {
    this.fits.push({ bounds, options })
  }

  remove() {
    this.removals += 1
  }
}

type Harness = {
  library: MapLibraryPort
  maps: FakeMap[]
  resolve(): Promise<void>
  reject(): Promise<void>
}

function deferredLibrary(options: { createThrows?: boolean } = {}): Harness & { load: () => Promise<MapLibraryPort> } {
  const maps: FakeMap[] = []
  const library: MapLibraryPort = {
    createMap(mapOptions) {
      if (options.createThrows) {
        throw new Error('WebGL unavailable')
      }
      const map = new FakeMap(mapOptions)
      maps.push(map)
      return map
    },
  }
  let settle: { resolve: (value: MapLibraryPort) => void; reject: (reason: unknown) => void } | undefined
  const load = vi.fn(
    () =>
      new Promise<MapLibraryPort>((resolve, reject) => {
        settle = { resolve, reject }
      }),
  )
  return {
    library,
    maps,
    load,
    async resolve() {
      settle?.resolve(library)
      await flush()
    },
    async reject() {
      settle?.reject(new Error('chunk failed'))
      await flush()
    },
  }
}

async function flush() {
  await Promise.resolve()
  await Promise.resolve()
  await Promise.resolve()
}

function request(container = {} as HTMLElement): RouteMapRequest {
  return {
    container,
    styleUrl: 'https://tiles.example/style.json',
    track,
    uiStrings: { 'Map.Title': 'Mapa da ruta' },
  }
}

function callbacks() {
  return { ready: vi.fn(), failed: vi.fn() }
}

/** Drives a created map through style load and first render. */
function render(map: FakeMap) {
  map.emit('load')
  map.emit('idle')
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('openRouteMap', () => {
  it('loads the library once and creates nothing until it settles', () => {
    const harness = deferredLibrary()
    openRouteMap(request(), callbacks(), harness.load)
    expect(harness.load).toHaveBeenCalledTimes(1)
    expect(harness.maps).toHaveLength(0)
  })

  it('creates a map over Galicia from the configured style without rotation, pitch or wheel zoom', async () => {
    const harness = deferredLibrary()
    const container = {} as HTMLElement
    openRouteMap(request(container), callbacks(), harness.load)
    await harness.resolve()
    const options = harness.maps[0]!.options
    expect(options).toMatchObject({
      container,
      style: 'https://tiles.example/style.json',
      scrollZoom: false,
      cooperativeGestures: true,
      dragRotate: false,
      pitchWithRotate: false,
      touchPitch: false,
      maxPitch: 0,
      locale: { 'Map.Title': 'Mapa da ruta' },
    })
    const [longitude, latitude] = options.center
    expect(longitude).toBeGreaterThan(-9.5)
    expect(longitude).toBeLessThan(-6.7)
    expect(latitude).toBeGreaterThan(41.8)
    expect(latitude).toBeLessThan(43.8)
  })

  it('draws the whole track as a cased line once the style loads and fits it without animation', async () => {
    const harness = deferredLibrary()
    openRouteMap(request(), callbacks(), harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    expect(map.sources).toHaveLength(0)
    map.emit('load')
    expect(map.sources).toHaveLength(1)
    expect(map.sources[0]!.source).toEqual({
      type: 'geojson',
      data: { type: 'Feature', properties: {}, geometry: { type: 'LineString', coordinates: track.coordinates } },
    })
    expect(map.layers.map((layer) => layer.type)).toEqual(['line', 'line'])
    expect(map.layers.every((layer) => layer.source === map.sources[0]!.id)).toBe(true)
    expect(map.fits).toHaveLength(1)
    expect(map.fits[0]!.bounds).toEqual([
      [-8.9, 42.6],
      [-8.2, 43.1],
    ])
    expect(map.fits[0]!.options).toMatchObject({ animate: false })
  })

  it('reports ready only after the route is drawn and the map renders', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.emit('idle')
    expect(events.ready).not.toHaveBeenCalled()
    map.emit('load')
    expect(events.ready).not.toHaveBeenCalled()
    map.emit('idle')
    expect(events.ready).toHaveBeenCalledTimes(1)
    map.emit('idle')
    expect(events.ready).toHaveBeenCalledTimes(1)
    expect(events.failed).not.toHaveBeenCalled()
  })

  it.each([
    ['a resource error', 'error', 'resource'],
    ['a lost WebGL context', 'webglcontextlost', 'context-lost'],
  ])('fails on %s before the first render instead of reporting ready', async (_, type, reason) => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.emit('load')
    map.emit(type, { error: new Error('https://tiles.example/1/2/3.pbf failed') })
    map.emit('idle')
    expect(events.failed).toHaveBeenCalledExactlyOnceWith(reason)
    expect(events.ready).not.toHaveBeenCalled()
    expect(map.removals).toBe(1)
    expect(map.subscriptionCount()).toBe(0)
  })

  it.each([
    ['a resource error', 'error', 'resource'],
    ['a lost WebGL context', 'webglcontextlost', 'context-lost'],
  ])('disposes a ready map and fails on a later %s', async (_, type, reason) => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    render(map)
    map.emit(type, {})
    map.emit(type, {})
    expect(events.failed).toHaveBeenCalledExactlyOnceWith(reason)
    expect(map.removals).toBe(1)
  })

  it('fails without creating a map when the library cannot be imported', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.reject()
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('import')
    expect(harness.maps).toHaveLength(0)
  })

  it('fails when the map cannot be constructed', async () => {
    const harness = deferredLibrary({ createThrows: true })
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('create')
  })

  it('fails when the style does not load the route in time, counting the import', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    vi.advanceTimersByTime(ROUTE_MAP_READY_TIMEOUT_MS - 1)
    await harness.resolve()
    const map = harness.maps[0]!
    map.emit('load')
    expect(events.failed).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('timeout')
    expect(map.removals).toBe(1)
    map.emit('idle')
    expect(events.ready).not.toHaveBeenCalled()
  })

  it('times out an import that never settles and ignores its late settlement', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    vi.advanceTimersByTime(ROUTE_MAP_READY_TIMEOUT_MS)
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('timeout')
    await harness.resolve()
    expect(harness.maps).toHaveLength(0)
  })

  it('clears the readiness timeout once ready', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    render(harness.maps[0]!)
    vi.advanceTimersByTime(ROUTE_MAP_READY_TIMEOUT_MS * 2)
    expect(events.failed).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('disposes once: removes the map, its subscriptions and the timeout without reporting', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    const session = openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    session.dispose()
    session.dispose()
    expect(map.removals).toBe(1)
    expect(map.subscriptionCount()).toBe(0)
    expect(vi.getTimerCount()).toBe(0)
    map.emit('load')
    map.emit('idle')
    map.emit('error', {})
    expect(events.ready).not.toHaveBeenCalled()
    expect(events.failed).not.toHaveBeenCalled()
  })

  it('creates no map when the import settles after disposal', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    const session = openRouteMap(request(), events, harness.load)
    session.dispose()
    await harness.resolve()
    expect(harness.maps).toHaveLength(0)
    expect(events.failed).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reports nothing when an import fails after disposal', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    const session = openRouteMap(request(), events, harness.load)
    session.dispose()
    await harness.reject()
    expect(events.failed).not.toHaveBeenCalled()
  })

  it('removes a map that failed during route setup', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.addLayer = () => {
      throw new Error('layer rejected')
    }
    map.emit('load')
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('resource')
    expect(map.removals).toBe(1)
  })
})
