/**
 * The catalogue map effect: lazily loads MapLibre, shows approximate markers
 * of the loaded routes over the configured cartographic style and reports the
 * visitor's view changes without ever requesting routes itself.
 *
 * A session owns its map, marker buttons and their listeners, event
 * subscriptions and readiness timeout. It reports ready at most once, after
 * the style loaded and the map rendered, whether or not there are routes, and
 * at most one failure, after which it has already removed the map and its
 * markers. Errors of decorative relief (raster-dem) sources are tolerated.
 * Only moves a visitor makes are reported; the session's own view changes are
 * not, and no change of routes or selection moves the view. Disposal is
 * idempotent and silent; a library import that settles afterwards creates
 * nothing, because a dynamic import itself cannot be cancelled.
 */
import type { FitBoundsOptions, JumpToOptions, LngLatBoundsLike, MapOptions } from 'maplibre-gl'

import { requestArea } from './catalogue-map-geometry'
import { GALICIA_VIEW, MAP_INTERACTION, isReliefError, loadMapLibrary } from '../cartography/map-library'
import type { Bbox } from './navigation-query'

/** Time from activation, import included, to a styled and rendered map. */
export const CATALOGUE_MAP_READY_TIMEOUT_MS = 15_000

/** Why a map session failed; a category, never an upstream message or URL. */
export type CatalogueMapFailure = 'import' | 'create' | 'resource' | 'context-lost' | 'timeout'

const CATALOGUE_MAP_EVENTS = ['style.load', 'render', 'error', 'webglcontextlost', 'moveend'] as const

/** Map events a session subscribes to. */
export type CatalogueMapEvent = (typeof CATALOGUE_MAP_EVENTS)[number]

/** The part of a MapLibre map a session drives. */
export type CatalogueMapPort = {
  on(type: CatalogueMapEvent, listener: (event?: unknown) => void): void
  off(type: CatalogueMapEvent, listener: (event?: unknown) => void): void
  getBounds(): { getWest(): number, getSouth(): number, getEast(): number, getNorth(): number }
  getCenter(): { lng: number, lat: number }
  getZoom(): number
  jumpTo(options: JumpToOptions): void
  fitBounds(bounds: LngLatBoundsLike, options: FitBoundsOptions): void
  getSource(id: string): { type: string } | undefined
  remove(): void
}

/** The part of a MapLibre marker a session drives. */
export type MarkerPort = {
  setLngLat(position: [number, number]): MarkerPort
  addTo(map: CatalogueMapPort): MarkerPort
  remove(): void
}

/** The loaded map library, reduced to what a session needs. */
export type CatalogueMapLibraryPort = {
  createMap(options: MapOptions): CatalogueMapPort
  createMarker(options: { element: HTMLElement }): MarkerPort
}

/** A finite map view with its ephemeral pending-area notice when remembered. */
export type MapView = { center: [number, number], zoom: number, pendingArea?: boolean }

/** Where a session draws and what it starts from. */
export type CatalogueMapRequest = {
  container: HTMLElement
  /** Deployment-configured style URL; never derived from route data or input. */
  styleUrl: string
  /** Localized MapLibre interface strings, keyed as MapLibre's locale. */
  uiStrings: Record<string, string>
  /** Applied area to fit once on creation; Galicia otherwise. */
  area?: Bbox
  /** A previous view to start from exactly, instead of fitting the area. */
  view?: MapView
}

/** One loaded route's approximate marker. */
export type CatalogueMarker = {
  /** Route id; internal client state only. */
  id: string
  position: [number, number]
  /** Route name shown in its own language. */
  name: string
  lang: string
  /** Localized statement that the position is approximate. */
  approximation: string
}

/** Notifications; none is called after disposal or failure. */
export type CatalogueMapCallbacks = {
  ready(): void
  failed(reason: CatalogueMapFailure): void
  /** The visitor moved or zoomed the map. */
  moved(): void
  /** The visitor activated a route's marker. */
  selected(routeId: string): void
}

/** A running catalogue map session. */
export type CatalogueMapSession = {
  /** Shows exactly these markers, keeping existing ones and adding new ones in order. */
  setMarkers(markers: readonly CatalogueMarker[]): void
  /** Marks one route's marker as selected, or none. */
  select(routeId: string | undefined): void
  /** The visible area as a valid request area, or undefined when there is none. */
  visibleArea(): Bbox | undefined
  /** The current view, or undefined without a map or a finite view. */
  currentView(): MapView | undefined
  /** Returns the view to Galicia without animation. */
  showGalicia(): void
  dispose(): void
}

type ShownMarker = { marker: MarkerPort, button: HTMLButtonElement }

