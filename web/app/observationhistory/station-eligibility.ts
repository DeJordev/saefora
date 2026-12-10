import type { Coordinate, ObservationStationInventoryItem } from '../../generated'

/** A station and its horizontal and absolute vertical separation from the selected point. */
export type EligibleStation = {
  station: ObservationStationInventoryItem
  distanceKm: number
  differenceMeters: number
}

/** Applies the inclusive trial limits before rounding, in nearest-first order. */
export function eligibleStations(
  point: Coordinate & { altitudeMeters: number },
  inventory: readonly ObservationStationInventoryItem[],
): EligibleStation[] {
  const matches: EligibleStation[] = []
  for (const station of inventory) {
    if (station.altitudeMeters === undefined) continue
    const differenceMeters = Math.abs(station.altitudeMeters - point.altitudeMeters)
    const distanceKm = distanceBetween(point, station)
    if (distanceKm <= 10 && differenceMeters <= 200) {
      matches.push({ station, distanceKm, differenceMeters })
    }
  }
  return matches.sort((a, b) => a.distanceKm - b.distanceKm || a.station.id - b.station.id)
}

/** Great-circle distance in kilometres on a spherical Earth of radius 6371 km. */
export function distanceBetween(from: Coordinate, to: Coordinate): number {
  const radians = Math.PI / 180
  const latitude = (to.latitude - from.latitude) * radians
  const longitude = (to.longitude - from.longitude) * radians
  const haversine = Math.sin(latitude / 2) ** 2
    + Math.cos(from.latitude * radians) * Math.cos(to.latitude * radians) * Math.sin(longitude / 2) ** 2
  return 6371 * 2 * Math.asin(Math.sqrt(Math.min(1, haversine)))
}
