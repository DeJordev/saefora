/**
 * The route detail map effect: lazily loads MapLibre, draws one route track
 * over the configured cartographic style and reports a single outcome.
 *
 * A session owns its map, event subscriptions and readiness timeout. It reports
 * ready at most once, after the route is drawn and the map has rendered, and
 * reports at most one failure, after which it has already removed the map.
 * Errors of decorative relief (raster-dem) sources are tolerated.
 * Disposal is idempotent and silent; a library import that settles afterwards
 * creates nothing, because a dynamic import itself cannot be cancelled.
 */
import type { AddLayerObject, FitBoundsOptions, LngLatBoundsLike, SourceSpecification } from 'maplibre-gl'

import type { RouteMapTrack } from './route-map-track'

/** Time from activation, import included, to a drawn and rendered route. */
export const ROUTE_MAP_READY_TIMEOUT_MS = 15_000

/** Why a map session failed; a category, never an upstream message or URL. */
export type RouteMapFailure = 'import' | 'create' | 'resource' | 'context-lost' | 'timeout'

/** Map construction options, a subset of MapLibre's MapOptions. */
export type RouteMapOptions = {
  container: HTMLElement
  style: string
  center: [number, number]
  zoom: number
  scrollZoom: false
  cooperativeGestures: true
  dragRotate: false
  pitchWithRotate: false
  touchPitch: false
  maxPitch: 0
  locale: Record<string, string>
}

const ROUTE_MAP_EVENTS = ['style.load', 'render', 'error', 'webglcontextlost'] as const

/** Map events a session subscribes to. */
export type RouteMapEvent = (typeof ROUTE_MAP_EVENTS)[number]

/** The part of a MapLibre map a session drives. */
export type MapPort = {
  on(type: RouteMapEvent, listener: (event?: unknown) => void): void
  off(type: RouteMapEvent, listener: (event?: unknown) => void): void
  addSource(id: string, source: SourceSpecification): void
  addLayer(layer: AddLayerObject): void
  fitBounds(bounds: LngLatBoundsLike, options: FitBoundsOptions): void
  getSource(id: string): { type: string } | undefined
  isSourceLoaded(id: string): boolean
  remove(): void
}

/** The loaded map library, reduced to what a session needs. */
export type MapLibraryPort = {
  /** Creates a configured map; throws when it cannot, for example without WebGL. */
  createMap(options: RouteMapOptions): MapPort
}

/** What one map session draws and where. */
export type RouteMapRequest = {
  container: HTMLElement
  /** Deployment-configured style URL; never derived from route data or input. */
  styleUrl: string
  track: RouteMapTrack
  /** Localized MapLibre interface strings, keyed as MapLibre's locale. */
  uiStrings: Record<string, string>
}

/** Outcome notifications; neither is called after disposal. */
export type RouteMapCallbacks = {
  ready(): void
  failed(reason: RouteMapFailure): void
}

/** A running map session. */
export type RouteMapSession = { dispose(): void }

const GALICIA_CENTER: [number, number] = [-8.0, 42.8]
const GALICIA_ZOOM = 6.5
const ROUTE_SOURCE = 'saefora-route'
const FIT_PADDING = 32
// Keeps a very short or degenerate track from zooming past useful detail.
const FIT_MAX_ZOOM = 16

/**
 * Loads MapLibre, its worker and its stylesheet on first use. Kept dynamic so
 * none reaches a page until a person asks for the map. The worker is bundled
 * with `?worker&url` because it imports a sibling shared module that a plain
 * asset copy would omit, leaving the map unable to start.
 */
export async function loadMapLibrary(): Promise<MapLibraryPort> {
  const [{ Map, NavigationControl, setWorkerUrl }, { default: workerUrl }] = await Promise.all([
    import('maplibre-gl'),
    import('maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url'),
    import('maplibre-gl/dist/maplibre-gl.css'),
  ])
  setWorkerUrl(workerUrl)
  return {
    createMap(options) {
      const map = new Map(options)
      map.touchZoomRotate.disableRotation()
      map.keyboard.disableRotation()
      map.addControl(new NavigationControl({ showCompass: false }))
      return map
    },
  }
}

