import type { Coordinate, ObservationStationInventoryItem } from '../../generated'
import { distanceBetween } from './station-eligibility'

/** A station whose archive bounds are both known. */
export type ArchivedStation = ObservationStationInventoryItem & { firstDate: string, lastDate: string }

const representativeStationName = 'Santiago-EOAS'

/** Reports whether the inventory exposes the station's archived date range. */
export function hasArchive(station: ObservationStationInventoryItem): station is ArchivedStation {
  return station.firstDate !== undefined && station.lastDate !== undefined
}

/** Chooses the station opened without a query: Santiago-EOAS, else the first archived one. */
export function defaultArchivedStation(
  inventory: readonly ObservationStationInventoryItem[],
): ArchivedStation | undefined {
  const archived = inventory.filter(hasArchive)
  return archived.find(station => station.name === representativeStationName) ?? archived[0]
}

/** Chooses the archived station closest to a point that stays in memory only. */
export function nearestArchivedStation(
  point: Coordinate,
  inventory: readonly ObservationStationInventoryItem[],
): ArchivedStation | undefined {
  let nearest: ArchivedStation | undefined
  let nearestKm = Infinity
  for (const station of inventory) {
    if (!hasArchive(station)) continue
    const distanceKm = distanceBetween(point, station)
    if (distanceKm < nearestKm) {
      nearest = station
      nearestKm = distanceKm
    }
  }
  return nearest
}

/**
 * Keeps a selected ISO date within the station's archived range: dates before
 * it move to `firstDate`, later or unreadable dates move to `lastDate`. A
 * station without an archive leaves the date unchanged.
 */
export function archivedDateFor(station: ObservationStationInventoryItem, date: string): string {
  if (!hasArchive(station)) return date
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return station.lastDate
  if (date < station.firstDate) return station.firstDate
  if (date > station.lastDate) return station.lastDate
  return date
}
