/**
 * The location map effect: lazily loads MapLibre over the configured
 * cartographic style, marks the confirmed point and the pending draft, and
 * recognises points a visitor prepares on it. A session owns its map, marker
 * pair, subscriptions, readiness timeout and double-click timer.
 *
 * It reports ready at most once, at the first render after the style loads,
 * and at most one failure, after which the map is already removed. Relief
 * (raster-dem) errors are tolerated; any other error or a lost WebGL context
 * fails the session, before or after readiness. The latest confirmed point
 * decides where the map starts; later different values recentre without
 * animation, same values keep the viewport, and drafts never move the camera.
 * Only callers preparing points subscribe to clicks and zoom starts. A click
 * on a ready map is reported unless another click, double click or zoom follows
 * within {@link LOCATION_MAP_SELECTION_DELAY_MS}; MapLibre emits no click after
 * a drag. Reporting confirms, validates and marks nothing. Failure and
 * disposal revoke pending preparations. Disposal is idempotent and silent; an
 * import settling afterwards creates nothing, as it cannot be cancelled.
 */
import type { MapOptions } from 'maplibre-gl'

import type { Coordinate } from '../../generated/types.gen'
import { GALICIA_VIEW, MAP_INTERACTION, isReliefError, loadMapLibrary } from '../cartography/map-library'
import { openLocationMarkerPair, sameCoordinate, type LocationMarkerPair, type LocationMarkerPort as MarkerPort } from './location-map-markers'

/** Time from activation, import included, to a styled and rendered map. */
export const LOCATION_MAP_READY_TIMEOUT_MS = 15_000

/** Zoom over a confirmed point; a viewing default, not a precision claim. */
export const LOCATION_MAP_POINT_ZOOM = 12

/** How long a click waits for a double click; MapLibre's own double-tap interval. */
export const LOCATION_MAP_SELECTION_DELAY_MS = 500

/** Why a map session failed; a category, never an upstream message or URL. */
export type LocationMapFailure = 'import' | 'create' | 'resource' | 'context-lost' | 'timeout'

const LIFECYCLE_EVENTS = ['style.load', 'render', 'error', 'webglcontextlost'] as const
const SELECTION_EVENTS = ['click', 'dblclick', 'zoomstart'] as const

/** Map events a session may subscribe to. */
export type LocationMapEvent = (typeof LIFECYCLE_EVENTS)[number] | (typeof SELECTION_EVENTS)[number]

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
export type LocationMarkerPort = MarkerPort<LocationMapPort>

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
  /** Noninteractive element shown at a draft that differs from the point; none shows without it. */
  draftMarkerElement?: HTMLElement
  /** The syntactically valid draft coordinate at activation, if any. */
  draft?: Coordinate
}

/** Notifications; none is called after disposal or failure. */
export type LocationMapCallbacks = {
  ready(): void
  failed(reason: LocationMapFailure): void
  /** Receives a coordinate prepared on the ready map; supplying it enables click recognition. */
  prepared?(point: Coordinate): void
}

