/**
 * Contract-shaped evaluation answers for the generated route detail browser
 * cases: a ready evaluation with every category over two days, supplied out
 * of order, and the outcomes of the availability cases. Routes and tokens are
 * the generated release's, so an answer never announces a replacement.
 */
import { evaluationAnswer, longRoute, replacedRoute, staticRoute } from '../e2e/route-detail-evaluation-fixtures.mjs'

/** A route reviewed in Spanish, and one published only in Galician. */
export const reviewedRoute = replacedRoute
export const galicianOnlyRoute = staticRoute
/** A generated route whose duration rounds above the 12-hour evaluation limit. */
export const overLimitRoute = longRoute

const points = [1, 2, 3].map((order) => ({
  order,
  latitude: 42.6 + order / 100,
  longitude: -8.2 + order / 100,
  altitudeMeters: 300 + order * 50,
  forecastCoordinate: { latitude: 42.6 + order / 100, longitude: -8.2 + order / 100 },
  effectivePoints: [{ variable: 'air_temperature', coordinate: { latitude: 42.6 + order / 100, longitude: -8.2 + order / 100 } }],
}))

const observation = (indicator: string, category: string, pointOrder: number, instant: string, extra: object) =>
  ({ indicator, category, pointOrder, instant, ...extra })
const known = (worstObservation: { indicator: string; category: string }, absences: object[] = []) => {
  const { indicator, category } = worstObservation
  return { indicator, category, worstKnown: category, worstObservation, absences }
}
const daylight = known(observation('daylight', 'favorable', 1, '2026-10-05T12:00:00Z', {
  sunrise: '2026-10-05T06:15:00Z', sunset: '2026-10-05T17:45:00Z',
}))
const calm = [
  known(observation('precipitation', 'favorable', 1, '2026-10-05T09:00:00Z', { value: 0 })),
  known(observation('wind', 'favorable', 2, '2026-10-05T11:00:00Z', { value: 12, windDirectionDegrees: 225 })),
  known(observation('temperature', 'favorable', 1, '2026-10-05T08:00:00Z', { value: 14.5 })),
  daylight,
]
const windLimit = observation('wind', 'mixed', 1, '2026-10-05T12:00:00Z', { value: 38 })
const rainLimit = observation('precipitation', 'unfavorable', 3, '2026-10-05T13:00:00Z', { value: 6.2 })
const window = (start: string, end: string, category: string, extra: object = {}) =>
  ({ start, end, category, indicators: calm, snowAbsences: [], snowReadings: [], warnings: [], ...extra })

const favourable = window('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z', 'favorable', {
  snowReadings: [{ pointOrder: 2, instant: '2026-10-05T10:00:00Z', levelMeters: 900 }],
  warnings: [{ code: 'snow_level_near_point', pointOrder: 2, instant: '2026-10-05T10:00:00Z', lowestLevelMeters: 900 }],
})
const mixed = window('2026-10-05T09:00:00Z', '2026-10-05T13:00:00Z', 'mixed', {
  limitingCondition: windLimit,
  indicators: [calm[0], known(windLimit), calm[2], calm[3]],
})
const unfavourable = window('2026-10-05T10:00:00Z', '2026-10-05T14:00:00Z', 'unfavorable', {
  limitingCondition: rainLimit,
  indicators: [known(rainLimit), calm[1], calm[2], calm[3]],
  // Every route point at two hours: the widest snow matrix a route can show.
  snowReadings: [1, 2, 3, 4, 5].flatMap((pointOrder) => ['10', '11'].map((hour) => (
    { pointOrder, instant: `2026-10-05T${hour}:00:00Z`, levelMeters: 1_300 + pointOrder * 97 }
  ))),
})
// One precipitation value is missing, so the window has no category or limit.
const incomplete = window('2026-10-05T11:00:00Z', '2026-10-05T15:00:00Z', 'incomplete', {
  indicators: [
    {
      ...known(observation('precipitation', 'favorable', 1, '2026-10-05T11:00:00Z', { value: 0.2 }), [
        { indicator: 'precipitation', pointOrder: 2, instant: '2026-10-05T12:00:00Z', cause: 'source_absent' },
      ]),
      category: 'incomplete',
    },
    calm[1], calm[2], calm[3],
  ],
  snowAbsences: [{ indicator: 'snow_level', pointOrder: 1, instant: '2026-10-05T13:00:00Z', cause: 'missing' }],
})
const nextDay = window('2026-10-06T08:00:00Z', '2026-10-06T12:00:00Z', 'favorable')

