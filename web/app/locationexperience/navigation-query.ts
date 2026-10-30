/**
 * Shareable selection of a location consultation in the URL fragment: `lat`,
 * `lon`, `durationHours` and `date`. A fragment never reaches a server or a
 * Referer; the locale stays in the path.
 *
 * Recognition judges each documented field on its own, and a repeated, empty
 * or valueless one is malformed. The coordinate pair is indivisible: a missing
 * or invalid axis rejects the point, and a date without a point is dropped.
 * Every decision is pure; the caller owns reading the hash, consulting and
 * replacing history. A repair or an address write keeps unrelated entries
 * exactly as written and places the owned fields first in their canonical
 * order; a shared fragment carries only owned fields.
 */
import type { Coordinate, LocationDurationHours } from '../../generated/types.gen'

/** Why a link was corrected, in the order corrections are reported. */
export type LinkCorrection = 'coordinate_invalid' | 'duration_invalid' | 'date_invalid' | 'date_without_point'

/** What a link opens and, when it needed corrections, the fragment that repairs it. */
export type LocationLinkRecognition = {
  /** The point to consult at once; absent on a plain visit or after rejecting the point. */
  coordinate: Coordinate | undefined
  /** The linked duration, or 2 when absent or malformed. */
  durationHours: LocationDurationHours
  /**
   * A real YYYY-MM-DD Europe/Madrid start day, kept only with a point. Its
   * availability is unknown until an accepted evaluation establishes it.
   */
  date: string | undefined
  corrections: LinkCorrection[]
  /** The fragment for a history replace, '' to drop it; undefined when nothing needs repair. */
  repairedHash: string | undefined
}

/**
 * A confirmed selection to write into a fragment. When shared, `date` is the
 * displayed day; in the address it is only an explicitly chosen day.
 */
export type SharedSelection = {
  coordinate: Coordinate
  durationHours: LocationDurationHours
  date?: string
}

type OwnedFields = {
  coordinate?: Coordinate
  durationHours?: LocationDurationHours
  date?: string
}

const OWNED_KEYS: readonly string[] = ['lat', 'lon', 'durationHours', 'date']
const DEFAULT_DURATION_HOURS: LocationDurationHours = 2
const DURATIONS: readonly LocationDurationHours[] = [2, 4, 6]
const AXIS_DEGREES = /^-?(\d{1,3})(?:\.(\d{1,15}))?$/
const ISO_DATE = /^(\d{4})-(\d{2})-(\d{2})$/
// Below 1e21 String() only uses exponents for tiny magnitudes, as in 1e-7.
const NEGATIVE_EXPONENT = /^(-?)(\d)(?:\.(\d+))?e-(\d+)$/

/** Recognizes a `location.hash` and decides its corrections and repair. */
export function recognizeLocationLink(hash: string): LocationLinkRecognition {
  const entries = fragmentEntries(hash)
  // A leading `&` stops URLSearchParams from stripping `?` from an entry key.
  const params = new URLSearchParams(`&${entries.join('&')}`)
  const point = recognizePoint(single(params, 'lat'), single(params, 'lon'))
  const duration = recognized(single(params, 'durationHours'), parseDuration)
  const linkedDate = recognized(single(params, 'date'), parseDate)
  const coordinate = point.value
  const date = coordinate === undefined ? undefined : linkedDate.value
  const durationHours = duration.value ?? DEFAULT_DURATION_HOURS

  const corrections: LinkCorrection[] = []
  if (point.rejected) {
    corrections.push('coordinate_invalid')
  }
  if (duration.rejected) {
    corrections.push('duration_invalid')
  }
  if (linkedDate.rejected) {
    corrections.push('date_invalid')
  } else if (linkedDate.value !== undefined && coordinate === undefined) {
    corrections.push('date_without_point')
  }

  const repaired: OwnedFields = { coordinate, durationHours: duration.present ? durationHours : undefined, date }
  return {
    coordinate,
    durationHours,
    date,
    corrections,
    repairedHash: corrections.length === 0 ? undefined : joinFragment([...ownedEntries(repaired), ...unrelatedEntries(entries)]),
  }
}

/** The fragment without its date, every other entry kept as written. */
export function hashWithoutDate(hash: string): string {
  return joinFragment(fragmentEntries(hash).filter((entry) => entryKey(entry) !== 'date'))
}

