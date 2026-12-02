import { afterEach, describe, expect, it, vi } from 'vitest'

const library = vi.hoisted(() => {
  const loads = { library: 0, worker: 0, stylesheet: 0, controls: 0 }
  const created: { maps: FakeMap[]; markers: unknown[]; controls: unknown[] } = { maps: [], markers: [], controls: [] }
  const setWorkerUrl = vi.fn()

  class FakeMap {
    readonly touchZoomRotate = { disableRotation: vi.fn() }
    readonly keyboard = { disableRotation: vi.fn() }
    readonly controls: unknown[] = []
    constructor(readonly options: unknown) {
      created.maps.push(this)
    }
    addControl(control: unknown) {
      this.controls.push(control)
    }
  }
  class FakeMarker {
    constructor(readonly options: unknown) {
      created.markers.push(this)
    }
  }
  class FakeNavigationControl {
    constructor(readonly options: unknown) {
      created.controls.push(this)
    }
  }
  return { loads, created, setWorkerUrl, FakeMap, FakeMarker, FakeNavigationControl }
})

vi.mock('maplibre-gl', () => {
  library.loads.library++
  return {
    Map: library.FakeMap,
    Marker: library.FakeMarker,
    NavigationControl: library.FakeNavigationControl,
    setWorkerUrl: library.setWorkerUrl,
  }
})
vi.mock('maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url', () => {
  library.loads.worker++
  return { default: '/assets/maplibre-worker.js' }
})
vi.mock('maplibre-gl/dist/maplibre-gl.css', () => {
  library.loads.stylesheet++
  return {}
})
vi.mock('../app/cartography/map-controls.css', () => {
  library.loads.controls++
  return {}
})

const { GALICIA_VIEW, MAP_INTERACTION, isReliefError, loadMapLibrary } = await import('../app/cartography/map-library')
const loadsAfterModuleImport = { ...library.loads }

afterEach(() => {
  library.created.maps.length = 0
  library.created.markers.length = 0
  library.created.controls.length = 0
})

describe('shared map library', () => {
  it('loads nothing from MapLibre until a map is explicitly requested', () => {
    expect(loadsAfterModuleImport).toEqual({ library: 0, worker: 0, stylesheet: 0, controls: 0 })
  })

  it('loads the library, its bundled worker, its stylesheet and the site control styles on request', async () => {
    await loadMapLibrary()

    expect(library.loads).toEqual({ library: 1, worker: 1, stylesheet: 1, controls: 1 })
    expect(library.setWorkerUrl).toHaveBeenCalledWith('/assets/maplibre-worker.js')
  })

  it('creates maps with zoom controls and without rotation', async () => {
    const options = { container: 'map', ...GALICIA_VIEW, ...MAP_INTERACTION }

    const map = (await loadMapLibrary()).createMap(options as never) as unknown as InstanceType<typeof library.FakeMap>

    expect(map.options).toMatchObject(options)
    expect(map.touchZoomRotate.disableRotation).toHaveBeenCalledOnce()
    expect(map.keyboard.disableRotation).toHaveBeenCalledOnce()
    expect(map.controls).toEqual([library.created.controls[0]])
    expect(library.created.controls).toEqual([expect.objectContaining({ options: { showCompass: false } })])
  })

  // A worker takes its referrer policy from its own script response, not from
  // the page, so each request states the page's policy itself.
  it.each(['Style', 'Source', 'Tile', 'Glyphs', 'SpriteJSON', 'SpriteImage'])(
    'sends %s requests with the pages\' same-origin referrer policy', async (resourceType) => {
      const url = 'https://vt-mapabase.idee.es/files/styles/mapa.json'

      const map = (await loadMapLibrary()).createMap({ container: 'map' }) as unknown as InstanceType<typeof library.FakeMap>
      const { transformRequest } = map.options as { transformRequest?: (url: string, type: string) => unknown }

      expect(transformRequest?.(url, resourceType)).toEqual({ url, referrerPolicy: 'same-origin' })
    },
  )

  it('creates markers centred on their position with the given element', async () => {
    const element = document.createElement('span')

    const marker = (await loadMapLibrary()).createMarker({ element })

    expect(marker).toEqual(expect.objectContaining({ options: { element, anchor: 'center' } }))
  })

  it('keeps a cooperative, non-rotating interaction over Galicia', () => {
    expect(MAP_INTERACTION).toEqual({
      scrollZoom: false,
      cooperativeGestures: true,
      dragRotate: false,
      pitchWithRotate: false,
      touchPitch: false,
      maxPitch: 0,
    })
    expect(GALICIA_VIEW).toEqual({ center: [-8.0, 42.8], zoom: 6.5 })
  })
})

describe('relief error recognition', () => {
  const sources: Record<string, { type: string }> = { relief: { type: 'raster-dem' }, base: { type: 'vector' } }
  const map = { getSource: (id: string) => sources[id] }

  it.each([
    ['a raster-dem source error', map, { sourceId: 'relief' }, true],
    ['another source type', map, { sourceId: 'base' }, false],
    ['an unknown source', map, { sourceId: 'missing' }, false],
    ['an error without a source, such as the style', map, { error: new Error('style') }, false],
    ['a non-string source id', map, { sourceId: 7 }, false],
    ['a non-object event', map, 'relief', false],
    ['a null event', map, null, false],
    ['a missing map', undefined, { sourceId: 'relief' }, false],
  ])('recognizes %s', (_name, target, event, expected) => {
    expect(isReliefError(target, event)).toBe(expected)
  })
})
