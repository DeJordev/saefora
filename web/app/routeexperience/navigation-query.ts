/**
 * Shareable navigation state in public URLs: catalogue filters (`bbox`,
 * `maxDurationMinutes`) and the selected Europe/Madrid day of a route detail
 * (`date`). Locale and route identity stay in the path.
 *
 * Recognition mirrors the public API's accepted shapes without widening them:
 * each documented parameter is judged on its own, so a malformed one never
 * discards a valid neighbour. A repeated, empty or valueless documented key is
 * malformed. Unknown keys never become state; serialization writes only the
 * documented keys and preserves every unrelated parameter untouched.
 */
import type { Locale } from '../i18n/messages'

/** Supported maximum intended durations, in minutes, offered by the catalogue. */
export const DURATION_LIMITS = [120, 240, 360, 480] as const

/** One supported maximum intended duration. */
export type DurationLimit = typeof DURATION_LIMITS[number]

/** WGS 84 west, south, east, north degrees, as the public API orders them. */
export type Bbox = readonly [number, number, number, number]

/** Applied catalogue filters; an absent filter means the unrestricted default. */
export type CatalogueFilters = {
  bbox?: Bbox
  maxDurationMinutes?: DurationLimit
}

/** A documented catalogue query parameter. */
export type CatalogueParameter = keyof CatalogueFilters

/** A router query: a repeated key yields an array, a valueless key yields null. */
export type QueryInput = Readonly<Record<string, string | null | readonly (string | null)[] | undefined>>

/** A query written back to the router. */
export type QueryOutput = Record<string, string | null | (string | null)[]>

/** Recognized filters and the documented parameters that were present but malformed, in a stable order. */
export type CatalogueRecognition = {
  filters: CatalogueFilters
  rejected: CatalogueParameter[]
}

/** The recognized linked day, and whether a present `date` was malformed. */
export type DateRecognition = {
  /** YYYY-MM-DD real calendar date, interpreted as a Europe/Madrid start date. */
  date: string | undefined
  rejected: boolean
}

const CATALOGUE_PARAMETERS: readonly CatalogueParameter[] = ['bbox', 'maxDurationMinutes']
const DATE_PARAMETER = 'date'
const catalogueBase: Record<Locale, string> = { gl: '/rutas/', es: '/es/rutas/' }

// Decimal numbers only: no sign-less infinity, NaN, hexadecimal or whitespace.
const DECIMAL = /^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$/
const DIGITS = /^\d+$/
const ISO_DATE = /^(\d{4})-(\d{2})-(\d{2})$/

type Parsed<T> = { present: false } | { present: true, value: T | undefined }

/** The catalogue path for a locale: Galician unprefixed, Spanish under /es/. */
export function cataloguePath(locale: Locale): string {
  return catalogueBase[locale]
}

/** The detail path of a route id in a locale, with the id encoded as one segment. */
export function detailPath(locale: Locale, id: string): string {
  return `${catalogueBase[locale]}${encodeURIComponent(id)}/`
}

/** Recognizes each documented catalogue filter independently. */
export function recognizeCatalogueQuery(query: QueryInput): CatalogueRecognition {
  const filters: CatalogueFilters = {}
  const rejected: CatalogueParameter[] = []
  const bbox = parsed(query.bbox, parseBbox)
  if (bbox.present) {
    if (bbox.value === undefined) {
      rejected.push('bbox')
    } else {
      filters.bbox = bbox.value
    }
  }
  const duration = parsed(query.maxDurationMinutes, parseDuration)
  if (duration.present) {
    if (duration.value === undefined) {
      rejected.push('maxDurationMinutes')
    } else {
      filters.maxDurationMinutes = duration.value
    }
  }
  return { filters, rejected }
}

/** The query that shares the applied filters, keeping unrelated parameters. */
export function catalogueLocationQuery(current: QueryInput, filters: CatalogueFilters): QueryOutput {
  const query = unrelated(current, CATALOGUE_PARAMETERS)
  if (filters.bbox !== undefined) {
    query.bbox = filters.bbox.map(String).join(',')
  }
  if (filters.maxDurationMinutes !== undefined) {
    query.maxDurationMinutes = String(filters.maxDurationMinutes)
  }
  return query
}

/** Recognizes the linked day of a route detail. */
export function recognizeDetailDate(query: QueryInput): DateRecognition {
  const date = parsed(query[DATE_PARAMETER], parseDate)
  if (!date.present) {
    return { date: undefined, rejected: false }
  }
  return { date: date.value, rejected: date.value === undefined }
}

/** The query that shares the selected day, keeping unrelated parameters. */
export function detailLocationQuery(current: QueryInput, date: string | undefined): QueryOutput {
  const query = unrelated(current, [DATE_PARAMETER])
  if (date !== undefined) {
    query[DATE_PARAMETER] = date
  }
  return query
}

function parsed<T>(raw: QueryInput[string], parse: (value: string) => T | undefined): Parsed<T> {
  if (raw === undefined) {
    return { present: false }
  }
  return { present: true, value: typeof raw === 'string' ? parse(raw) : undefined }
}

// Mirrors the API's area rule: finite, within coordinate ranges, positive extent.
function parseBbox(value: string): Bbox | undefined {
  const parts = value.split(',')
  if (parts.length !== 4 || !parts.every((part) => DECIMAL.test(part))) {
    return undefined
  }
  const [west, south, east, north] = parts.map(Number) as [number, number, number, number]
  const finite = [west, south, east, north].every(Number.isFinite)
  const inRange = west >= -180 && east <= 180 && south >= -90 && north <= 90
  return finite && inRange && west < east && south < north ? [west, south, east, north] : undefined
}

function parseDuration(value: string): DurationLimit | undefined {
  if (!DIGITS.test(value)) {
    return undefined
  }
  const minutes = Number(value)
  return DURATION_LIMITS.find((limit) => limit === minutes)
}

function parseDate(value: string): string | undefined {
  const match = ISO_DATE.exec(value)
  if (match === null) {
    return undefined
  }
  const [year, month, day] = [Number(match[1]), Number(match[2]), Number(match[3])]
  const calendar = new Date(Date.UTC(year, month - 1, day))
  const real = calendar.getUTCFullYear() === year && calendar.getUTCMonth() === month - 1 && calendar.getUTCDate() === day
  return real ? value : undefined
}

function unrelated(current: QueryInput, owned: readonly string[]): QueryOutput {
  const query: QueryOutput = {}
  for (const [key, value] of Object.entries(current)) {
    if (value !== undefined && !owned.includes(key)) {
      query[key] = typeof value === 'string' || value === null ? value : [...value]
    }
  }
  return query
}
