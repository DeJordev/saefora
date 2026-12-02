/**
 * The lazily loaded MapLibre boundary shared by every map of the site:
 * loading the library on first use, the interaction every map keeps, the
 * initial view over Galicia and the recognition of tolerated relief errors.
 * Each map keeps its own session owner and its own narrow port, which the
 * loaded library satisfies; sessions, markers, focus and texts stay with the
 * experience that shows the map.
 */
import type { Map, MapOptions, Marker } from 'maplibre-gl'

/** The loaded map library, reduced to map and marker construction. */
export type MapLibrary = {
  /**
   * Creates a configured map; throws when it cannot, for example without
   * WebGL. The library owns how the map requests its resources.
   */
  createMap(options: Omit<MapOptions, 'transformRequest'>): Map
  /** Creates a marker whose element is the given, centred on its position. */
  createMarker(options: { element: HTMLElement }): Marker
}

/** The initial view over Galicia. */
export const GALICIA_VIEW = { center: [-8.0, 42.8] as [number, number], zoom: 6.5 }

/**
 * Interaction every map keeps: the wheel scrolls the page, touch needs
 * two fingers, and the map never rotates or tilts.
 */
export const MAP_INTERACTION = {
  scrollZoom: false,
  cooperativeGestures: true,
  dragRotate: false,
  pitchWithRotate: false,
  touchPitch: false,
  maxPitch: 0,
} as const

/**
 * The pages' `same-origin` referrer policy, stated on every map request.
 * MapLibre fetches tiles from its worker, which takes its policy from its own
 * script response rather than from the page's referrer meta, so without this
 * cross-origin map providers would receive the site's origin.
 */
const MAP_REQUEST_POLICY = { referrerPolicy: 'same-origin' } as const

/**
 * Loads MapLibre, its worker and its stylesheet on first use. Kept dynamic so
 * none reaches a page until a person asks for a map. The worker is bundled
 * with `?worker&url` because it imports a sibling shared module that a plain
 * asset copy would omit, leaving the map unable to start. The site's control
 * styles (map-controls.css) load with it. Created maps have large zoom
 * controls, no keyboard or touch rotation, and send no referrer to
 * cross-origin map providers.
 */
export async function loadMapLibrary(): Promise<MapLibrary> {
  const [{ Map, Marker, NavigationControl, setWorkerUrl }, { default: workerUrl }] = await Promise.all([
    import('maplibre-gl'),
    import('maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url'),
    import('maplibre-gl/dist/maplibre-gl.css'),
    import('./map-controls.css'),
  ])
  setWorkerUrl(workerUrl)
  return {
    createMap(options) {
      const map = new Map({ ...options, transformRequest: (url) => ({ url, ...MAP_REQUEST_POLICY }) })
      map.touchZoomRotate.disableRotation()
      map.keyboard.disableRotation()
      map.addControl(new NavigationControl({ showCompass: false }))
      return map
    },
    createMarker({ element }) {
      return new Marker({ element, anchor: 'center' })
    },
  }
}

/** The part of a map that names a style source's type. */
export type SourceTypes = { getSource(id: string): { type: string } | undefined }

/**
 * Whether an error comes from a raster-dem (relief) source of the style. The
 * official IGN relief emits per-tile errors that leave the map usable, so they
 * never fail a session; every other source, and an error without one such as
 * the style document, does.
 */
export function isReliefError(map: SourceTypes | undefined, event: unknown): boolean {
  if (map === undefined || typeof event !== 'object' || event === null || !('sourceId' in event)) {
    return false
  }
  return typeof event.sourceId === 'string' && map.getSource(event.sourceId)?.type === 'raster-dem'
}
