/**
 * Recognition of the published route track for the detail map. It is kept
 * apart from the publication recognizer on purpose: a malformed track only
 * makes the map unavailable, never the route facts or candidate windows.
 */

/** A WGS 84 position as [longitude, latitude] degrees. */
export type MapPosition = [number, number]

/** A route track the map can draw whole and fit. */
export type RouteMapTrack = {
  /** Every vertex of the published track, in order and unsimplified. */
  coordinates: MapPosition[]
  /** Extent of all vertices as [west, south, east, north] degrees. */
  bounds: [number, number, number, number]
}

/**
 * Recognizes a GeoJSON LineString with at least two finite two-dimensional
 * positions inside geographic bounds. Any other value yields undefined, so the
 * map stays unavailable without drawing a partial track. The supplied value is
 * neither mutated nor shared with the result.
 */
export function recognizeRouteMapTrack(track: unknown): RouteMapTrack | undefined {
  if (!isRecord(track) || track.type !== 'LineString' || !Array.isArray(track.coordinates)) {
    return undefined
  }
  if (track.coordinates.length < 2) {
    return undefined
  }
  const coordinates: MapPosition[] = []
  for (const position of track.coordinates) {
    const recognized = recognizePosition(position)
    if (recognized === undefined) {
      return undefined
    }
    coordinates.push(recognized)
  }
  return { coordinates, bounds: boundsOf(coordinates) }
}

function recognizePosition(position: unknown): MapPosition | undefined {
  if (!Array.isArray(position) || position.length !== 2) {
    return undefined
  }
  const [longitude, latitude] = position
  if (!isCoordinate(longitude, 180) || !isCoordinate(latitude, 90)) {
    return undefined
  }
  return [longitude, latitude]
}

function isCoordinate(value: unknown, limit: number): value is number {
  return typeof value === 'number' && Number.isFinite(value) && Math.abs(value) <= limit
}

// A reduction rather than Math.min(...spread), which fails on long tracks.
function boundsOf(coordinates: MapPosition[]): RouteMapTrack['bounds'] {
  return coordinates.reduce<RouteMapTrack['bounds']>(
    ([west, south, east, north], [longitude, latitude]) => [
      Math.min(west, longitude),
      Math.min(south, latitude),
      Math.max(east, longitude),
      Math.max(north, latitude),
    ],
    [Infinity, Infinity, -Infinity, -Infinity],
  )
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