/** A ready evaluation with every category on its first day and a second day. */
export const interpretedEvaluation = {
  status: 'ready',
  policyVersion: 'hiking-v1',
  forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-05T00:00:00Z', runAgeSeconds: 25_920, warnings: [] },
  points,
  // Out of order on purpose: the page must present them chronologically.
  candidates: [incomplete, nextDay, unfavourable, favourable, mixed],
}

const { forecast, policyVersion } = interpretedEvaluation

/** Contract-shaped outcomes of the availability cases. */
export const stateEvaluations = {
  noPromotedRun: { status: 'no_forecast', reason: 'no_promoted_run' },
  noHorizon: { status: 'no_forecast', reason: 'no_horizon', policyVersion, forecast, points, candidates: [] },
  insufficientHorizon: {
    status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', policyVersion, forecast, points, candidates: [],
  },
  temporaryFailure: { status: 'temporary_failure' },
  unsupportedDuration: { status: 'unsupported_duration', maximumDurationHours: 12 },
  noFavourable: { ...interpretedEvaluation, candidates: [incomplete, unfavourable, mixed] },
  // An old run the server warned about, whose later window lacks a value.
  oldPartial: {
    ...interpretedEvaluation,
    forecast: { ...forecast, runAgeSeconds: 90_000, warnings: [{ code: 'stale_run', ageSeconds: 86_400 }] },
    candidates: [incomplete, favourable],
  },
}

/** An error answer of the evaluation endpoint. */
export function errorAnswer(route: { id: string }, status: number) {
  return evaluationAnswer(route, { status })
}

/** Overrides of the publication and consultation an answer reports. */
type AnswerOverrides = { consultedAt?: string; publicationToken?: string; route?: object }

/** A publication of a generated route with the given evaluation, by default its current one. */
export function readyAnswer(route: { id: string }, evaluation: object = interpretedEvaluation, overrides: AnswerOverrides = {}) {
  return evaluationAnswer(route, { status: 200, evaluation, ...overrides })
}

/** The consultation instant of a manual refresh, after the default opening. */
export const refreshConsultedAt = '2026-10-05T08:30:00Z'

/** A later run that keeps both days but only the first two windows of the first. */
export const refreshedEvaluation = {
  ...interpretedEvaluation,
  forecast: { ...forecast, referenceTime: '2026-10-05T06:00:00Z', runAgeSeconds: 9_000 },
  candidates: [nextDay, mixed, favourable],
}

/** A later revision of reviewedRoute with other facts, under another token. */
export const revisedPublication = {
  route: {
    ...reviewedRoute,
    name: { gl: 'Ruta revisada', es: 'Ruta revisada' },
    shortDescription: { gl: 'Segunda revisión.', es: 'Segunda revisión.' },
    distanceMeters: 9100,
    ascentMeters: 405,
  },
  publicationToken: 'Q'.repeat(43),
}

// Night windows around the autumn change in Europe/Madrid (25 October 2026,
// 03:00 CEST becomes 02:00 CET), limited by daylight.
const night = (start: string, end: string) => {
  const limit = observation('daylight', 'mixed', 1, start, { sunrise: '2026-10-24T06:30:00Z', sunset: '2026-10-24T17:20:00Z' })
  return window(start, end, 'mixed', {
    limitingCondition: limit,
    indicators: [calm[0], calm[1], calm[2], known(limit)],
  })
}

/** Consultation shortly before the windows around the daylight-saving change. */
export const autumnConsultedAt = '2026-10-24T18:00:00Z'

/**
 * Windows that cross local midnight, repeat the 02:00 wall time on both
 * sides of the change and start on a later local than UTC date. Supplied out
 * of order.
 */
export const autumnEvaluation = {
  ...interpretedEvaluation,
  forecast: { ...forecast, referenceTime: '2026-10-24T12:00:00Z', runAgeSeconds: 21_600 },
  candidates: [
    night('2026-10-25T23:00:00Z', '2026-10-26T03:00:00Z'),
    night('2026-10-25T01:00:00Z', '2026-10-25T05:00:00Z'),
    night('2026-10-24T20:00:00Z', '2026-10-25T00:00:00Z'),
    night('2026-10-25T22:00:00Z', '2026-10-26T02:00:00Z'),
    night('2026-10-25T00:00:00Z', '2026-10-25T04:00:00Z'),
  ],
}

/** The catalogue card summary of a generated route. */
export function catalogueSummary(route: typeof reviewedRoute) {
  const { id, name, shortDescription, distanceMeters, ascentMeters, intendedDurationMinutes } = route
  return { id, name, shortDescription, distanceMeters, ascentMeters, intendedDurationMinutes, bbox: [-8.2, 42.6, -8.1, 42.7] }
}
