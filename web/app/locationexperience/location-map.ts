/**
 * The location map effect: lazily loads MapLibre over the configured
 * cartographic style and marks the confirmed consultation coordinate.
 *
 * A session owns its map, marker, event subscriptions and readiness timeout.
 * It reports ready at most once, at the first render after the style loads,
 * and at most one failure, after which it has already removed the map. Errors
 * of decorative relief (raster-dem) sources are tolerated; any other error or
 * a lost WebGL context fails the session, before or after readiness.
 *
 * Only the latest confirmed point counts: changes before the map exists decide
 * where it starts, later different values move the marker and recentre without
 * animation, and repeating the same values keeps the visitor's viewport. The
 * map never selects a point: it subscribes to no click or drag and its marker
 * is not draggable. Disposal is idempotent and silent; a library import that
 * settles afterwards creates nothing, because a dynamic import itself cannot
 * be cancelled.
 */
import type { MapOptions } from 'maplibre-gl'

import type { Coordinate } from '../../generated/types.gen'
import { GALICIA_VIEW, MAP_INTERACTION, isReliefError, loadMapLibrary } from '../cartography/map-library'

/** Time from activation, import included, to a styled and rendered map. */
export const LOCATION_MAP_READY_TIMEOUT_MS = 15_000

/** Zoom over a confirmed point; a viewing default, not a precision claim. */
export const LOCATION_MAP_POINT_ZOOM = 12

/** Why a map session failed; a category, never an upstream message or URL. */
export type LocationMapFailure = 'import' | 'create' | 'resource' | 'context-lost' | 'timeout'

const LOCATION_MAP_EVENTS = ['style.load', 'render', 'error', 'webglcontextlost'] as const

/** Map events a session subscribes to. */
export type LocationMapEvent = (typeof LOCATION_MAP_EVENTS)[number]

/** A map view: longitude/latitude centre and zoom. */
type View = { center: [number, number], zoom: number }

/** Map construction options, a subset of MapLibre's MapOptions. */
export type LocationMapOptions = Pick<MapOptions, keyof typeof MAP_INTERACTION> & View & {
  container: HTMLElement
  style: string
  locale: Record<string, string>
}

/** The part of a MapLibre map a session drives. */
export type LocationMapPort = {
  on(type: LocationMapEvent, listener: (event?: unknown) => void): void
  off(type: LocationMapEvent, listener: (event?: unknown) => void): void
  jumpTo(view: View): void
  getSource(id: string): { type: string } | undefined
  remove(): void
}

/** The part of a MapLibre marker a session drives. */
export type LocationMarkerPort = {
  setLngLat(position: [number, number]): LocationMarkerPort
  addTo(map: LocationMapPort): LocationMarkerPort
  remove(): void
}

/** The loaded map library, reduced to what a session needs. */
export type LocationMapLibraryPort = {
  /** Creates a configured map; throws when it cannot, for example without WebGL. */
  createMap(options: LocationMapOptions): LocationMapPort
  createMarker(options: { element: HTMLElement }): LocationMarkerPort
}

/** Where a session draws and what it marks first. */
export type LocationMapRequest = {
  container: HTMLElement
  /** Deployment-configured style URL; never derived from input or a point. */
  styleUrl: string
  /** Localized MapLibre interface strings, keyed as MapLibre's locale. */
  uiStrings: Record<string, string>
  /** Noninteractive element shown at the confirmed point. */
  markerElement: HTMLElement
  /** The confirmed consultation coordinate at activation, if any. */
  point: Coordinate | undefined
}

/** Outcome notifications; neither is called after disposal or failure. */
export type LocationMapCallbacks = {
  ready(): void
  failed(reason: LocationMapFailure): void
}

/** A running map session. */
export type LocationMapSession = {
  /** Follows the latest confirmed coordinate, or none. */
  update(point: Coordinate | undefined): void
  dispose(): void
}

/** Starts one map session; see the module documentation for its contract. */
export function openLocationMap(
  request: LocationMapRequest,
  callbacks: LocationMapCallbacks,
  load: () => Promise<LocationMapLibraryPort> = loadMapLibrary,
): LocationMapSession {
  let state: 'loading' | 'styled' | 'ready' | 'closed' = 'loading'
  let point = request.point
  let map: LocationMapPort | undefined
  let marker: LocationMarkerPort | undefined
  let library: LocationMapLibraryPort | undefined
  const timeout = setTimeout(() => fail('timeout'), LOCATION_MAP_READY_TIMEOUT_MS)

  const listeners: Record<LocationMapEvent, (event?: unknown) => void> = {
    'style.load': () => {
      if (state === 'loading') {
        state = 'styled'
      }
    },
    // A render after the style, not MapLibre's `idle`: mismatched relief
    // tiles can keep sources from ever settling.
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
    marker?.remove()
    marker = undefined
    if (map === undefined) {
      return
    }
    const owned = map
    map = undefined
    for (const type of LOCATION_MAP_EVENTS) {
      owned.off(type, listeners[type])
    }
    owned.remove()
  }

  function fail(reason: LocationMapFailure) {
    if (state === 'closed') {
      return
    }
    close()
    callbacks.failed(reason)
  }

  function start(loaded: LocationMapLibraryPort) {
    if (state === 'closed') {
      return
    }
    try {
      map = loaded.createMap(mapOptions(request, point))
    } catch {
      fail('create')
      return
    }
    library = loaded
    for (const type of LOCATION_MAP_EVENTS) {
      map.on(type, listeners[type])
    }
    showMarker()
  }

  function reportReady() {
    if (state !== 'styled') {
      return
    }
    state = 'ready'
    clearTimeout(timeout)
    callbacks.ready()
  }

  function showMarker() {
    if (map === undefined || library === undefined) {
      return
    }
    if (point === undefined) {
      marker?.remove()
      return
    }
    marker ??= library.createMarker({ element: request.markerElement })
    marker.setLngLat(position(point)).addTo(map)
  }

  function update(next: Coordinate | undefined) {
    if (state === 'closed' || samePoint(point, next)) {
      return
    }
    point = next
    if (map === undefined) {
      return
    }
    map.jumpTo(viewOf(point))
    showMarker()
  }

  load().then(start, () => fail('import'))
  return { update, dispose: () => close() }
}

function mapOptions(request: LocationMapRequest, point: Coordinate | undefined): LocationMapOptions {
  return {
    container: request.container,
    style: request.styleUrl,
    ...viewOf(point),
    ...MAP_INTERACTION,
    locale: request.uiStrings,
  }
}

function viewOf(point: Coordinate | undefined): View {
  return point === undefined ? GALICIA_VIEW : { center: position(point), zoom: LOCATION_MAP_POINT_ZOOM }
}

function position(point: Coordinate): [number, number] {
  return [point.longitude, point.latitude]
}

function samePoint(a: Coordinate | undefined, b: Coordinate | undefined): boolean {
  return a?.latitude === b?.latitude && a?.longitude === b?.longitude
}
