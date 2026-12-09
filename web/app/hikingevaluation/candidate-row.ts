/**
 * Presentation rows of the candidate windows of one shown day, shared by the
 * route and location Master-Detail views. A row keeps compact Europe/Madrid
 * wall times for the one-line list, while its dated label, with UTC offsets,
 * names the window in the detail panel. The day's offset is stated once; on a
 * day with two offsets the compact times keep theirs, since around the autumn
 * change only the offset tells two equal wall times apart.
 *
 * Selection prefers the first favourable window and otherwise the first of
 * the day; it only chooses which supplied window is detailed and never ranks,
 * filters or hides candidates.
 */
import type { CandidateWindow } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { candidateTime, localDateLabel, type LocalInstant } from './candidate-time'

/** One candidate window of the shown day with its local labels. */
export type CandidateRow = {
  /** Distinct among the shown rows; a new key starts a new selection. */
  key: string
  window: CandidateWindow
  start: LocalInstant
  end: LocalInstant
  /** The end falls on a later local date than the start. */
  endsOnLaterDate: boolean
  /** Dated local start and end with UTC offsets, naming the window. */
  label: string
}

const clock = (local: LocalInstant) => `${local.time} (UTC${local.utcOffset})`

/** Prepares one candidate row; `key` must stay distinct among the shown rows. */
export function candidateRow(window: CandidateWindow, locale: Locale, key: string): CandidateRow {
  const { start, end, endsOnLaterDate } = candidateTime(window)
  const dated = (local: LocalInstant) => `${localDateLabel(local.instant, locale)}, ${clock(local)}`
  const label = `${dated(start)} – ${endsOnLaterDate ? dated(end) : clock(end)}`
  return { key, window, start, end, endsOnLaterDate, label }
}

/** The distinct UTC offsets of the shown day's windows, in order of appearance. */
export function dayZone(rows: readonly CandidateRow[]): string {
  const offsets = new Set(rows.flatMap((row) => [row.start.utcOffset, row.end.utcOffset]))
  return [...offsets].map((offset) => `UTC${offset}`).join(' / ')
}

/** Compact local time of a row, with its offset only when the shown day has several. */
export function compactTime(local: LocalInstant, rows: readonly CandidateRow[]): string {
  return dayZone(rows).includes('/') ? clock(local) : local.time
}

/** Keeps a selection still shown; otherwise the first favourable window, or the first window. */
export function reconcileSelection(rows: readonly CandidateRow[], current: string | undefined): string | undefined {
  if (rows.some((row) => row.key === current)) {
    return current
  }
  return (rows.find((row) => row.window.category === 'favorable') ?? rows[0])?.key
}
