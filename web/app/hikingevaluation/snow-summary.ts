/**
 * Pure summary and matrix builder for snow-level readings in
 * `CandidateSnowSection.vue`. Keeps supplied numeric precision intact (never
 * rounding values) while collapsing repeated point/hour lines into a compact
 * summary and a chronologically ordered matrix.
 */
import type { PointOrder, SnowReading } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { briefInstant, type EvidenceSegment } from './candidate-evidence-format'

/** One chronologically ordered hour row across the available evaluation points. */
export type SnowMatrixRow = {
  instant: string
  time: EvidenceSegment
  cells: (string | undefined)[]
}

/** Compact snow summary plus matrix data for one candidate window. */
export type SnowSummary = {
  minMeters: string
  maxMeters: string
  isRange: boolean
  lowestPointOrder: PointOrder
  lowestTime: EvidenceSegment
  points: PointOrder[]
  rows: SnowMatrixRow[]
}

function findExtremes(readings: readonly SnowReading[]): {
  lowest: SnowReading
  highest: SnowReading
} {
  let lowest = readings[0]!
  let highest = readings[0]!
  for (const reading of readings.slice(1)) {
    if (reading.levelMeters < lowest.levelMeters) lowest = reading
    if (reading.levelMeters > highest.levelMeters) highest = reading
  }
  return { lowest, highest }
}

function groupRows(
  readings: readonly SnowReading[],
  points: readonly PointOrder[],
  locale: Locale,
  formatter: Intl.NumberFormat,
  windowStartDate: string,
  includeOffset: boolean,
): SnowMatrixRow[] {
  const byInstant = new Map<string, Map<PointOrder, string>>()
  for (const reading of readings) {
    let row = byInstant.get(reading.instant)
    if (!row) {
      row = new Map<PointOrder, string>()
      byInstant.set(reading.instant, row)
    }
    row.set(reading.pointOrder, `${formatter.format(reading.levelMeters)} m`)
  }
  const sortedInstants = Array.from(byInstant.keys()).sort((a, b) => Date.parse(a) - Date.parse(b))
  return sortedInstants.map((instant) => {
    const pointMap = byInstant.get(instant)!
    return {
      instant,
      time: briefInstant(instant, windowStartDate, includeOffset, locale),
      cells: points.map((point) => pointMap.get(point)),
    }
  })
}

/** Builds a snow-level range summary and hour × point matrix, or `undefined` when empty. */
export function buildSnowSummary(
  readings: readonly SnowReading[],
  locale: Locale,
  formatter: Intl.NumberFormat,
  windowStartDate: string,
  includeOffset: boolean,
): SnowSummary | undefined {
  if (readings.length === 0) return undefined
  const { lowest, highest } = findExtremes(readings)
  const points = Array.from(new Set(readings.map((reading) => reading.pointOrder))).sort((a, b) => a - b)
  return {
    minMeters: formatter.format(lowest.levelMeters),
    maxMeters: formatter.format(highest.levelMeters),
    isRange: lowest.levelMeters !== highest.levelMeters,
    lowestPointOrder: lowest.pointOrder,
    lowestTime: briefInstant(lowest.instant, windowStartDate, includeOffset, locale),
    points,
    rows: groupRows(readings, points, locale, formatter, windowStartDate, includeOffset),
  }
}
