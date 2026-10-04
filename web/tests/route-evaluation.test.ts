import { describe, expect, it } from 'vitest'

import { appliedPolicyVersion, routeEvaluation } from '../app/routeexperience/route-evaluation'
import type { CandidateWindow, ConditionIndicator, RouteDetail as PublicRoute } from '../generated/types.gen'

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const TOKEN = 'A'.repeat(42) + '_'

function route(overrides: Partial<PublicRoute> = {}): PublicRoute {
  return {
    id: ROUTE_ID,
    name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
    shortDescription: { gl: 'Camiño.', es: 'Camino.' },
    distanceMeters: 12345,
    ascentMeters: 846,
    intendedDurationMinutes: 220,
    rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'CC BY 4.0' },
    accessReviewedOn: '2026-09-05',
    evaluationPoints: [{ order: 1, latitude: 42.69, longitude: -8.21 }],
    track: { type: 'LineString', coordinates: [[-8.21, 42.69], [-8.2, 42.7]] },
    ...overrides,
  }
}

function indicator(name: ConditionIndicator['indicator']): ConditionIndicator {
  return { indicator: name, category: 'favorable', worstKnown: 'favorable', absences: [] }
}

function candidate(overrides: Partial<CandidateWindow> = {}): CandidateWindow {
  return {
    start: '2026-10-04T08:00:00Z',
    end: '2026-10-04T12:00:00Z',
    category: 'favorable',
    indicators: [indicator('precipitation'), indicator('wind'), indicator('temperature'), indicator('daylight')],
    snowAbsences: [],
    snowReadings: [],
    warnings: [],
    ...overrides,
  }
}

const WIND_LIMIT = {
  indicator: 'wind', category: 'mixed', pointOrder: 1, instant: '2026-10-04T09:00:00Z', value: 42,
} as const

const PRECIPITATION_ABSENCE = {
  indicator: 'precipitation', pointOrder: 1, instant: '2026-10-04T09:00:00Z', cause: 'missing',
} as const

const EVIDENCE = {
  policyVersion: 'hiking-2026-09',
  forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', runAgeSeconds: 3600, warnings: [] },
  points: [{
    order: 1, latitude: 42.69, longitude: -8.21,
    forecastCoordinate: { latitude: 42.69, longitude: -8.21 }, effectivePoints: [],
  }],
}

function body(evaluation: unknown, overrides: Record<string, unknown> = {}) {
  return {
    route: route(),
    publicationToken: TOKEN,
    consultedAt: '2026-10-04T07:12:00Z',
    evaluationDurationHours: 4,
    evaluation,
    ...overrides,
  }
}

const READY = { status: 'ready', ...EVIDENCE, candidates: [candidate()] }

