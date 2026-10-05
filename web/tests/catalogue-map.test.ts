import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { approximatePosition, requestArea } from '../app/routeexperience/catalogue-map-geometry'
import {
  CATALOGUE_MAP_READY_TIMEOUT_MS,
  openCatalogueMap,
  type CatalogueMapLibraryPort,
  type CatalogueMapPort,
  type CatalogueMapRequest,
  type CatalogueMarker,
  type MarkerPort,
} from '../app/routeexperience/catalogue-map'

type Bounds = { west: number, south: number, east: number, north: number }

class FakeMarker implements MarkerPort {
  position: [number, number] | undefined
  map: FakeMap | undefined
  removals = 0

  constructor(readonly element: HTMLElement) {}

  setLngLat(position: [number, number]) {
    this.position = position
    return this
  }

  addTo(map: CatalogueMapPort) {
    this.map = map as FakeMap
    this.map.container.append(this.element)
    return this
  }

  remove() {
    this.removals += 1
    this.element.remove()
    this.map = undefined
  }
}

class FakeMap implements CatalogueMapPort {
  readonly listeners = new Map<string, Set<(event?: unknown) => void>>()
  readonly jumps: unknown[] = []
  readonly fits: Array<{ bounds: unknown, options: unknown }> = []
  readonly container: HTMLElement
  bounds: Bounds = { west: -9.3, south: 41.8, east: -6.7, north: 43.8 }
  center = { lng: -8.25, lat: 42.65 }
  zoom = 9.5
  styleSources: Record<string, string> = {}
  removals = 0

  constructor(readonly options: Record<string, unknown>) {
    this.container = options.container as HTMLElement
  }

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

  getBounds() {
    const { west, south, east, north } = this.bounds
    return { getWest: () => west, getSouth: () => south, getEast: () => east, getNorth: () => north }
  }

  getCenter() {
    return this.center
  }

  getZoom() {
    return this.zoom
  }

  jumpTo(options: unknown) {
    this.jumps.push(options)
    this.emit('moveend', {})
  }

  fitBounds(bounds: unknown, options: unknown) {
    this.fits.push({ bounds, options })
    this.emit('moveend', {})
  }

  getSource(id: string) {
    const type = this.styleSources[id]
    return type ? { type } : undefined
  }

  remove() {
    this.removals += 1
  }
}

