/**
 * Europe/Madrid day grouping of candidate windows and reconciliation of the
 * selected day. A day exists only when at least one candidate starts on it,
 * so no date outside the supplied horizon or between two supplied dates is
 * invented. Grouping changes presentation only: every candidate stays
 * separate, in start order, exactly once.
 */
import { chronologicalCandidates, localInstant } from './candidate-time'

/** The candidates that start on one Europe/Madrid date. */
export type CandidateDay<T> = {
  /** Local start date, YYYY-MM-DD. */
  date: string
  candidates: T[]
}

/** The day to present and whether a previously selected day disappeared. */
export type DaySelection = {
  /** Selected local date; undefined only before any day has been available. */
  date: string | undefined
  /** The retained date has no candidates in the current evaluation. */
  previousDateUnavailable: boolean
}

/** Groups candidates by local start date, never by UTC date or end date; days are in date order. */
export function candidateDays<T extends { start: string }>(candidates: readonly T[]): CandidateDay<T>[] {
  const days: CandidateDay<T>[] = []
  for (const candidate of chronologicalCandidates(candidates)) {
    const date = localInstant(candidate.start).date
    const last = days.at(-1)
    if (last?.date === date) {
      last.candidates.push(candidate)
    } else {
      days.push({ date, candidates: [candidate] })
    }
  }
  return days
}

/**
 * Chooses the day to present: the retained date while it still has
 * candidates, otherwise the first available day. Without days the retained
 * date is kept, so a later evaluation of the same route or point applies the
 * same rule. Only a retained date that disappeared reports it; the initial
 * default does not.
 */
export function reconcileDay(days: readonly { date: string }[], retained: string | undefined): DaySelection {
  const first = days[0]
  if (first === undefined || days.some((day) => day.date === retained)) {
    return { date: retained, previousDateUnavailable: false }
  }
  return { date: first.date, previousDateUnavailable: retained !== undefined }
}
