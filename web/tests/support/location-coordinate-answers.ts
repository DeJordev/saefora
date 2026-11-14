/**
 * Scenario answers of the coordinate browser journeys: two points, duration
 * and day fallbacks, every category and availability outcome, an old run at
 * an adjusted point, a refreshed consultation and Europe/Madrid calendar
 * timelines. Data extends the established example answers wherever their
 * shape fits and builds new windows only where a scenario needs other
 * instants or weather. Every builder returns a new object and never reads the
 * wall clock; expected browser text belongs to the tests that read the page.
 */
import type {
  CandidateWindow,
  ConditionIndicator,
  ConditionObservation,
  Coordinate,
  ForecastRun,
  LocationDurationHours,
  LocationEvaluationOutcome,
  LocationEvaluationRequest,
  LocationEvaluationResponse,
  LocationNoHorizonEvaluation,
  LocationReadyEvaluation,
} from '../../generated/types.gen'
import { consultedAt, evaluationAnswer, evaluationRequest, fixedNow, noHorizonEvaluation, readyEvaluation } from './location-answers'
import type { LocationAnswer } from './location-answers'

const HOUR_MS = 3_600_000

/** The established example coordinate in Santiago de Compostela. */
export const pointA: Readonly<Coordinate> = Object.freeze({
  latitude: evaluationRequest().latitude,
  longitude: evaluationRequest().longitude,
})
/** A second coordinate, in Lugo, whose answers never share A's weather. */
export const pointB: Readonly<Coordinate> = Object.freeze({ latitude: 43.0121, longitude: -7.5558 })

/** A later consultation of the same point, one hour after the first. */
export const refreshedAt = '2026-10-21T08:00:02Z'

/** A confirmed `point` for `durationHours`, by default two. */
export function coordinateRequest(point: Readonly<Coordinate>, durationHours: LocationDurationHours = 2): LocationEvaluationRequest {
  return { latitude: point.latitude, longitude: point.longitude, durationHours }
}

/** The successful answer to `request`, consulted at `consulted`. */
export function coordinateAnswer(
  request: LocationEvaluationRequest,
  evaluation: LocationEvaluationOutcome,
  consulted = consultedAt,
): LocationAnswer<LocationEvaluationResponse> {
  const answer = evaluationAnswer(request, evaluation)
  answer.body.consultedAt = consulted
  return answer
}

/** Whether a run carries the evaluator's stale-run warning. */
type RunAge = 'current' | 'stale'

function run(referenceTime: string, consulted: string, age: RunAge = 'current'): ForecastRun {
  const runAgeSeconds = (Date.parse(consulted) - Date.parse(referenceTime)) / 1000
  return {
    model: 'WRF',
    grid: '1km',
    referenceTime,
    runAgeSeconds,
    warnings: age === 'stale' ? [{ code: 'stale_run', ageSeconds: runAgeSeconds }] : [],
  }
}

/** Sunrise and sunset, as UTC times of day, of the dates a scenario covers. */
type Sun = { sunrise: string, sunset: string }

const OCTOBER_SUN: Sun = { sunrise: '06:52', sunset: '17:44' }

/** Whether a window lies wholly in daylight or extends into darkness, which limits it. */
type Light = 'daylit' | 'dark'

function end(start: string, hours: LocationDurationHours): string {
  return new Date(Date.parse(start) + hours * HOUR_MS).toISOString().replace('.000Z', 'Z')
}

function known(observation: ConditionObservation): ConditionIndicator {
  const { indicator, category } = observation
  return { indicator, category, worstKnown: category, worstObservation: observation, absences: [] }
}

/** A window whose only point has calm, dry weather at `temperature`; daylight decides its category. */
function pointWindow(start: string, hours: LocationDurationHours, sun: Sun, temperature: number, light: Light): CandidateWindow {
  const day = start.slice(0, 10)
  const category = light === 'daylit' ? 'favorable' : 'unfavorable'
  const reading = { category: 'favorable', pointOrder: 1, instant: start } as const
  const daylight: ConditionObservation = {
    indicator: 'daylight',
    category,
    pointOrder: 1,
    instant: start,
    sunrise: `${day}T${sun.sunrise}:00Z`,
    sunset: `${day}T${sun.sunset}:00Z`,
  }
  return {
    start,
    end: end(start, hours),
    category,
    indicators: [
      known({ ...reading, indicator: 'precipitation', value: 0 }),
      known({ ...reading, indicator: 'wind', value: 9, windDirectionDegrees: 180 }),
      known({ ...reading, indicator: 'temperature', value: temperature }),
      known(daylight),
    ],
    ...(light === 'daylit' ? {} : { limitingCondition: { ...daylight } }),
    snowAbsences: [],
    snowReadings: [],
    warnings: [],
  }
}

/**
 * Point A's windows for `hours`: two days at two and four hours, only the
 * first at six, so a selected second day falls back when the duration grows.
 */
export function essentialEvaluation(hours: LocationDurationHours): LocationReadyEvaluation {
  const evaluation = readyEvaluation(hours)
  if (hours === 6) {
    const firstDay = evaluation.candidates[0]!.start.slice(0, 10)
    evaluation.candidates = evaluation.candidates.filter((candidate) => candidate.start.startsWith(firstDay))
  }
  return evaluation
}

