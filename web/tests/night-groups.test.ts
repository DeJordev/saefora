import { describe, expect, it } from 'vitest'

import { candidateRow, type CandidateRow } from '../app/hikingevaluation/candidate-row'
import {
  groupNightRows,
  initialExpandedNightGroups,
  isNightRow,
  nightGroupForSelection,
} from '../app/hikingevaluation/night-groups'
import type { CandidateWindow, ConditionIndicator } from '../generated/types.gen'

function daylightIndicator(category: ConditionIndicator['category']): ConditionIndicator {
  return { indicator: 'daylight', category, absences: [] }
}

function makeRow(
  key: string,
  startHourUtc: number,
  daylight: ConditionIndicator['category'] | 'none',
  day = '2026-12-04',
): CandidateRow {
  const startMs = Date.parse(`${day}T00:00:00Z`) + startHourUtc * 3_600_000
  const start = new Date(startMs).toISOString().replace('.000Z', 'Z')
  const end = new Date(startMs + 2 * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators: ConditionIndicator[] = daylight === 'none'
    ? []
    : [
        { indicator: 'precipitation', category: 'favorable', absences: [] },
        { indicator: 'wind', category: 'favorable', absences: [] },
        { indicator: 'temperature', category: 'favorable', absences: [] },
        daylightIndicator(daylight),
      ]
  const window: CandidateWindow = {
    start,
    end,
    category: daylight === 'unfavorable' ? 'unfavorable' : 'favorable',
    indicators,
    snowReadings: [],
    snowAbsences: [],
    warnings: [],
  }
  return candidateRow(window, 'gl', key)
}

describe('isNightRow', () => {
  it('returns true only when the daylight indicator is unfavorable', () => {
    expect(isNightRow(makeRow('n', 0, 'unfavorable'))).toBe(true)
    expect(isNightRow(makeRow('f', 9, 'favorable'))).toBe(false)
    expect(isNightRow(makeRow('m', 16, 'mixed'))).toBe(false)
    expect(isNightRow(makeRow('i', 18, 'incomplete'))).toBe(false)
    expect(isNightRow(makeRow('empty', 10, 'none'))).toBe(false)
  })
})

describe('groupNightRows', () => {
  it('returns an empty list for empty input', () => {
    expect(groupNightRows([])).toEqual([])
  })

  it('keeps an isolated night row ungrouped and groups runs of two or more contiguous night rows', () => {
    const rows = [
      makeRow('n1', 0, 'unfavorable'),
      makeRow('n2', 1, 'unfavorable'),
      makeRow('d1', 9, 'favorable'),
      makeRow('solo', 15, 'unfavorable'),
      makeRow('d2', 16, 'mixed'),
      makeRow('e1', 18, 'unfavorable'),
      makeRow('e2', 19, 'unfavorable'),
      makeRow('e3', 20, 'unfavorable'),
    ]

    const entries = groupNightRows(rows)

    expect(entries).toHaveLength(5)
    expect(entries[0]).toMatchObject({
      kind: 'night-group',
      id: 'night-n1-n2',
      rows: [rows[0], rows[1]],
      start: rows[0]!.start,
      end: rows[1]!.end,
      endsOnLaterDate: rows[1]!.endsOnLaterDate,
    })
    expect(entries[1]).toEqual({ kind: 'row', row: rows[2] })
    expect(entries[2]).toEqual({ kind: 'row', row: rows[3] })
    expect(entries[3]).toEqual({ kind: 'row', row: rows[4] })
    expect(entries[4]).toMatchObject({
      kind: 'night-group',
      id: 'night-e1-e3',
      rows: [rows[5], rows[6], rows[7]],
      start: rows[5]!.start,
      end: rows[7]!.end,
      endsOnLaterDate: rows[7]!.endsOnLaterDate,
    })
  })
})

describe('initialExpandedNightGroups and nightGroupForSelection', () => {
  it('collapses night groups by default when daytime rows exist and selection is outside', () => {
    const entries = groupNightRows([
      makeRow('n1', 0, 'unfavorable'),
      makeRow('n2', 1, 'unfavorable'),
      makeRow('d1', 9, 'favorable'),
    ])

    expect(initialExpandedNightGroups(entries, 'd1')).toEqual(new Set())
    expect(nightGroupForSelection(entries, 'd1')).toBeUndefined()
    expect(nightGroupForSelection(entries, 'missing')).toBeUndefined()
  })

  it('expands the night group containing the active selection', () => {
    const entries = groupNightRows([
      makeRow('n1', 0, 'unfavorable'),
      makeRow('n2', 1, 'unfavorable'),
      makeRow('d1', 9, 'favorable'),
      makeRow('e1', 18, 'unfavorable'),
      makeRow('e2', 19, 'unfavorable'),
    ])

    expect(nightGroupForSelection(entries, 'n2')).toBe('night-n1-n2')
    expect(initialExpandedNightGroups(entries, 'e1')).toEqual(new Set(['night-e1-e2']))
  })

  it('expands the single night group automatically when every row in the day is dark', () => {
    const entries = groupNightRows([
      makeRow('n1', 0, 'unfavorable'),
      makeRow('n2', 1, 'unfavorable'),
      makeRow('n3', 2, 'unfavorable'),
    ])

    expect(initialExpandedNightGroups(entries, undefined)).toEqual(new Set(['night-n1-n3']))
  })
})
