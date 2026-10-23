/**
 * Local presentation of candidate window instants. Routes are in Galicia, so
 * every instant is shown in Europe/Madrid whatever the browser's time zone.
 * Each local time keeps its source instant and UTC offset: around the autumn
 * change the same wall time occurs twice, and only the offset tells the two
 * instants apart. Candidates are never merged or shifted.
 */
import { messages, type Locale } from '../i18n/messages'
import { formatCalendarDay } from '../i18n/numeric-format'

/** Time zone of every presented route instant. */
export const ROUTE_TIME_ZONE = 'Europe/Madrid'

/** One UTC instant read as Europe/Madrid wall time. */
export type LocalInstant = {
  /** The source UTC instant, for a machine-readable time element. */
  instant: string
  /** Local calendar date, YYYY-MM-DD. */
  date: string
  /** Local 24-hour time, HH:MM. */
  time: string
  /** Local offset from UTC, ±HH:MM. */
  utcOffset: string
}

/** The local start and end of one candidate window. */
export type CandidateTime = {
  start: LocalInstant
  end: LocalInstant
  /** The end falls on a later local date than the start and must name it. */
  endsOnLaterDate: boolean
}

const WALL_CLOCK = new Intl.DateTimeFormat('en-GB', {
  timeZone: ROUTE_TIME_ZONE,
  hourCycle: 'h23',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
})

const pad = (value: number) => String(value).padStart(2, '0')

function formatOffset(minutes: number): string {
  const sign = minutes < 0 ? '-' : '+'
  const magnitude = Math.abs(minutes)
  return `${sign}${pad(Math.floor(magnitude / 60))}:${pad(magnitude % 60)}`
}

/** Reads a UTC instant as Europe/Madrid wall time. */
export function localInstant(instant: string): LocalInstant {
  const ms = Date.parse(instant)
  const parts = Object.fromEntries(WALL_CLOCK.formatToParts(ms).map((part) => [part.type, part.value]))
  const field = (type: Intl.DateTimeFormatPartTypes) => Number(parts[type])
  const wallMs = Date.UTC(field('year'), field('month') - 1, field('day'), field('hour'), field('minute'), field('second'))
  // The wall clock drops milliseconds, so compare it with the whole second.
  const offsetMinutes = Math.round((wallMs - Math.floor(ms / 1000) * 1000) / 60_000)
  return {
    instant,
    date: `${parts.year}-${parts.month}-${parts.day}`,
    time: `${parts.hour}:${parts.minute}`,
    utcOffset: formatOffset(offsetMinutes),
  }
}

/** Reads a candidate window's start and end as Europe/Madrid wall times. */
export function candidateTime(window: { start: string, end: string }): CandidateTime {
  const start = localInstant(window.start)
  const end = localInstant(window.end)
  return { start, end, endsOnLaterDate: end.date > start.date }
}

/** Returns candidates in start order; equal starts keep their supplied order and none is merged. */
export function chronologicalCandidates<T extends { start: string }>(candidates: readonly T[]): T[] {
  return [...candidates].sort((a, b) => Date.parse(a.start) - Date.parse(b.start))
}

/**
 * Names the Europe/Madrid date of an instant in the interface locale. The
 * weekday comes from interface resources and the date is numeric, so a
 * browser without Galician ICU data never falls back to another language.
 */
export function localDateLabel(instant: string, locale: Locale): string {
  const { date } = localInstant(instant)
  const [year, month, day] = date.split('-').map(Number)
  const weekday = new Date(Date.UTC(year!, month! - 1, day!)).getUTCDay()
  return `${messages[locale].calendar.weekdays[weekday]}, ${formatCalendarDay(date, locale)}`
}
