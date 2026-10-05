/**
 * Geometry between route summaries, the visible map and the public list
 * request: where a loaded route's approximate marker goes and which visible
 * bounds form a valid request area.
 */
import type { Bbox } from './navigation-query'

/**
 * The midpoint of a summary's whole-track box. The point is approximate: it
 * need not lie on the route nor inside a searched area the track intersects.
 * Undefined for a nonfinite, out-of-range or inverted box.
 */
export function approximatePosition(bbox: readonly number[]): [number, number] | undefined {
  if (bbox.length !== 4 || !bbox.every(Number.isFinite)) {
    return undefined
  }
  const [west, south, east, north] = bbox as [number, number, number, number]
  const inRange = west >= -180 && east <= 180 && south >= -90 && north <= 90
  if (!inRange || west > east || south > north) {
    return undefined
  }
  return [(west + east) / 2, (south + north) / 2]
}

/**
 * Visible bounds as a request area, clamped to the API's geographic ranges
 * without rounding. Undefined unless finite with a positive extent and not
 * crossing the antimeridian.
 */
export function requestArea(bounds: { west: number, south: number, east: number, north: number }): Bbox | undefined {
  const { west, south, east, north } = bounds
  if (![west, south, east, north].every(Number.isFinite)) {
    return undefined
  }
  const area = [clamp(west, 180), clamp(south, 90), clamp(east, 180), clamp(north, 90)] as const
  return area[0] < area[2] && area[1] < area[3] ? area : undefined
}

function clamp(value: number, limit: number): number {
  return Math.min(Math.max(value, -limit), limit)
}