/** Starts one map session; see the module documentation for its contract. */
export function openRouteMap(
  request: RouteMapRequest,
  callbacks: RouteMapCallbacks,
  load: () => Promise<MapLibraryPort> = loadMapLibrary,
): RouteMapSession {
  let state: 'loading' | 'drawn' | 'ready' | 'closed' = 'loading'
  let map: MapPort | undefined
  const timeout = setTimeout(() => fail('timeout'), ROUTE_MAP_READY_TIMEOUT_MS)

  const listeners: Record<RouteMapEvent, (event?: unknown) => void> = {
    // Not `load`, which waits for every source: a mismatched relief tile in
    // the initial view could then keep the route from ever being drawn.
    'style.load': () => drawRoute(),
    render: () => reportReady(),
    error: (event) => {
      if (!isReliefError(map, event)) {
        fail('resource')
      }
    },
    webglcontextlost: () => fail('context-lost'),
  }

  function close() {
    state = 'closed'
    clearTimeout(timeout)
    if (map === undefined) {
      return
    }
    const owned = map
    map = undefined
    for (const type of ROUTE_MAP_EVENTS) {
      owned.off(type, listeners[type])
    }
    owned.remove()
  }

  function fail(reason: RouteMapFailure) {
    if (state === 'closed') {
      return
    }
    close()
    callbacks.failed(reason)
  }

  function start(library: MapLibraryPort) {
    if (state === 'closed') {
      return
    }
    try {
      map = library.createMap(mapOptions(request))
    } catch {
      fail('create')
      return
    }
    for (const type of ROUTE_MAP_EVENTS) {
      map.on(type, listeners[type])
    }
  }

  function drawRoute() {
    if (state !== 'loading' || map === undefined) {
      return
    }
    try {
      addRoute(map, request.track)
    } catch {
      fail('resource')
      return
    }
    state = 'drawn'
  }

  // A render with the route data loaded, not MapLibre's `idle`: mismatched
  // relief tiles can keep other sources from ever settling.
  function reportReady() {
    if (state !== 'drawn' || map?.isSourceLoaded(ROUTE_SOURCE) !== true) {
      return
    }
    state = 'ready'
    clearTimeout(timeout)
    callbacks.ready()
  }

  load().then(start, () => fail('import'))
  return { dispose: () => close() }
}

/**
 * Whether an error comes from a raster-dem (relief) source of the style. The
 * official IGN relief emits per-tile errors that leave the map usable, so they
 * never fail a session; every other source, and an error without one such as
 * the style document, does.
 */
function isReliefError(map: MapPort | undefined, event: unknown): boolean {
  if (map === undefined || typeof event !== 'object' || event === null || !('sourceId' in event)) {
    return false
  }
  return typeof event.sourceId === 'string' && map.getSource(event.sourceId)?.type === 'raster-dem'
}

function mapOptions(request: RouteMapRequest): RouteMapOptions {
  return {
    container: request.container,
    style: request.styleUrl,
    center: GALICIA_CENTER,
    zoom: GALICIA_ZOOM,
    scrollZoom: false,
    cooperativeGestures: true,
    dragRotate: false,
    pitchWithRotate: false,
    touchPitch: false,
    maxPitch: 0,
    locale: request.uiStrings,
  }
}

// A light casing under a strong line keeps the route legible over any base.
function addRoute(map: MapPort, track: RouteMapTrack) {
  map.addSource(ROUTE_SOURCE, {
    type: 'geojson',
    // MapLibre otherwise simplifies the tiled line, dropping route vertices.
    tolerance: 0,
    data: { type: 'Feature', properties: {}, geometry: { type: 'LineString', coordinates: track.coordinates } },
  })
  const layout = { 'line-join': 'round', 'line-cap': 'round' } as const
  map.addLayer({
    id: `${ROUTE_SOURCE}-casing`,
    type: 'line',
    source: ROUTE_SOURCE,
    layout,
    paint: { 'line-color': '#ffffff', 'line-width': 7 },
  })
  map.addLayer({
    id: `${ROUTE_SOURCE}-line`,
    type: 'line',
    source: ROUTE_SOURCE,
    layout,
    paint: { 'line-color': '#b0004f', 'line-width': 4 },
  })
  const [west, south, east, north] = track.bounds
  map.fitBounds(
    [
      [west, south],
      [east, north],
    ],
    { padding: FIT_PADDING, maxZoom: FIT_MAX_ZOOM, animate: false },
  )
}
