/**
 * Parses the WGS 84 decimal-degree text a visitor types into one coordinate
 * field. The grammar is deliberately narrow: an optional minus, one to three
 * integer digits and an optional comma or period followed by one to fifteen
 * fractional digits, which also bounds the trimmed text to twenty characters.
 * Axes are never swapped and signs never corrected: a value is only accepted
 * or rejected for the axis it was typed in. Errors are identifiers; the
 * component owns their visitor-facing text.
 */
import type { Coordinate } from '../../generated/types.gen'

export type CoordinateAxis = 'latitude' | 'longitude'

/** Why a field was rejected: nothing typed, outside the grammar, or outside the axis range. */
export type CoordinateFieldError = 'empty' | 'malformed' | 'out_of_range'

export type CoordinateFieldResult =
  | { ok: true, value: number }
  | { ok: false, error: CoordinateFieldError }

export type CoordinateResult =
  | { ok: true, coordinate: Coordinate }
  | { ok: false, errors: Partial<Record<CoordinateAxis, CoordinateFieldError>> }

const DECIMAL_DEGREES = /^-?(\d{1,3})(?:[.,](\d{1,15}))?$/
const AXIS_LIMIT: Record<CoordinateAxis, number> = { latitude: 90, longitude: 180 }

/** Parses one field for its axis, accepting both range ends. */
export function parseCoordinateField(text: string, axis: CoordinateAxis): CoordinateFieldResult {
  const trimmed = text.trim()
  if (trimmed === '') {
    return { ok: false, error: 'empty' }
  }
  const parts = DECIMAL_DEGREES.exec(trimmed)
  if (parts === null) {
    return { ok: false, error: 'malformed' }
  }
  if (exceedsLimit(parts[1]!, parts[2] ?? '', AXIS_LIMIT[axis])) {
    return { ok: false, error: 'out_of_range' }
  }
  return { ok: true, value: Number(trimmed.replace(',', '.')) }
}

// Compares the typed digits, not the parsed double: 90,000000000000001
// rounds to exactly 90 but is outside the latitude range.
function exceedsLimit(integer: string, fraction: string, limit: number): boolean {
  const whole = Number(integer)
  return whole > limit || (whole === limit && /[1-9]/.test(fraction))
}

/** Parses both fields, reporting every invalid one. */
export function parseCoordinate(latitudeText: string, longitudeText: string): CoordinateResult {
  const latitude = parseCoordinateField(latitudeText, 'latitude')
  const longitude = parseCoordinateField(longitudeText, 'longitude')
  if (latitude.ok && longitude.ok) {
    return { ok: true, coordinate: { latitude: latitude.value, longitude: longitude.value } }
  }
  const errors: Partial<Record<CoordinateAxis, CoordinateFieldError>> = {}
  if (!latitude.ok) {
    errors.latitude = latitude.error
  }
  if (!longitude.ok) {
    errors.longitude = longitude.error
  }
  return { ok: false, errors }
}