/** A running map session. */
export type LocationMapSession = {
  /** Follows the latest confirmed coordinate, or none. */
  update(point: Coordinate | undefined): void
  /** Follows the latest draft coordinate, or none, without moving the camera. */
  updateDraft(draft: Coordinate | undefined): void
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
  let draft = request.draft
  let map: LocationMapPort | undefined
  let markers: LocationMarkerPair | undefined
  const timeout = setTimeout(() => fail('timeout'), LOCATION_MAP_READY_TIMEOUT_MS)
  const events: readonly LocationMapEvent[] = callbacks.prepared ? [...LIFECYCLE_EVENTS, ...SELECTION_EVENTS] : LIFECYCLE_EVENTS
  const clicks = clickRecognizer(() => state === 'ready', (prepared) => callbacks.prepared?.(prepared))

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
    click: clicks.click,
    dblclick: clicks.doubleClick,
    // Only a visitor's zoom suppresses clicks; following a confirmed point
    // with `jumpTo` starts a zoom that carries no DOM event.
    zoomstart: (event) => byVisitor(event) && clicks.doubleClick(),
  }

  function close() {
    state = 'closed'
    clearTimeout(timeout)
    clicks.cancel()
    markers?.remove()
    markers = undefined
    if (map === undefined) {
      return
    }
    const owned = map
    map = undefined
    for (const type of events) {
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
    const elements = { confirmed: request.markerElement, draft: request.draftMarkerElement }
    markers = openLocationMarkerPair(map, elements, (element) => loaded.createMarker({ element }))
    for (const type of events) {
      map.on(type, listeners[type])
    }
    markers.show(point, draft)
  }

  function reportReady() {
    if (state !== 'styled') {
      return
    }
    state = 'ready'
    clearTimeout(timeout)
    callbacks.ready()
  }

  function update(next: Coordinate | undefined) {
    if (state === 'closed' || sameCoordinate(point, next)) {
      return
    }
    point = next
    map?.jumpTo(viewOf(point))
    markers?.show(point, draft)
  }

  function updateDraft(next: Coordinate | undefined) {
    if (state === 'closed' || sameCoordinate(draft, next)) {
      return
    }
    draft = next
    markers?.show(point, draft)
  }

  load().then(start, () => fail('import'))
  return { update, updateDraft, dispose: () => close() }
}

function byVisitor(event: unknown): boolean {
  return typeof event === 'object' && event !== null && 'originalEvent' in event && event.originalEvent !== undefined
}

/**
 * Suppresses pending clicks during zoom, including tap zoom without a second click.
 * Tells single clicks on a ready map from double ones: a click is reported
 * after the selection delay unless another click or double click arrives first.
 * Each extends suppression; at most one timer is pending and `cancel` clears it.
 */
function clickRecognizer(ready: () => boolean, report: (point: Coordinate) => void) {
  let pending: ReturnType<typeof setTimeout> | undefined

  function hold(point: Coordinate | undefined) {
    cancel()
    pending = setTimeout(() => {
      pending = undefined
      if (point !== undefined) {
        report(point)
      }
    }, LOCATION_MAP_SELECTION_DELAY_MS)
  }

  function cancel() {
    clearTimeout(pending)
    pending = undefined
  }

  return {
    click(event?: unknown) {
      if (!ready()) {
        return
      }
      const point = pending === undefined ? admittedCoordinate(event) : undefined
      if (pending !== undefined || point !== undefined) {
        hold(point)
      }
    },
    doubleClick: () => ready() && hold(undefined),
    cancel,
  }
}

/**
 * The WGS 84 coordinate of a map click, or undefined when the event carries no
 * finite longitude or a latitude outside the poles. A longitude from a repeated
 * world copy wraps to its equivalent; neither axis is swapped, clamped or
 * snapped, only kept to the fifteen decimals the coordinate fields accept,
 * with a negative zero written as zero.
 */
function admittedCoordinate(event: unknown): Coordinate | undefined {
  const axes = clickAxes(event)
  if (axes === undefined || !Number.isFinite(axes.lng) || !Number.isFinite(axes.lat) || Math.abs(axes.lat) > 90) {
    return undefined
  }
  const remainder = axes.lng % 360
  const longitude = Math.abs(remainder) <= 180 ? remainder : remainder - Math.sign(remainder) * 360
  return { latitude: fieldDegrees(axes.lat), longitude: fieldDegrees(longitude) }
}

function clickAxes(event: unknown): { lng: number, lat: number } | undefined {
  const lngLat = typeof event === 'object' && event !== null && 'lngLat' in event ? event.lngLat : undefined
  if (typeof lngLat !== 'object' || lngLat === null || !('lng' in lngLat) || !('lat' in lngLat)) {
    return undefined
  }
  const { lng, lat } = lngLat
  return typeof lng === 'number' && typeof lat === 'number' ? { lng, lat } : undefined
}

function fieldDegrees(value: number): number {
  return Number(value.toFixed(15)) || 0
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
