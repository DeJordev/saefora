import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ROUTE_MAP_READY_TIMEOUT_MS, openRouteMap, type RouteMapRequest } from '../app/routeexperience/route-map'
import type { RouteMapTrack } from '../app/routeexperience/route-map-track'
import { deferredLibrary, render } from './support/fake-map-library'

const track: RouteMapTrack = {
  coordinates: [
    [-8.5, 42.8],
    [-8.2, 42.6],
    [-8.9, 43.1],
  ],
  bounds: [-8.9, 42.6, -8.2, 43.1],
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
    map.emit('style.load')
    expect(map.sources).toHaveLength(1)
    expect(map.sources[0]!.source).toEqual({
      type: 'geojson',
      tolerance: 0,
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
    map.emit('render')
    expect(events.ready).not.toHaveBeenCalled()
    map.emit('style.load')
    expect(events.ready).not.toHaveBeenCalled()
    map.emit('render')
    expect(events.ready).toHaveBeenCalledTimes(1)
    map.emit('render')
    expect(events.ready).toHaveBeenCalledTimes(1)
    expect(events.failed).not.toHaveBeenCalled()
  })

  it('waits for the route data before reporting ready', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.emit('style.load')
    map.pendingSources.add(map.sources[0]!.id)
    map.emit('render')
    expect(events.ready).not.toHaveBeenCalled()
    map.pendingSources.clear()
    map.emit('render')
    expect(events.ready).toHaveBeenCalledTimes(1)
  })

  it('reports ready while a relief source keeps erroring and other sources still load', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.styleSources = { relief: 'raster-dem' }
    map.emit('style.load')
    map.emit('error', { sourceId: 'relief', error: new Error('dem dimension mismatch') })
    map.emit('render')
    expect(events.ready).toHaveBeenCalledTimes(1)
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
    map.emit('style.load')
    map.emit(type, { error: new Error('https://tiles.example/1/2/3.pbf failed') })
    map.emit('render')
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

  it('ignores relief source errors before and after ready', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.styleSources = { relief: 'raster-dem', base: 'vector' }
    map.emit('style.load')
    map.emit('error', { sourceId: 'relief', error: new Error('dem dimension mismatch') })
    map.emit('render')
    expect(events.ready).toHaveBeenCalledTimes(1)
    map.emit('error', { sourceId: 'relief', error: new Error('dem dimension mismatch') })
    expect(events.failed).not.toHaveBeenCalled()
    expect(map.removals).toBe(0)
  })

  it.each([
    ['a base vector source', { sourceId: 'base' }],
    ['the route source', { sourceId: 'saefora-route' }],
    ['an unknown source', { sourceId: 'missing' }],
    ['no source, such as the style document', {}],
  ])('fails on an error from %s', async (_, event) => {
    const harness = deferredLibrary()
    const events = callbacks()
    openRouteMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.styleSources = { relief: 'raster-dem', base: 'vector' }
    map.emit('style.load')
    map.emit('error', { ...event, error: new Error('failed') })
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('resource')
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
    map.emit('style.load')
    expect(events.failed).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('timeout')
    expect(map.removals).toBe(1)
    map.emit('render')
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
    map.emit('style.load')
    map.emit('render')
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
    map.emit('style.load')
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('resource')
    expect(map.removals).toBe(1)
  })
})