/** Starts one map session; see the module documentation for its contract. */
export function openCatalogueMap(
  request: CatalogueMapRequest,
  callbacks: CatalogueMapCallbacks,
  load: () => Promise<CatalogueMapLibraryPort> = loadMapLibrary,
): CatalogueMapSession {
  let initialRequest = request
  let state: 'loading' | 'styled' | 'ready' | 'closed' = 'loading'
  let library: CatalogueMapLibraryPort | undefined
  let map: CatalogueMapPort | undefined
  let wanted: readonly CatalogueMarker[] = []
  let selected: string | undefined
  const shown = new Map<string, ShownMarker>()
  const timeout = setTimeout(() => fail('timeout'), CATALOGUE_MAP_READY_TIMEOUT_MS)

  const listeners: Record<CatalogueMapEvent, (event?: unknown) => void> = {
    'style.load': () => {
      state = state === 'loading' ? 'styled' : state
    },
    render: () => reportReady(),
    error: (event) => {
      if (!isReliefError(map, event)) {
        fail('resource')
      }
    },
    webglcontextlost: () => fail('context-lost'),
    // Only a visitor's interaction carries the DOM event that caused it.
    moveend: (event) => {
      if (typeof event === 'object' && event !== null && 'originalEvent' in event && event.originalEvent !== undefined) {
        callbacks.moved()
      }
    },
  }

  function close() {
    state = 'closed'
    clearTimeout(timeout)
    for (const { marker } of shown.values()) {
      marker.remove()
    }
    shown.clear()
    if (map === undefined) {
      return
    }
    const owned = map
    map = undefined
    for (const type of CATALOGUE_MAP_EVENTS) {
      owned.off(type, listeners[type])
    }
    owned.remove()
  }

  function fail(reason: CatalogueMapFailure) {
    if (state === 'closed') {
      return
    }
    close()
    callbacks.failed(reason)
  }

  function start(loaded: CatalogueMapLibraryPort) {
    if (state === 'closed') {
      return
    }
    try {
      map = loaded.createMap(mapOptions(initialRequest))
    } catch {
      fail('create')
      return
    }
    library = loaded
    for (const type of CATALOGUE_MAP_EVENTS) {
      map.on(type, listeners[type])
    }
    if (initialRequest.view === undefined && initialRequest.area !== undefined) {
      const [west, south, east, north] = initialRequest.area
      map.fitBounds([[west, south], [east, north]], { animate: false })
    }
    showMarkers()
  }

  function reportReady() {
    if (state !== 'styled') {
      return
    }
    state = 'ready'
    clearTimeout(timeout)
    callbacks.ready()
  }

  function showMarkers() {
    if (map === undefined || library === undefined) {
      return
    }
    const ids = new Set(wanted.map((wantedMarker) => wantedMarker.id))
    for (const [id, { marker }] of shown) {
      if (!ids.has(id)) {
        marker.remove()
        shown.delete(id)
      }
    }
    for (const wantedMarker of wanted) {
      if (!shown.has(wantedMarker.id)) {
        const button = markerButton(wantedMarker, () => {
          // A removed button can still receive a synthetic click.
          if (state !== 'closed') {
            callbacks.selected(wantedMarker.id)
          }
        })
        const marker = library.createMarker({ element: button }).setLngLat(wantedMarker.position).addTo(map)
        shown.set(wantedMarker.id, { marker, button })
      }
    }
    showSelection()
  }

  function showSelection() {
    for (const [id, { button }] of shown) {
      button.setAttribute('aria-pressed', String(id === selected))
    }
  }

  load().then(start, () => fail('import'))
  return {
    setMarkers(markers) {
      if (state === 'closed') {
        return
      }
      wanted = [...markers]
      showMarkers()
    },
    select(routeId) {
      selected = routeId
      showSelection()
    },
    visibleArea() {
      const bounds = map?.getBounds()
      return bounds === undefined
        ? undefined
        : requestArea({ west: bounds.getWest(), south: bounds.getSouth(), east: bounds.getEast(), north: bounds.getNorth() })
    },
    currentView() {
      if (map === undefined) {
        return undefined
      }
      const { lng, lat } = map.getCenter()
      const zoom = map.getZoom()
      return [lng, lat, zoom].every(Number.isFinite) ? { center: [lng, lat], zoom } : undefined
    },
    showGalicia() {
      initialRequest = { ...request, area: undefined, view: undefined }
      map?.jumpTo({ ...GALICIA_VIEW })
    },
    dispose: () => close(),
  }
}

function mapOptions(request: CatalogueMapRequest): MapOptions {
  return {
    container: request.container,
    style: request.styleUrl,
    ...(request.view === undefined ? GALICIA_VIEW : { center: request.view.center, zoom: request.view.zoom }),
    ...MAP_INTERACTION,
    renderWorldCopies: false,
    locale: request.uiStrings,
  }
}

// The name is text in its own language, never markup; the approximation note
// follows in the interface language.
function markerButton(marker: CatalogueMarker, select: () => void): HTMLButtonElement {
  const button = document.createElement('button')
  button.type = 'button'
  button.className = 'catalogue-map-marker'
  const name = document.createElement('span')
  name.lang = marker.lang
  name.textContent = marker.name
  const approximation = document.createElement('span')
  approximation.textContent = marker.approximation
  const label = document.createElement('span')
  label.className = 'catalogue-map-marker-label'
  label.append(name, approximation)
  button.append(label)
  button.addEventListener('click', select)
  return button
}
