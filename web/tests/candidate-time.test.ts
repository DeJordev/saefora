import { afterEach, describe, expect, it, vi } from 'vitest'

import {
  candidateTime,
  chronologicalCandidates,
  localDateLabel,
  localInstant,
} from '../app/hikingevaluation/candidate-time'

const HOST_TIME_ZONE = process.env.TZ

afterEach(() => {
  process.env.TZ = HOST_TIME_ZONE
})

// Formatters are built at import, so each host zone needs a fresh module.
async function importOnHost(hostTimeZone: string) {
  process.env.TZ = hostTimeZone
  vi.resetModules()
  return import('../app/hikingevaluation/candidate-time')
}

describe('localInstant', () => {
  it.each(['UTC', 'America/New_York', 'Pacific/Kiritimati'])(
    'reads Europe/Madrid wall time on a %s host',
    async (hostTimeZone) => {
      const onHost = await importOnHost(hostTimeZone)

      expect(onHost.localInstant('2026-10-04T08:00:00Z')).toEqual({
        instant: '2026-10-04T08:00:00Z', date: '2026-10-04', time: '10:00', utcOffset: '+02:00',
      })
    },
  )

  it('uses the winter offset outside summer time', () => {
    expect(localInstant('2026-01-15T08:00:00Z')).toEqual({
      instant: '2026-01-15T08:00:00Z', date: '2026-01-15', time: '09:00', utcOffset: '+01:00',
    })
  })

  it('jumps over the skipped spring hour without inventing it', () => {
    expect([localInstant('2026-03-29T00:00:00Z'), localInstant('2026-03-29T01:00:00Z')]).toMatchObject([
      { time: '01:00', utcOffset: '+01:00' },
      { time: '03:00', utcOffset: '+02:00' },
    ])
  })

  it('distinguishes the repeated autumn hour by its offset', () => {
    expect([localInstant('2026-10-25T00:00:00Z'), localInstant('2026-10-25T01:00:00Z')]).toMatchObject([
      { date: '2026-10-25', time: '02:00', utcOffset: '+02:00' },
      { date: '2026-10-25', time: '02:00', utcOffset: '+01:00' },
    ])
  })

  it('places a late UTC evening on the next local date', () => {
    expect(localInstant('2026-07-10T22:30:00Z')).toMatchObject({ date: '2026-07-11', time: '00:30' })
  })
})

describe('candidateTime', () => {
  it('keeps a same-day window on one local date', () => {
    expect(candidateTime({ start: '2026-10-04T08:00:00Z', end: '2026-10-04T12:00:00Z' })).toEqual({
      start: { instant: '2026-10-04T08:00:00Z', date: '2026-10-04', time: '10:00', utcOffset: '+02:00' },
      end: { instant: '2026-10-04T12:00:00Z', date: '2026-10-04', time: '14:00', utcOffset: '+02:00' },
      endsOnLaterDate: false,
    })
  })

  it('marks a window that crosses local midnight', () => {
    const time = candidateTime({ start: '2026-07-10T20:00:00Z', end: '2026-07-11T00:00:00Z' })

    expect(time).toMatchObject({ start: { date: '2026-07-10', time: '22:00' }, end: { date: '2026-07-11', time: '02:00' } })
    expect(time.endsOnLaterDate).toBe(true)
  })

  it('marks a window ending exactly at local midnight', () => {
    const time = candidateTime({ start: '2026-07-10T18:00:00Z', end: '2026-07-10T22:00:00Z' })

    expect(time.end).toMatchObject({ date: '2026-07-11', time: '00:00' })
    expect(time.endsOnLaterDate).toBe(true)
  })

  it('keeps a window across the autumn change in real elapsed time', () => {
    const time = candidateTime({ start: '2026-10-25T00:00:00Z', end: '2026-10-25T02:00:00Z' })

    expect(time).toMatchObject({
      start: { time: '02:00', utcOffset: '+02:00' },
      end: { time: '03:00', utcOffset: '+01:00' },
      endsOnLaterDate: false,
    })
  })
})

describe('chronologicalCandidates', () => {
  it('orders by start instant without merging or mutating', () => {
    const late = { start: '2026-10-25T01:00:00Z', id: 'late' }
    const early = { start: '2026-10-25T00:00:00Z', id: 'early' }
    const repeated = { start: '2026-10-25T00:00:00Z', id: 'repeated' }
    const supplied = [late, early, repeated]

    expect(chronologicalCandidates(supplied)).toEqual([early, repeated, late])
    expect(supplied).toEqual([late, early, repeated])
  })
})

describe('localDateLabel', () => {
  it.each([
    ['gl', 'luns, 5/10/2026'],
    ['es', 'lunes, 5/10/2026'],
  ] as const)('names the Europe/Madrid date in %s on a New York host', async (locale, label) => {
    const onHost = await importOnHost('America/New_York')

    expect(onHost.localDateLabel('2026-10-04T22:30:00Z', locale)).toBe(label)
  })

  it.each([
    ['2026-10-25T10:00:00Z', 'gl', 'domingo, 25/10/2026'],
    ['2026-10-28T10:00:00Z', 'gl', 'mércores, 28/10/2026'],
    ['2026-10-29T10:00:00Z', 'gl', 'xoves, 29/10/2026'],
    ['2026-10-30T10:00:00Z', 'gl', 'venres, 30/10/2026'],
    ['2026-10-28T10:00:00Z', 'es', 'miércoles, 28/10/2026'],
  ] as const)('takes the weekday of %s from %s interface resources', (instant, locale, label) => {
    expect(localDateLabel(instant, locale)).toBe(label)
  })
})