describe('routeEvaluation', () => {
  const withoutCandidates = [
    { status: 'no_forecast', reason: 'no_promoted_run' },
    { status: 'temporary_failure' },
    { status: 'unsupported_duration', maximumDurationHours: 12 },
  ]

  it.each(withoutCandidates)('rejects contradictory or malformed candidates in $status', (outcome) => {
    const unsupported = outcome.status === 'unsupported_duration'
    for (const candidates of [[candidate()], [null], [], null, 'none']) {
      const response = body({ ...outcome, candidates }, {
        route: route({ intendedDurationMinutes: unsupported ? 721 : 220 }),
        evaluationDurationHours: unsupported ? 13 : 4,
      })
      const recognized = routeEvaluation(response, ROUTE_ID)

      expect(recognized?.publication.publicationToken).toBe(TOKEN)
      expect(recognized?.evaluation).toBeUndefined()
    }
  })

  it('keeps the publication, duration and unchanged outcome of a ready response', () => {
    const response = body(READY)

    const recognized = routeEvaluation(response, ROUTE_ID)

    expect(recognized?.publication).toEqual({ route: response.route, publicationToken: TOKEN })
    expect(recognized?.evaluation).toEqual({ durationHours: 4, consultedAt: '2026-10-04T07:12:00Z', outcome: READY })
  })

  it.each([
    { status: 'no_forecast', reason: 'no_promoted_run' },
    { status: 'temporary_failure' },
    { status: 'unsupported_duration', maximumDurationHours: 12 },
  ])('rejects unexpected forecast evidence in $status', (outcome) => {
    const unsupported = outcome.status === 'unsupported_duration'
    for (const forecast of [{}, EVIDENCE.forecast, null, 'WRF']) {
      const response = body({ ...outcome, forecast }, {
        route: route({ intendedDurationMinutes: unsupported ? 721 : 220 }),
        evaluationDurationHours: unsupported ? 13 : 4,
      })
      expect(routeEvaluation(response, ROUTE_ID)?.evaluation).toBeUndefined()
    }
  })

  it.each([
    ['no promoted run', { status: 'no_forecast', reason: 'no_promoted_run' }],
    ['no horizon', { status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] }],
    ['insufficient horizon', { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [] }],
    ['temporary failure', { status: 'temporary_failure' }],
  ])('recognizes the %s outcome', (_, outcome) => {
    expect(routeEvaluation(body(outcome), ROUTE_ID)?.evaluation).toEqual({ durationHours: 4, consultedAt: '2026-10-04T07:12:00Z', outcome })
  })

  it.each([
    ['mixed', 'mixed'],
    ['unfavorable', 'unfavorable'],
  ] as const)('recognizes a %s candidate with its principal limit', (_, category) => {
    const outcome = { ...READY, candidates: [candidate({ category, limitingCondition: { ...WIND_LIMIT, category } })] }

    expect(routeEvaluation(body(outcome), ROUTE_ID)?.evaluation?.outcome).toEqual(outcome)
  })

  it('recognizes an incomplete candidate without a principal limit', () => {
    const outcome = { ...READY, candidates: [candidate({ category: 'incomplete' })] }

    expect(routeEvaluation(body(outcome), ROUTE_ID)?.evaluation?.outcome).toEqual(outcome)
  })

  it('recognizes a candidate with worst observations, absences and snow evidence', () => {
    const outcome = {
      ...READY,
      candidates: [candidate({
        category: 'mixed',
        limitingCondition: { ...WIND_LIMIT, windDirectionDegrees: 270 },
        indicators: [
          { ...indicator('precipitation'), category: 'incomplete', absences: [PRECIPITATION_ABSENCE] },
          { ...indicator('wind'), category: 'mixed', worstKnown: 'mixed', worstObservation: { ...WIND_LIMIT, windDirectionDegrees: 270 } },
          indicator('temperature'),
          indicator('daylight'),
        ],
        snowReadings: [{ pointOrder: 1, instant: '2026-10-04T09:00:00Z', levelMeters: 1400 }],
        warnings: [{ code: 'snow_level_near_point', pointOrder: 1, instant: '2026-10-04T09:00:00Z', lowestLevelMeters: 1400 }],
      })],
    }

    expect(routeEvaluation(body(outcome), ROUTE_ID)?.evaluation?.outcome).toEqual(outcome)
  })

  it('accepts the 12-hour boundary as a supported duration', () => {
    const outcome = {
      ...READY, candidates: [candidate({ start: '2026-10-04T08:00:00Z', end: '2026-10-04T20:00:00Z' })],
    }
    const response = body(outcome, { route: route({ intendedDurationMinutes: 720 }), evaluationDurationHours: 12 })

    expect(routeEvaluation(response, ROUTE_ID)?.evaluation).toEqual({ durationHours: 12, consultedAt: '2026-10-04T07:12:00Z', outcome })
  })

  it('recognizes a duration rounded above 12 hours as unsupported', () => {
    const outcome = { status: 'unsupported_duration', maximumDurationHours: 12 }
    const response = body(outcome, { route: route({ intendedDurationMinutes: 721 }), evaluationDurationHours: 13 })

    expect(routeEvaluation(response, ROUTE_ID)?.evaluation).toEqual({ durationHours: 13, consultedAt: '2026-10-04T07:12:00Z', outcome })
  })

  it.each([
    ['a zero run age', { runAgeSeconds: 0 }],
    ['a fractional run age', { runAgeSeconds: 3600.25 }],
    ['a supplied stale-run warning', { runAgeSeconds: 90_000, warnings: [{ code: 'stale_run', ageSeconds: 86_400.5 }] }],
    ['a stale-run age that differs from the run age', { warnings: [{ code: 'stale_run', ageSeconds: 0 }] }],
  ])('recognizes run metadata with %s', (_, forecast) => {
    const outcome = { ...READY, forecast: { ...EVIDENCE.forecast, ...forecast } }

    expect(routeEvaluation(body(outcome), ROUTE_ID)?.evaluation?.outcome).toEqual(outcome)
  })

  it('keeps a fractional consultation instant', () => {
    const response = body(READY, { consultedAt: '2026-10-04T07:12:00.123456Z' })

    expect(routeEvaluation(response, ROUTE_ID)?.evaluation?.consultedAt).toBe('2026-10-04T07:12:00.123456Z')
  })

  const NO_HORIZON = { status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] }
  const INSUFFICIENT = { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [] }
  const malformedRuns: [string, unknown][] = [
    ['a missing run', undefined],
    ['a non-object run', 'WRF'],
    ['an empty model', { ...EVIDENCE.forecast, model: '' }],
    ['a non-string model', { ...EVIDENCE.forecast, model: 7 }],
    ['an empty grid', { ...EVIDENCE.forecast, grid: '' }],
    ['a missing grid', { ...EVIDENCE.forecast, grid: undefined }],
    ['a reference time with a local offset', { ...EVIDENCE.forecast, referenceTime: '2026-10-04T02:00:00+02:00' }],
    ['an impossible reference time', { ...EVIDENCE.forecast, referenceTime: '2026-02-30T00:00:00Z' }],
    ['a negative run age', { ...EVIDENCE.forecast, runAgeSeconds: -1 }],
    ['an infinite run age', { ...EVIDENCE.forecast, runAgeSeconds: Infinity }],
    ['a non-numeric run age', { ...EVIDENCE.forecast, runAgeSeconds: NaN }],
    ['a textual run age', { ...EVIDENCE.forecast, runAgeSeconds: '3600' }],
    ['a missing warning list', { ...EVIDENCE.forecast, warnings: undefined }],
    ['a non-array warning list', { ...EVIDENCE.forecast, warnings: 'stale_run' }],
    ['an unknown run warning', { ...EVIDENCE.forecast, warnings: [{ code: 'partial_run', ageSeconds: 10 }] }],
    ['a stale-run warning without its age', { ...EVIDENCE.forecast, warnings: [{ code: 'stale_run' }] }],
    ['a negative stale-run age', { ...EVIDENCE.forecast, warnings: [{ code: 'stale_run', ageSeconds: -5 }] }],
    ['a non-object run warning', { ...EVIDENCE.forecast, warnings: [null] }],
  ]

  it.each(malformedRuns.flatMap(([name, forecast]) => [
    [`ready with ${name}`, { ...READY, forecast }],
    [`no horizon with ${name}`, { ...NO_HORIZON, forecast }],
    [`insufficient horizon with ${name}`, { ...INSUFFICIENT, forecast }],
  ]))('keeps only the publication for %s', (_, outcome) => {
    const recognized = routeEvaluation(body(outcome), ROUTE_ID)

    expect(recognized?.publication.publicationToken).toBe(TOKEN)
    expect(recognized?.evaluation).toBeUndefined()
  })

  const malformedVersions: [string, unknown][] = [
    ['a missing policy version', undefined],
    ['an empty policy version', ''],
    ['a numeric policy version', 1],
    ['a null policy version', null],
    ['an object policy version', { id: 'hiking-v1' }],
  ]

  it.each(malformedVersions.flatMap(([name, policyVersion]) => [
    [`ready with ${name}`, { ...READY, policyVersion }],
    [`no horizon with ${name}`, { ...NO_HORIZON, policyVersion }],
    [`insufficient horizon with ${name}`, { ...INSUFFICIENT, policyVersion }],
  ]))('keeps only the publication for %s', (_, outcome) => {
    const recognized = routeEvaluation(body(outcome), ROUTE_ID)

    expect(recognized?.publication.publicationToken).toBe(TOKEN)
    expect(recognized?.evaluation).toBeUndefined()
  })

  it.each([
    ['ready', READY],
    ['no horizon', NO_HORIZON],
    ['insufficient horizon', INSUFFICIENT],
  ])('exposes the known or unknown applied policy version of a %s outcome', (_, outcome) => {
    for (const policyVersion of ['hiking-v1', 'hiking-2026-09']) {
      const evaluation = routeEvaluation(body({ ...outcome, policyVersion }), ROUTE_ID)?.evaluation

      expect(evaluation).toBeDefined()
      expect(appliedPolicyVersion(evaluation!)).toBe(policyVersion)
    }
  })

  it.each([
    ['no promoted run', { status: 'no_forecast', reason: 'no_promoted_run' }],
    ['temporary failure', { status: 'temporary_failure' }],
  ])('reports no applied policy for a %s outcome', (_, outcome) => {
    const evaluation = routeEvaluation(body(outcome), ROUTE_ID)?.evaluation

    expect(evaluation).toBeDefined()
    expect(appliedPolicyVersion(evaluation!)).toBeUndefined()
  })

  it('reports no applied policy for an unsupported duration', () => {
    const response = body({ status: 'unsupported_duration', maximumDurationHours: 12 }, {
      route: route({ intendedDurationMinutes: 721 }), evaluationDurationHours: 13,
    })
    const evaluation = routeEvaluation(response, ROUTE_ID)?.evaluation

    expect(evaluation).toBeDefined()
    expect(appliedPolicyVersion(evaluation!)).toBeUndefined()
  })

  it.each([
    ['a missing consultation instant', undefined],
    ['a consultation instant with a local offset', '2026-10-04T09:12:00+02:00'],
    ['an impossible consultation instant', '2026-02-30T07:12:00Z'],
    ['a textual consultation instant', 'now'],
  ])('keeps only the publication for %s in every outcome', (_, consultedAt) => {
    const outcomes = [READY, NO_HORIZON, INSUFFICIENT, { status: 'temporary_failure' }, {
      status: 'no_forecast', reason: 'no_promoted_run',
    }]
    for (const outcome of outcomes) {
      const recognized = routeEvaluation(body(outcome, { consultedAt }), ROUTE_ID)

      expect(recognized?.publication.publicationToken).toBe(TOKEN)
      expect(recognized?.evaluation).toBeUndefined()
    }
  })

  it.each([
    ['a malformed token', body(READY, { publicationToken: 'short' })],
    ['another route', body(READY, { route: route({ id: 'ffffffff-6a1d-4c8e-9f7a-2d4b6e8a0c11' }) })],
    ['a route without facts', body(READY, { route: { id: ROUTE_ID } })],
    ['a non-object body', 'ready'],
  ])('rejects the whole response for %s', (_, response) => {
    expect(routeEvaluation(response, ROUTE_ID)).toBeUndefined()
  })

  it.each([
    ['a missing outcome', body(undefined)],
    ['an unknown status', body({ status: 'sunny' })],
    ['an unknown no-forecast reason', body({ status: 'no_forecast', reason: 'later' })],
    ['an unknown insufficient-horizon reason', body({ ...READY, status: 'insufficient_horizon', reason: 'other', candidates: [] })],
    ['an unexpected maximum duration', body({ status: 'unsupported_duration', maximumDurationHours: 8 }, {
      route: route({ intendedDurationMinutes: 721 }), evaluationDurationHours: 13,
    })],
    ['an unsupported outcome within 12 hours', body({ status: 'unsupported_duration', maximumDurationHours: 12 }, {
      route: route({ intendedDurationMinutes: 720 }), evaluationDurationHours: 12,
    })],
    ['a supported outcome above 12 hours', body({ status: 'temporary_failure' }, {
      route: route({ intendedDurationMinutes: 721 }), evaluationDurationHours: 13,
    })],
    ['a duration that is not the ceiling of the route minutes', body(READY, { evaluationDurationHours: 3 })],
    ['a fractional duration', body(READY, { evaluationDurationHours: 3.67 })],
    ['a missing duration', body(READY, { evaluationDurationHours: undefined })],
    ['ready without candidates', body({ ...READY, candidates: [] })],
    ['ready with a non-array candidate list', body({ ...READY, candidates: 'none' })],
    ['a non-object candidate', body({ ...READY, candidates: [null] })],
    ['no horizon with candidates', body({ status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [candidate()] })],
    ['insufficient horizon without a candidate list', body({
      status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE,
    })],
    ['an unknown category', body({ ...READY, candidates: [candidate({ category: 'stormy' as never })] })],
    ['a mixed candidate without a limit', body({ ...READY, candidates: [candidate({ category: 'mixed' })] })],
    ['an unfavorable candidate without a limit', body({ ...READY, candidates: [candidate({ category: 'unfavorable' })] })],
    ['a favorable candidate with a limit', body({ ...READY, candidates: [candidate({ limitingCondition: WIND_LIMIT })] })],
    ['an incomplete candidate with a limit', body({
      ...READY, candidates: [candidate({ category: 'incomplete', limitingCondition: WIND_LIMIT })],
    })],
    ['a limit with an unknown indicator', body({
      ...READY, candidates: [candidate({ category: 'mixed', limitingCondition: { ...WIND_LIMIT, indicator: 'snow' } as never })],
    })],
    ['a principal limit without its value', body({
      ...READY, candidates: [candidate({ category: 'mixed', limitingCondition: { ...WIND_LIMIT, value: undefined } as never })],
    })],
    ['three indicators', body({ ...READY, candidates: [candidate({ indicators: candidate().indicators.slice(0, 3) })] })],
    ['an absence with an unknown cause', body({
      ...READY,
      candidates: [candidate({
        indicators: [
          { ...indicator('precipitation'), absences: [{ ...PRECIPITATION_ABSENCE, cause: 'later' as never }] },
          indicator('wind'), indicator('temperature'), indicator('daylight'),
        ],
      })],
    })],
    ['a missing warning list', body({ ...READY, candidates: [candidate({ warnings: undefined as never })] })],
    ['malformed evidence in one candidate among valid ones', body({
      ...READY, candidates: [candidate(), candidate({ snowReadings: [{ pointOrder: 6 } as never] })],
    })],
    ['a start that is not an instant', body({ ...READY, candidates: [candidate({ start: 'tomorrow' })] })],
    ['an impossible calendar instant', body({
      ...READY, candidates: [candidate({ start: '2026-02-30T08:00:00Z', end: '2026-02-30T12:00:00Z' })],
    })],
    ['a start with a local offset', body({ ...READY, candidates: [candidate({ start: '2026-10-04T10:00:00+02:00' })] })],
    ['a start off the whole hour', body({
      ...READY, candidates: [candidate({ start: '2026-10-04T08:30:00Z', end: '2026-10-04T12:30:00Z' })],
    })],
    ['an end before its start', body({
      ...READY, candidates: [candidate({ start: '2026-10-04T12:00:00Z', end: '2026-10-04T08:00:00Z' })],
    })],
    ['a window shorter than the duration', body({ ...READY, candidates: [candidate({ end: '2026-10-04T11:00:00Z' })] })],
    ['one malformed candidate among valid ones', body({ ...READY, candidates: [candidate(), candidate({ end: 'x' })] })],
  ])('keeps only the publication for %s', (_, response) => {
    const recognized = routeEvaluation(response, ROUTE_ID)

    expect(recognized?.publication.publicationToken).toBe(TOKEN)
    expect(recognized?.evaluation).toBeUndefined()
  })
})
