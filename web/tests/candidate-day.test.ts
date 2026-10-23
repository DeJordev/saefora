import { afterEach, describe, expect, it, vi } from 'vitest'

import { candidateDays, reconcileDay } from '../app/hikingevaluation/candidate-day'

const HOST_TIME_ZONE = process.env.TZ

afterEach(() => {
  process.env.TZ = HOST_TIME_ZONE
})

const window = (start: string, id = start) => ({ start, id })

describe('candidateDays', () => {
  it('groups unordered candidates by Europe/Madrid start date in chronological order', () => {
    const lateFirstDay = window('2026-10-04T15:00:00Z')
    const secondDay = window('2026-10-05T08:00:00Z')
    const earlyFirstDay = window('2026-10-04T08:00:00Z')

    expect(candidateDays([lateFirstDay, secondDay, earlyFirstDay])).toEqual([
      { date: '2026-10-04', candidates: [earlyFirstDay, lateFirstDay] },
      { date: '2026-10-05', candidates: [secondDay] },
    ])
  })

  it('groups by local start date when the UTC date differs', () => {
    const lateUtcEvening = window('2026-07-10T22:00:00Z')

    expect(candidateDays([lateUtcEvening])).toEqual([{ date: '2026-07-11', candidates: [lateUtcEvening] }])
  })

  it('groups by start date, never by a later end date', () => {
    const crossesMidnight = { start: '2026-07-10T20:00:00Z', end: '2026-07-11T00:00:00Z' }

    expect(candidateDays([crossesMidnight])).toEqual([{ date: '2026-07-10', candidates: [crossesMidnight] }])
  })

  it('keeps date gaps as gaps without inventing intermediate days', () => {
    const days = candidateDays([window('2026-10-04T08:00:00Z'), window('2026-10-07T08:00:00Z')])

    expect(days.map((day) => day.date)).toEqual(['2026-10-04', '2026-10-07'])
  })

  it('retains every candidate exactly once, including equal starts and every category', () => {
    const supplied = [
      { start: '2026-10-04T08:00:00Z', category: 'favorable' },
      { start: '2026-10-04T08:00:00Z', category: 'incomplete' },
      { start: '2026-10-04T09:00:00Z', category: 'mixed' },
      { start: '2026-10-05T09:00:00Z', category: 'unfavorable' },
    ]

    const grouped = candidateDays(supplied).flatMap((day) => day.candidates)

    expect(grouped).toHaveLength(supplied.length)
    expect(new Set(grouped)).toEqual(new Set(supplied))
    expect(grouped.slice(0, 2)).toEqual([supplied[0], supplied[1]])
  })

  it('returns no days for no candidates', () => {
    expect(candidateDays([])).toEqual([])
  })

  it('omits the skipped spring hour and keeps real instants in order', () => {
    const beforeChange = window('2026-03-29T00:00:00Z')
    const afterChange = window('2026-03-29T01:00:00Z')

    expect(candidateDays([afterChange, beforeChange])).toEqual([
      { date: '2026-03-29', candidates: [beforeChange, afterChange] },
    ])
  })

  it('keeps both repeated autumn hours as distinct instants on one local date', () => {
    const summerTwo = window('2026-10-25T00:00:00Z')
    const winterTwo = window('2026-10-25T01:00:00Z')

    expect(candidateDays([winterTwo, summerTwo])).toEqual([
      { date: '2026-10-25', candidates: [summerTwo, winterTwo] },
    ])
  })

  it.each(['UTC', 'America/New_York', 'Pacific/Kiritimati'])(
    'groups the same way on a %s host',
    async (hostTimeZone) => {
      process.env.TZ = hostTimeZone
      vi.resetModules()
      const onHost = await import('../app/hikingevaluation/candidate-day')
      const lateUtcEvening = window('2026-07-10T22:00:00Z')
      const morning = window('2026-07-10T08:00:00Z')

      expect(onHost.candidateDays([lateUtcEvening, morning])).toEqual([
        { date: '2026-07-10', candidates: [morning] },
        { date: '2026-07-11', candidates: [lateUtcEvening] },
      ])
    },
  )
})

describe('reconcileDay', () => {
  const days = [{ date: '2026-10-04' }, { date: '2026-10-05' }]

  it('selects the first available day initially without a disappearance notice', () => {
    expect(reconcileDay(days, undefined)).toEqual({ date: '2026-10-04', previousDateUnavailable: false })
  })

  it('retains a selected day that is still available', () => {
    expect(reconcileDay(days, '2026-10-05')).toEqual({ date: '2026-10-05', previousDateUnavailable: false })
  })

  it('falls back to the first available day when the selected day disappears', () => {
    expect(reconcileDay(days, '2026-10-03')).toEqual({ date: '2026-10-04', previousDateUnavailable: true })
  })

  it('keeps the selected day internally while there are no days', () => {
    expect(reconcileDay([], '2026-10-05')).toEqual({ date: '2026-10-05', previousDateUnavailable: false })
    expect(reconcileDay([], undefined)).toEqual({ date: undefined, previousDateUnavailable: false })
  })
})