/** Point B's own point and colder weather on the second day only, at starts A never offers. */
export function pointBEvaluation(hours: LocationDurationHours): LocationReadyEvaluation {
  return {
    ...readyEvaluation(hours),
    point: { forecastCoordinate: { ...pointB }, effectivePoints: [{ variable: 'air_temperature', coordinate: { latitude: 43.0112, longitude: -7.5571 } }] },
    candidates: [
      pointWindow('2026-10-22T09:00:00Z', hours, OCTOBER_SUN, 9.5, 'daylit'),
      pointWindow('2026-10-22T11:00:00Z', hours, OCTOBER_SUN, 10.5, 'daylit'),
    ],
  }
}

/**
 * Every category of the example, from a stale run queried at a normalized
 * coordinate about 280 m from A, with effective coordinates for only
 * temperature and wind.
 */
export function oldPartialEvaluation(): LocationReadyEvaluation {
  return {
    ...readyEvaluation(2),
    forecast: run('2026-10-19T12:00:00Z', consultedAt, 'stale'),
    point: {
      forecastCoordinate: { latitude: 42.8828, longitude: -8.544 },
      effectivePoints: [
        { variable: 'air_temperature', coordinate: { latitude: 42.8846, longitude: -8.5432 } },
        { variable: 'wind_speed', coordinate: { latitude: 42.8801, longitude: -8.5468 } },
      ],
    },
  }
}

/** The example's mixed, unfavourable and incomplete windows, with no favourable one. */
export function noFavourableEvaluation(): LocationReadyEvaluation {
  const evaluation = readyEvaluation(2)
  evaluation.candidates = evaluation.candidates.filter((candidate) => candidate.category !== 'favorable')
  return evaluation
}

const REFRESHED_RUN = '2026-10-21T06:00:00Z'

/** Point A's two-hour windows from a newer run, starting after the refreshed consultation. */
export function refreshedEvaluation(): LocationReadyEvaluation {
  const evaluation = readyEvaluation(2)
  evaluation.forecast = run(REFRESHED_RUN, refreshedAt)
  evaluation.candidates = evaluation.candidates.filter((candidate) => Date.parse(candidate.start) > Date.parse(refreshedAt))
  return evaluation
}

/** A successful refresh from the newer run with no window left to offer. */
export function refreshedNoHorizonEvaluation(): LocationNoHorizonEvaluation {
  return { ...noHorizonEvaluation(), forecast: run(REFRESHED_RUN, refreshedAt) }
}

/** A consultation whose browser clock, run and windows fall around a Madrid calendar boundary. */
export type CoordinateTimeline = {
  browserNow: string
  request: LocationEvaluationRequest
  answer: LocationAnswer<LocationEvaluationResponse>
}

type TimelineData = { browserNow: string, runReference: string, sun: Sun, night: string[], day: string[] }

const TIMELINES = {
  midnight: {
    browserNow: fixedNow,
    runReference: '2026-10-21T00:00:00Z',
    sun: OCTOBER_SUN,
    night: ['2026-10-21T19:00:00Z', '2026-10-21T21:00:00Z', '2026-10-21T22:00:00Z'],
    day: ['2026-10-22T08:00:00Z'],
  },
  autumn: {
    browserNow: '2026-10-24T18:00:00Z',
    runReference: '2026-10-24T12:00:00Z',
    sun: { sunrise: '06:56', sunset: '17:38' },
    night: ['2026-10-24T19:00:00Z', '2026-10-25T00:00:00Z', '2026-10-25T01:00:00Z', '2026-10-25T02:00:00Z'],
    day: ['2026-10-25T09:00:00Z'],
  },
  spring: {
    browserNow: '2026-03-28T23:30:00Z',
    runReference: '2026-03-28T18:00:00Z',
    sun: { sunrise: '06:31', sunset: '19:10' },
    night: ['2026-03-29T00:00:00Z', '2026-03-29T01:00:00Z', '2026-03-29T02:00:00Z'],
    day: ['2026-03-29T09:00:00Z'],
  },
} satisfies Record<string, TimelineData>

/**
 * Point A's two-hour consultation two seconds after `browserNow`: dark windows
 * around local midnight, the repeated autumn hour of 2026-10-25 or the
 * missing spring hour of 2026-03-29, then one daylit window.
 */
export function timeline(name: keyof typeof TIMELINES): CoordinateTimeline {
  const { browserNow, runReference, sun, night, day } = TIMELINES[name]
  const consulted = new Date(Date.parse(browserNow) + 2_000).toISOString().replace('.000Z', 'Z')
  const request = coordinateRequest(pointA)
  const evaluation: LocationReadyEvaluation = {
    ...readyEvaluation(2),
    forecast: run(runReference, consulted),
    candidates: [
      ...night.map((start) => pointWindow(start, 2, sun, 11, 'dark')),
      ...day.map((start) => pointWindow(start, 2, sun, 15, 'daylit')),
    ],
  }
  return { browserNow, request, answer: coordinateAnswer(request, evaluation, consulted) }
}