function deferredLibrary(options: { createThrows?: boolean } = {}) {
  const maps: FakeMap[] = []
  const markers: FakeMarker[] = []
  const library: CatalogueMapLibraryPort = {
    createMap(mapOptions) {
      if (options.createThrows) {
        throw new Error('WebGL unavailable')
      }
      const map = new FakeMap(mapOptions as Record<string, unknown>)
      maps.push(map)
      return map
    },
    createMarker({ element }) {
      const marker = new FakeMarker(element)
      markers.push(marker)
      return marker
    },
  }
  let settle: { resolve: (value: CatalogueMapLibraryPort) => void, reject: (reason: unknown) => void } | undefined
  const load = vi.fn(() => new Promise<CatalogueMapLibraryPort>((resolve, reject) => {
    settle = { resolve, reject }
  }))
  return {
    maps,
    markers,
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

function request(overrides: Partial<CatalogueMapRequest> = {}): CatalogueMapRequest {
  return {
    container: document.createElement('div'),
    styleUrl: 'https://tiles.example/style.json',
    uiStrings: { 'Map.Title': 'Mapa do catálogo' },
    ...overrides,
  }
}

function callbacks() {
  return { ready: vi.fn(), failed: vi.fn(), moved: vi.fn(), selected: vi.fn() }
}

function marker(id: string, overrides: Partial<CatalogueMarker> = {}): CatalogueMarker {
  return { id, position: [-8.5, 42.8], name: `Ruta ${id}`, lang: 'gl', approximation: 'posición aproximada', ...overrides }
}

async function readyMap(options: { request?: Partial<CatalogueMapRequest> } = {}) {
  const harness = deferredLibrary()
  const events = callbacks()
  const session = openCatalogueMap(request(options.request), events, harness.load)
  await harness.resolve()
  const map = harness.maps[0]!
  map.emit('style.load')
  map.emit('render')
  return { harness, events, session, map }
}

function buttons(map: FakeMap): HTMLButtonElement[] {
  return [...map.container.querySelectorAll('button')]
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('approximatePosition', () => {
  it('is the midpoint of the whole-track box', () => {
    expect(approximatePosition([-8.9, 42.6, -8.2, 43.1])).toEqual([-8.55, 42.85])
  })

  it.each([
    ['zero width', [-8, 42, -8, 43], [-8, 42.5]],
    ['zero height', [-9, 42, -8, 42], [-8.5, 42]],
    ['a single point', [-8, 42, -8, 42], [-8, 42]],
    ['world extremes', [-180, -90, 180, 90], [0, 0]],
  ] as const)('accepts a degenerate or extreme box with %s', (_, bbox, position) => {
    expect(approximatePosition(bbox)).toEqual(position)
  })

  it.each([
    ['an infinite coordinate', [-Infinity, 42, -8, 43]],
    ['a missing number', [Number.NaN, 42, -8, 43]],
    ['an inverted longitude', [-8, 42, -9, 43]],
    ['an inverted latitude', [-9, 43, -8, 42]],
    ['a longitude out of range', [-181, 42, -8, 43]],
    ['a latitude out of range', [-9, 42, -8, 91]],
  ] as const)('rejects a box with %s', (_, bbox) => {
    expect(approximatePosition(bbox)).toBeUndefined()
  })
})

describe('requestArea', () => {
  it('reads the visible bounds as west, south, east, north without rounding', () => {
    expect(requestArea({ west: -8.123456789, south: 42.1, east: -7.9, north: 42.987654321 }))
      .toEqual([-8.123456789, 42.1, -7.9, 42.987654321])
  })

  it('clamps a view wider than the world to the API ranges', () => {
    expect(requestArea({ west: -250, south: -95, east: 250, north: 95 })).toEqual([-180, -90, 180, 90])
  })

  it.each([
    ['an infinite bound', { west: -Infinity, south: 42, east: -8, north: 43 }],
    ['a missing bound', { west: -9, south: Number.NaN, east: -8, north: 43 }],
    ['an antimeridian crossing', { west: 170, south: 42, east: -170, north: 43 }],
    ['zero width', { west: -8, south: 42, east: -8, north: 43 }],
    ['zero height', { west: -9, south: 42, east: -8, north: 42 }],
    ['a view entirely beyond the world', { west: 190, south: 42, east: 200, north: 43 }],
  ])('rejects %s', (_, bounds) => {
    expect(requestArea(bounds)).toBeUndefined()
  })
})

describe('openCatalogueMap', () => {
  it('creates nothing until the library loads, then a map over Galicia without world copies', async () => {
    const harness = deferredLibrary()
    const container = document.createElement('div')
    openCatalogueMap(request({ container }), callbacks(), harness.load)
    expect(harness.maps).toHaveLength(0)
    await harness.resolve()
    expect(harness.load).toHaveBeenCalledTimes(1)
    expect(harness.maps[0]!.options).toMatchObject({
      container,
      style: 'https://tiles.example/style.json',
      renderWorldCopies: false,
      scrollZoom: false,
      cooperativeGestures: true,
      dragRotate: false,
      maxPitch: 0,
      locale: { 'Map.Title': 'Mapa do catálogo' },
    })
    const [longitude, latitude] = harness.maps[0]!.options.center as [number, number]
    expect(longitude).toBeGreaterThan(-9.5)
    expect(longitude).toBeLessThan(-6.7)
    expect(latitude).toBeGreaterThan(41.8)
    expect(latitude).toBeLessThan(43.8)
    expect(harness.maps[0]!.fits).toHaveLength(0)
  })

  it('fits a linked area once without animation or reporting a visitor move', async () => {
    const { map, events } = await readyMap({ request: { area: [-8.9, 42.6, -8.2, 43.1] } })
    expect(map.fits).toEqual([{ bounds: [[-8.9, 42.6], [-8.2, 43.1]], options: { animate: false } }])
    expect(events.moved).not.toHaveBeenCalled()
  })

  it('is ready after the style loads and the map renders, even without routes', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openCatalogueMap(request(), events, harness.load)
    await harness.resolve()
    const map = harness.maps[0]!
    map.emit('render')
    expect(events.ready).not.toHaveBeenCalled()
    map.emit('style.load')
    map.emit('render')
    map.emit('render')
    expect(events.ready).toHaveBeenCalledTimes(1)
    expect(events.failed).not.toHaveBeenCalled()
  })

  it.each([
    ['the import fails', 'import'],
    ['the map cannot be created', 'create'],
  ] as const)('fails once when %s', async (_, reason) => {
    const harness = deferredLibrary({ createThrows: reason === 'create' })
    const events = callbacks()
    openCatalogueMap(request(), events, harness.load)
    await (reason === 'import' ? harness.reject() : harness.resolve())
    expect(events.failed).toHaveBeenCalledExactlyOnceWith(reason)
    vi.advanceTimersByTime(CATALOGUE_MAP_READY_TIMEOUT_MS)
    expect(events.failed).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['a resource error', 'error', 'resource'],
    ['a lost WebGL context', 'webglcontextlost', 'context-lost'],
  ])('removes the map and its markers once on %s, also after ready', async (_, type, reason) => {
    const { map, events, session, harness } = await readyMap()
    session.setMarkers([marker('a')])
    map.emit(type, { error: new Error('https://tiles.example/1/2/3.pbf failed') })
    map.emit(type, {})
    expect(events.failed).toHaveBeenCalledExactlyOnceWith(reason)
    expect(map.removals).toBe(1)
    expect(map.subscriptionCount()).toBe(0)
    expect(harness.markers[0]!.removals).toBe(1)
  })

  it('tolerates relief source errors only', async () => {
    const { map, events } = await readyMap()
    map.styleSources = { relief: 'raster-dem', base: 'vector' }
    map.emit('error', { sourceId: 'relief' })
    expect(events.failed).not.toHaveBeenCalled()
    map.emit('error', { sourceId: 'base' })
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('resource')
  })

  it('times out once when the map is not ready in time', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    openCatalogueMap(request(), events, harness.load)
    await harness.resolve()
    vi.advanceTimersByTime(CATALOGUE_MAP_READY_TIMEOUT_MS - 1)
    expect(events.failed).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(events.failed).toHaveBeenCalledExactlyOnceWith('timeout')
    expect(harness.maps[0]!.removals).toBe(1)
  })

  it('creates nothing when disposed before the import settles and is idempotent', async () => {
    const harness = deferredLibrary()
    const events = callbacks()
    const session = openCatalogueMap(request(), events, harness.load)
    session.setMarkers([marker('a')])
    session.dispose()
    session.dispose()
    await harness.resolve()
    vi.advanceTimersByTime(CATALOGUE_MAP_READY_TIMEOUT_MS)
    expect(harness.maps).toHaveLength(0)
    expect(harness.markers).toHaveLength(0)
    expect(events.ready).not.toHaveBeenCalled()
    expect(events.failed).not.toHaveBeenCalled()
  })

  it('disposes the map, markers and subscriptions once and reports nothing afterwards', async () => {
    const { map, events, session, harness } = await readyMap()
    session.setMarkers([marker('a')])
    const button = buttons(map)[0]!
    session.dispose()
    session.dispose()
    map.emit('error', {})
    map.emit('moveend', { originalEvent: {} })
    button.click()
    expect(map.removals).toBe(1)
    expect(map.subscriptionCount()).toBe(0)
    expect(harness.markers[0]!.removals).toBe(1)
    expect(events.failed).not.toHaveBeenCalled()
    expect(events.moved).not.toHaveBeenCalled()
    expect(events.selected).not.toHaveBeenCalled()
    session.setMarkers([marker('b')])
    expect(harness.markers).toHaveLength(1)
  })

  describe('markers', () => {
    it('adds markers given before the map exists once it is created', async () => {
      const harness = deferredLibrary()
      const session = openCatalogueMap(request(), callbacks(), harness.load)
      session.setMarkers([marker('a', { position: [-8.1, 42.2] })])
      expect(harness.markers).toHaveLength(0)
      await harness.resolve()
      expect(harness.markers).toHaveLength(1)
      expect(harness.markers[0]!.position).toEqual([-8.1, 42.2])
      expect(harness.markers[0]!.map).toBe(harness.maps[0])
    })

    it('renders each route as a button whose name is text in its language with the approximation', async () => {
      const { map, session } = await readyMap()
      session.setMarkers([marker('a', { name: '<img src=x onerror=alert(1)>', lang: 'gl', approximation: ', posición aproximada' })])
      const [button] = buttons(map)
      expect(button!.type).toBe('button')
      expect(button!.querySelector('img')).toBeNull()
      expect(button!.textContent).toBe('<img src=x onerror=alert(1)>, posición aproximada')
      expect(button!.querySelector('[lang="gl"]')!.textContent).toBe('<img src=x onerror=alert(1)>')
      expect(button!.getAttribute('aria-pressed')).toBe('false')
    })

    it('keeps coincident markers as separate reachable buttons in route order', async () => {
      const { map, session } = await readyMap()
      session.setMarkers([marker('a'), marker('b'), marker('c')])
      expect(buttons(map).map((button) => button.textContent)).toEqual([
        'Ruta aposición aproximada',
        'Ruta bposición aproximada',
        'Ruta cposición aproximada',
      ])
    })

    it('adds only new markers on later pages and removes those no longer loaded', async () => {
      const { map, session, harness } = await readyMap()
      session.setMarkers([marker('a'), marker('b')])
      const [first, second] = buttons(map)
      session.setMarkers([marker('a'), marker('b'), marker('c')])
      expect(harness.markers).toHaveLength(3)
      expect(buttons(map).slice(0, 2)).toEqual([first, second])
      session.setMarkers([])
      expect(harness.markers.map((created) => created.removals)).toEqual([1, 1, 1])
      expect(buttons(map)).toHaveLength(0)
      expect(map.jumps).toHaveLength(0)
      expect(map.fits).toHaveLength(0)
    })

    it('reports a marker activation without changing the view or its own selection', async () => {
      const { map, session, events } = await readyMap()
      session.setMarkers([marker('a'), marker('b')])
      buttons(map)[1]!.click()
      expect(events.selected).toHaveBeenCalledExactlyOnceWith('b')
      expect(buttons(map).map((button) => button.getAttribute('aria-pressed'))).toEqual(['false', 'false'])
      expect(map.jumps).toHaveLength(0)
      expect(events.moved).not.toHaveBeenCalled()
    })

    it('shows the selected route as pressed, including on markers added later', async () => {
      const { map, session } = await readyMap()
      session.setMarkers([marker('a')])
      session.select('b')
      session.setMarkers([marker('a'), marker('b')])
      expect(buttons(map).map((button) => button.getAttribute('aria-pressed'))).toEqual(['false', 'true'])
      session.select('a')
      expect(buttons(map).map((button) => button.getAttribute('aria-pressed'))).toEqual(['true', 'false'])
      session.select(undefined)
      expect(buttons(map).map((button) => button.getAttribute('aria-pressed'))).toEqual(['false', 'false'])
    })
  })

  describe('viewport', () => {
    it('reports visitor moves and zooms but not its own view changes', async () => {
      const { map, session, events } = await readyMap()
      map.emit('moveend', {})
      session.showGalicia()
      expect(events.moved).not.toHaveBeenCalled()
      map.emit('moveend', { originalEvent: new MouseEvent('mouseup') })
      expect(events.moved).toHaveBeenCalledTimes(1)
    })

    it('reads the visible area for a request', async () => {
      const { map, session } = await readyMap()
      map.bounds = { west: -8.6, south: 42.4, east: -8.0, north: 42.9 }
      expect(session.visibleArea()).toEqual([-8.6, 42.4, -8.0, 42.9])
      map.bounds = { west: 170, south: 42, east: -170, north: 43 }
      expect(session.visibleArea()).toBeUndefined()
    })

    it('has no visible area before the map exists or after disposal', async () => {
      const harness = deferredLibrary()
      const session = openCatalogueMap(request(), callbacks(), harness.load)
      expect(session.visibleArea()).toBeUndefined()
      await harness.resolve()
      session.dispose()
      expect(session.visibleArea()).toBeUndefined()
    })

    it('starts from a restored view instead of fitting the applied area', async () => {
      const { map } = await readyMap({ request: { area: [-8.9, 42.6, -8.2, 43.1], view: { center: [-8.4, 42.7], zoom: 11 } } })
      expect(map.options).toMatchObject({ center: [-8.4, 42.7], zoom: 11 })
      expect(map.fits).toHaveLength(0)
    })

    it.each([
      ['a linked area', { area: [-8.9, 42.6, -8.2, 43.1] }],
      ['a restored view', { view: { center: [-8.4, 42.7], zoom: 11 } }],
    ] as const)('keeps a Galicia reset made before the import settles with %s', async (_, initial) => {
      const harness = deferredLibrary()
      const session = openCatalogueMap(request(initial), callbacks(), harness.load)
      session.showGalicia()
      await harness.resolve()
      const map = harness.maps[0]!
      expect(map.options).toMatchObject({ center: [-8.0, 42.8], zoom: 6.5 })
      expect(map.fits).toHaveLength(0)
      session.dispose()
    })

    it('reads the current view only while the map exists', async () => {
      const { map, session } = await readyMap()
      expect(session.currentView()).toEqual({ center: [-8.25, 42.65], zoom: 9.5 })
      map.zoom = Number.NaN
      expect(session.currentView()).toBeUndefined()
      session.dispose()
      expect(session.currentView()).toBeUndefined()
    })

    it('returns to the initial Galicia view without animation', async () => {
      const { map, session } = await readyMap()
      session.showGalicia()
      expect(map.jumps).toEqual([{ center: map.options.center, zoom: map.options.zoom }])
    })
  })
})
