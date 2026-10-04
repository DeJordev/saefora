import { afterEach, describe, expect, it, vi } from 'vitest'

import { contextInstant, forecastContext, runAge } from '../app/routeexperience/forecast-context'
import type { RouteEvaluation } from '../app/routeexperience/route-evaluation'
import type { RouteEvaluationOutcome } from '../generated/types.gen'

const HOST_TIME_ZONE = process.env.TZ

afterEach(() => {
  process.env.TZ = HOST_TIME_ZONE
  vi.useRealTimers()
})

// Formatters are built at import, so each host zone needs a fresh module.
async function importOnHost(hostTimeZone: string) {
  process.env.TZ = hostTimeZone
  vi.resetModules()
  return import('../app/routeexperience/forecast-context')
}

const RUN = {
  model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', runAgeSeconds: 25_920, warnings: [],
}

const EVIDENCE = { policyVersion: 'hiking-2026-09', forecast: RUN, points: [] }

function evaluation(outcome: unknown, consultedAt = '2026-10-04T07:12:00Z'): RouteEvaluation {
  return { durationHours: 4, consultedAt, outcome: outcome as RouteEvaluationOutcome }
}

describe('forecastContext', () => {
  it.each([
    ['ready', { status: 'ready', ...EVIDENCE, candidates: [] }],
    ['no horizon', { status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] }],
    ['insufficient horizon', {
      status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [],
    }],
  ])('presents the consultation and the run of a %s outcome', (_, outcome) => {
    expect(forecastContext(evaluation(outcome))).toEqual({
      consultedAt: '2026-10-04T07:12:00Z',
      run: {
        model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', ageSeconds: 25_920, staleAges: [],
      },
    })
  })

  it.each([
    ['no promoted run', { status: 'no_forecast', reason: 'no_promoted_run' }],
    ['unsupported duration', { status: 'unsupported_duration', maximumDurationHours: 12 }],
    ['temporary failure', { status: 'temporary_failure' }],
  ])('presents only the consultation of a %s outcome', (_, outcome) => {
    expect(forecastContext(evaluation(outcome))).toEqual({ consultedAt: '2026-10-04T07:12:00Z', run: undefined })
  })

  it('keeps each supplied stale-run age apart from the general run age', () => {
    const forecast = { ...RUN, runAgeSeconds: 90_000.5, warnings: [{ code: 'stale_run', ageSeconds: 86_400 }] }

    const context = forecastContext(evaluation({ status: 'ready', ...EVIDENCE, forecast, candidates: [] }))

    expect(context.run?.ageSeconds).toBe(90_000.5)
    expect(context.run?.staleAges).toEqual([86_400])
  })

  it('does not depend on the wall clock', () => {
    const outcome = { status: 'ready', ...EVIDENCE, candidates: [] }
    vi.useFakeTimers({ now: Date.parse('2026-10-04T07:12:00Z') })
    const before = forecastContext(evaluation(outcome))

    vi.setSystemTime(Date.parse('2026-10-05T19:00:00Z'))

    expect(forecastContext(evaluation(outcome))).toEqual(before)
  })
})

describe('contextInstant', () => {
  it.each([
    ['gl', 'domingo, 4/10/2026, 09:12 (UTC+02:00)'],
    ['es', 'domingo, 4/10/2026, 09:12 (UTC+02:00)'],
  ] as const)('labels a summer instant in %s with its local date, time and offset', (locale, label) => {
    expect(contextInstant('2026-10-04T07:12:00Z', locale)).toEqual({ datetime: '2026-10-04T07:12:00Z', label })
  })

  it('uses the winter offset and the local date after midnight', () => {
    expect(contextInstant('2026-01-15T23:30:00Z', 'gl').label).toBe('venres, 16/1/2026, 00:30 (UTC+01:00)')
  })

  it('distinguishes the repeated autumn hour by its offset', () => {
    expect(contextInstant('2026-10-25T00:30:00Z', 'es').label).toBe('domingo, 25/10/2026, 02:30 (UTC+02:00)')
    expect(contextInstant('2026-10-25T01:30:00Z', 'es').label).toBe('domingo, 25/10/2026, 02:30 (UTC+01:00)')
  })

  it.each(['UTC', 'America/New_York', 'Pacific/Kiritimati'])('ignores a %s host zone', async (hostTimeZone) => {
    const onHost = await importOnHost(hostTimeZone)

    expect(onHost.contextInstant('2026-10-04T22:30:00.250Z', 'gl')).toEqual({
      datetime: '2026-10-04T22:30:00.250Z', label: 'luns, 5/10/2026, 00:30 (UTC+02:00)',
    })
  })
})

describe('runAge', () => {
  it.each([
    [0, { hours: 0, minutes: 0, seconds: 0 }],
    [59, { hours: 0, minutes: 0, seconds: 59 }],
    [3_600, { hours: 1, minutes: 0, seconds: 0 }],
    [3_725.5, { hours: 1, minutes: 2, seconds: 5.5 }],
    [90_000, { hours: 25, minutes: 0, seconds: 0 }],
  ])('splits %s seconds into whole hours and minutes', (seconds, parts) => {
    expect(runAge(seconds)).toEqual(parts)
  })

  it('keeps a fractional remainder instead of rounding up to the next minute', () => {
    const age = runAge(3_659.9996)

    expect(age.hours).toBe(1)
    expect(age.minutes).toBe(0)
    expect(age.seconds).toBeCloseTo(59.9996, 6)
  })
})
