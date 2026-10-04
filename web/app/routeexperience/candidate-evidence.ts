/**
 * Shape recognition of the condition evidence a candidate window presents:
 * its four indicators, their worst observations and absences, the principal
 * limiting observation and the informational snow block.
 *
 * This is not a second evaluator. It checks that each presented field has the
 * contract's shape — known enums, finite numbers, real UTC instants and dates,
 * points 1–5, discriminators matching their owner — and never recomputes worst
 * values, ties, daylight, thresholds or categories. Only documented bounds
 * apply; no meteorological limits are invented. Unpresented policy, run and
 * effective-coordinate fields stay outside this boundary.
 */
import type { CandidateWindow } from '../../generated/types.gen'

/** Evidence fields of a candidate window, as presented in its explanation. */
export type CandidateEvidence = Pick<
  CandidateWindow, 'indicators' | 'limitingCondition' | 'snowAbsences' | 'snowReadings' | 'warnings'
>

type Fields = Record<string, unknown>

// Go serializes UTC instants this way; seconds may carry a fraction.
const UTC_INSTANT = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/
const UTC_DATE = /^\d{4}-\d{2}-\d{2}$/
/** Scored indicators, in the contract's fixed order. */
const INDICATOR_ORDER = ['precipitation', 'wind', 'temperature', 'daylight'] as const
const WINDOW_CATEGORIES = new Set(['favorable', 'mixed', 'unfavorable', 'incomplete'])
const KNOWN_CATEGORIES = new Set(['favorable', 'mixed', 'unfavorable'])
const ABSENCE_CAUSES = new Set([
  'missing', 'source_absent', 'target_error', 'normalization_rejected', 'unprocessed', 'attempt_failed', 'not_attempted',
])

function isObject(value: unknown): value is Fields {
  return typeof value === 'object' && value !== null
}

function isFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

/** Returns the epoch milliseconds of a real UTC calendar instant, or undefined. */
export function utcInstantMs(value: unknown): number | undefined {
  if (typeof value !== 'string' || !UTC_INSTANT.test(value)) {
    return undefined
  }
  const ms = Date.parse(value)
  // Date.parse rolls impossible days over; the round trip rejects them.
  if (!Number.isFinite(ms) || new Date(ms).toISOString().slice(0, 10) !== value.slice(0, 10)) {
    return undefined
  }
  return ms
}

function isUtcDate(value: unknown): boolean {
  return typeof value === 'string' && UTC_DATE.test(value) && utcInstantMs(`${value}T00:00:00Z`) !== undefined
}

function isPointOrder(value: unknown): boolean {
  return Number.isInteger(value) && (value as number) >= 1 && (value as number) <= 5
}

/** A point and real UTC instant, shared by observations, absences, readings and warnings. */
function isPointInstant(value: Fields): boolean {
  return isPointOrder(value.pointOrder) && utcInstantMs(value.instant) !== undefined
}

function hasObservationValue(value: Fields): boolean {
  switch (value.indicator) {
    case 'daylight':
      return utcInstantMs(value.sunrise) !== undefined && utcInstantMs(value.sunset) !== undefined
    case 'wind':
      return isFiniteNumber(value.value)
        && (value.windDirectionDegrees === undefined || isFiniteNumber(value.windDirectionDegrees))
    case 'precipitation':
    case 'temperature':
      return isFiniteNumber(value.value)
    default:
      return false
  }
}

function isObservation(value: unknown, indicator?: string): boolean {
  return isObject(value)
    && (indicator === undefined || value.indicator === indicator)
    && typeof value.category === 'string' && KNOWN_CATEGORIES.has(value.category)
    && isPointInstant(value)
    && hasObservationValue(value)
}

/** An absence of the named owner; daylight absences carry a UTC solar date instead of an instant. */
function isAbsence(value: unknown, owner: string): boolean {
  if (!isObject(value) || value.indicator !== owner || typeof value.cause !== 'string' || !ABSENCE_CAUSES.has(value.cause)) {
    return false
  }
  if (owner === 'daylight') {
    return isPointOrder(value.pointOrder) && isUtcDate(value.solarDate)
  }
  return isPointInstant(value)
}

function isArrayOf(value: unknown, item: (entry: unknown) => boolean): boolean {
  return Array.isArray(value) && value.every(item)
}

function isIndicator(value: unknown, name: string): boolean {
  return isObject(value)
    && value.indicator === name
    && typeof value.category === 'string' && WINDOW_CATEGORIES.has(value.category)
    && (value.worstKnown === undefined || (typeof value.worstKnown === 'string' && KNOWN_CATEGORIES.has(value.worstKnown)))
    && (value.worstObservation === undefined || isObservation(value.worstObservation, name))
    && isArrayOf(value.absences, (absence) => isAbsence(absence, name))
}

function hasIndicators(value: unknown): boolean {
  return Array.isArray(value)
    && value.length === INDICATOR_ORDER.length
    && INDICATOR_ORDER.every((name, index) => isIndicator(value[index], name))
}

function isSnowReading(value: unknown): boolean {
  return isObject(value) && isPointInstant(value) && isFiniteNumber(value.levelMeters)
}

function isWarning(value: unknown): boolean {
  return isObject(value)
    && value.code === 'snow_level_near_point'
    && isPointInstant(value)
    && isFiniteNumber(value.lowestLevelMeters)
}

/**
 * Reports whether a candidate's presented evidence has the contract's shape.
 * Whether a principal limit must be present depends on the candidate category
 * and is decided by the caller; a supplied one must be a full observation.
 */
export function isPresentedEvidence(candidate: Fields): candidate is Fields & CandidateEvidence {
  return hasIndicators(candidate.indicators)
    && (candidate.limitingCondition === undefined || isObservation(candidate.limitingCondition))
    && isArrayOf(candidate.snowAbsences, (absence) => isAbsence(absence, 'snow_level'))
    && isArrayOf(candidate.snowReadings, isSnowReading)
    && isArrayOf(candidate.warnings, isWarning)
}