/**
 * The address fragment for a confirmed selection: owned fields replaced
 * canonically, including any repeated or malformed ones, and unrelated
 * entries kept as written. A selection without `date` removes it.
 */
export function addressLocationHash(hash: string, selection: SharedSelection): string {
  return joinFragment([...ownedEntries(selection), ...unrelatedEntries(fragmentEntries(hash))])
}

/** The clean fragment that shares a confirmed selection, without unrelated entries. */
export function sharedLocationHash(selection: SharedSelection): string {
  return joinFragment(ownedEntries(selection))
}

function fragmentEntries(hash: string): string[] {
  return hash.replace(/^#/, '').split('&').filter((entry) => entry !== '')
}

function entryKey(entry: string): string | undefined {
  return new URLSearchParams(`&${entry}`).keys().next().value
}

function unrelatedEntries(entries: readonly string[]): string[] {
  return entries.filter((entry) => !OWNED_KEYS.includes(entryKey(entry) ?? ''))
}

function joinFragment(entries: readonly string[]): string {
  return entries.length === 0 ? '' : `#${entries.join('&')}`
}

function ownedEntries({ coordinate, durationHours, date }: OwnedFields): string[] {
  const entries: string[] = []
  if (coordinate !== undefined) {
    entries.push(`lat=${plainDecimal(coordinate.latitude)}`, `lon=${plainDecimal(coordinate.longitude)}`)
  }
  if (durationHours !== undefined) {
    entries.push(`durationHours=${durationHours}`)
  }
  if (date !== undefined) {
    entries.push(`date=${date}`)
  }
  return entries
}

/**
 * The shortest round-trip decimal for a coordinate axis, with tiny magnitudes
 * expanded instead of written with an exponent, which the coordinate and
 * fragment grammars reject.
 */
export function plainDecimal(value: number): string {
  const text = String(value)
  const parts = NEGATIVE_EXPONENT.exec(text)
  if (parts === null) {
    return text
  }
  const [, sign, lead, rest = '', power] = parts
  return `${sign}0.${'0'.repeat(Number(power) - 1)}${lead}${rest}`
}

type Recognized<T> = {
  value: T | undefined
  present: boolean
  rejected: boolean
}

// Absent is undefined; a repeated or valueless key yields '', which no owned grammar accepts.
function single(params: URLSearchParams, key: string): string | undefined {
  const values = params.getAll(key)
  if (values.length === 0) {
    return undefined
  }
  return values.length === 1 ? values[0] : ''
}

function recognized<T>(raw: string | undefined, parse: (text: string) => T | undefined): Recognized<T> {
  const value = raw === undefined ? undefined : parse(raw)
  return { value, present: raw !== undefined, rejected: raw !== undefined && value === undefined }
}

// Either axis makes the point present; both must be valid to accept it.
function recognizePoint(lat: string | undefined, lon: string | undefined): Recognized<Coordinate> {
  const present = lat !== undefined || lon !== undefined
  const latitude = lat === undefined ? undefined : parseAxis(lat, 90)
  const longitude = lon === undefined ? undefined : parseAxis(lon, 180)
  const value = latitude === undefined || longitude === undefined ? undefined : { latitude, longitude }
  return { value, present, rejected: present && value === undefined }
}

// Compares the written digits, not the parsed double: 90.000000000000001
// rounds to exactly 90 but is outside the latitude range.
function parseAxis(text: string, limit: number): number | undefined {
  const parts = AXIS_DEGREES.exec(text)
  if (parts === null) {
    return undefined
  }
  const whole = Number(parts[1])
  const exceeds = whole > limit || (whole === limit && /[1-9]/.test(parts[2] ?? ''))
  return exceeds ? undefined : Number(text)
}

function parseDuration(text: string): LocationDurationHours | undefined {
  return DURATIONS.find((hours) => String(hours) === text)
}

function parseDate(text: string): string | undefined {
  const match = ISO_DATE.exec(text)
  if (match === null) {
    return undefined
  }
  const [year, month, day] = [Number(match[1]), Number(match[2]), Number(match[3])]
  // setUTCFullYear, unlike Date.UTC, does not map years 0–99 to 1900–1999.
  const calendar = new Date(0)
  calendar.setUTCFullYear(year, month - 1, day)
  // An overflowing day or month rolls over, so only a real date reads back unchanged.
  return calendar.toISOString().slice(0, 10) === text ? text : undefined
}
