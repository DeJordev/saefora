/**
 * Pure grouping of contiguous dark candidate rows (`daylight = unfavorable`)
 * for compact rendering in `CandidateMasterDetail.vue` and `WindowTimeline.vue`.
 * Never hides, filters or re-evaluates candidates: grouped rows stay available
 * by expanding their block and remain visible automatically when selected or
 * when an entire shown day lacks usable daylight.
 */
import type { CandidateRow } from './candidate-row'
import type { LocalInstant } from './candidate-time'

/** A single candidate row displayed directly. */
export interface SingleCandidateEntry {
  kind: 'row'
  row: CandidateRow
}

/** Two or more contiguous candidate rows whose daylight indicator is unfavorable. */
export interface NightGroupEntry {
  kind: 'night-group'
  id: string
  rows: CandidateRow[]
  start: LocalInstant
  end: LocalInstant
  endsOnLaterDate: boolean
}

/** One item in the grouped candidate list or timeline. */
export type CandidateEntry = SingleCandidateEntry | NightGroupEntry

/** Reports whether a candidate row has an unfavorable daylight indicator. */
export function isNightRow(row: CandidateRow): boolean {
  return row.window.indicators.some(
    (indicator) => indicator.indicator === 'daylight' && indicator.category === 'unfavorable',
  )
}

function flushRun(run: CandidateRow[], entries: CandidateEntry[]): void {
  if (run.length === 0) {
    return
  }
  if (run.length === 1) {
    entries.push({ kind: 'row', row: run[0]! })
    return
  }
  const first = run[0]!
  const last = run.at(-1)!
  entries.push({
    kind: 'night-group',
    id: `night-${first.key}-${last.key}`,
    rows: [...run],
    start: first.start,
    end: last.end,
    endsOnLaterDate: last.endsOnLaterDate,
  })
}

/**
 * Groups contiguous runs of at least two night rows while keeping isolated
 * night rows and all other rows individual, preserving input order.
 */
export function groupNightRows(rows: readonly CandidateRow[]): CandidateEntry[] {
  const entries: CandidateEntry[] = []
  let run: CandidateRow[] = []
  for (const row of rows) {
    if (isNightRow(row)) {
      run.push(row)
      continue
    }
    flushRun(run, entries)
    run = []
    entries.push({ kind: 'row', row })
  }
  flushRun(run, entries)
  return entries
}

/** Returns the night group id containing `selectedKey`, if any. */
export function nightGroupForSelection(
  entries: readonly CandidateEntry[],
  selectedKey: string | undefined,
): string | undefined {
  if (selectedKey === undefined) {
    return undefined
  }
  for (const entry of entries) {
    if (entry.kind === 'night-group' && entry.rows.some((row) => row.key === selectedKey)) {
      return entry.id
    }
  }
  return undefined
}

/**
 * Returns the night groups expanded by default: the sole group when every row
 * in the day is dark, or the group containing `selectedKey`.
 */
export function initialExpandedNightGroups(
  entries: readonly CandidateEntry[],
  selectedKey: string | undefined,
): Set<string> {
  const expanded = new Set<string>()
  if (entries.length === 1 && entries[0]!.kind === 'night-group') {
    expanded.add(entries[0]!.id)
    return expanded
  }
  const activeGroup = nightGroupForSelection(entries, selectedKey)
  if (activeGroup !== undefined) {
    expanded.add(activeGroup)
  }
  return expanded
}
