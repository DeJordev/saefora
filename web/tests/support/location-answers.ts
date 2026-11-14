/**
 * Contract-shaped requests and answers of the location evaluation, name
 * search and name resolution endpoints, for deterministic browser fixtures.
 * Every instant derives from the fixed constants below, never from the wall
 * clock, and every builder returns a new object, so a test may alter its
 * answer without affecting another. Answers describe what the API would
 * send; matching and delivering them belongs to the browser fixture.
 */
import type {
  CandidateWindow,
  ConditionIndicator,
  ConditionObservation,
  GeographicNameCandidate,
  GeographicNameResolutionApiError,
  GeographicNameResolutionRequest,
  GeographicNameSearchApiError,
  GeographicNameSearchRequest,
  GeographicNameSearchResponse,
  LocationApiError,
  LocationDurationHours,
  LocationEvaluationOutcome,
  LocationEvaluationRequest,
  LocationEvaluationResponse,
  LocationInsufficientHorizonEvaluation,
  LocationNoHorizonEvaluation,
  LocationNoUsableRunEvaluation,
  LocationReadyEvaluation,
  ResolvedGeographicName,
  TemporaryFailureEvaluation,
} from '../../generated/types.gen'

/** The instant a fixture fixes the browser clock at: 09:00 in Europe/Madrid. */
export const fixedNow = '2026-10-21T07:00:00Z'
/** The server's consultation instant of every evaluation answer. */
export const consultedAt = '2026-10-21T07:00:02Z'

const FIRST_DAY = '2026-10-21'
const SECOND_DAY = '2026-10-22'
const RUN_REFERENCE = `${FIRST_DAY}T00:00:00Z`
const HOUR_MS = 3_600_000
const INDICATOR_ORDER = ['precipitation', 'wind', 'temperature', 'daylight'] as const

/** The HTTP status and JSON body of one scripted API answer. */
export type LocationAnswer<Body> = { status: number, body: Body }

/** A confirmed coordinate in Santiago de Compostela, by default for two hours. */
export function evaluationRequest(durationHours: LocationDurationHours = 2): LocationEvaluationRequest {
  return { latitude: 42.8806, longitude: -8.5457, durationHours }
}

function known(worstObservation: ConditionObservation): ConditionIndicator {
  const { indicator, category } = worstObservation
  return { indicator, category, worstKnown: category, worstObservation, absences: [] }
}

/** A window of `hours` from `start` whose four indicators are favourable at the only point. */
function calmWindow(start: string, hours: LocationDurationHours): CandidateWindow {
  const reading = { category: 'favorable', pointOrder: 1, instant: start } as const
  const day = start.slice(0, 10)
  return {
    start,
    end: new Date(Date.parse(start) + hours * HOUR_MS).toISOString().replace('.000Z', 'Z'),
    category: 'favorable',
    indicators: [
      known({ ...reading, indicator: 'precipitation', value: 0 }),
      known({ ...reading, indicator: 'wind', value: 12, windDirectionDegrees: 225 }),
      known({ ...reading, indicator: 'temperature', value: 14.5 }),
      known({ ...reading, indicator: 'daylight', sunrise: `${day}T06:52:00Z`, sunset: `${day}T17:44:00Z` }),
    ],
    snowAbsences: [],
    snowReadings: [],
    warnings: [],
  }
}

/** A window whose category and principal limit come from one worse observation. */
function limitedWindow(hours: LocationDurationHours, limit: ConditionObservation): CandidateWindow {
  const window = calmWindow(limit.instant, hours)
  window.category = limit.category
  window.indicators[INDICATOR_ORDER.indexOf(limit.indicator)] = known(limit)
  window.limitingCondition = { ...limit }
  return window
}

/** A window without a category because its precipitation value is absent. */
function incompleteWindow(start: string, hours: LocationDurationHours): CandidateWindow {
  const window = calmWindow(start, hours)
  window.category = 'incomplete'
  window.indicators[0] = {
    indicator: 'precipitation',
    category: 'incomplete',
    absences: [{ indicator: 'precipitation', pointOrder: 1, instant: start, cause: 'source_absent' }],
  }
  return window
}

/** The policy, run and evaluated point shared by every outcome that used a run. */
function appliedRun() {
  const { latitude, longitude } = evaluationRequest()
  return {
    policyVersion: 'hiking-v1',
    forecast: {
      model: 'WRF',
      grid: '1km',
      referenceTime: RUN_REFERENCE,
      runAgeSeconds: (Date.parse(consultedAt) - Date.parse(RUN_REFERENCE)) / 1000,
      warnings: [],
    },
    point: {
      forecastCoordinate: { latitude, longitude },
      effectivePoints: [{ variable: 'air_temperature' as const, coordinate: { latitude: 42.881, longitude: -8.549 } }],
    },
  }
}

/**
 * A ready evaluation of `hours` windows in chronological order: a favourable,
 * a wind-limited, a rain-limited and an incomplete one on the first day, and
 * a favourable one on the second. Starts do not depend on the duration.
 */
export function readyEvaluation(hours: LocationDurationHours): LocationReadyEvaluation {
  const mixed = { category: 'mixed', pointOrder: 1 } as const
  return {
    status: 'ready',
    ...appliedRun(),
    candidates: [
      calmWindow(`${FIRST_DAY}T08:00:00Z`, hours),
      limitedWindow(hours, { ...mixed, indicator: 'wind', instant: `${FIRST_DAY}T09:00:00Z`, value: 38, windDirectionDegrees: 270 }),
      limitedWindow(hours, { ...mixed, indicator: 'precipitation', category: 'unfavorable', instant: `${FIRST_DAY}T10:00:00Z`, value: 6.2 }),
      incompleteWindow(`${FIRST_DAY}T11:00:00Z`, hours),
      calmWindow(`${SECOND_DAY}T08:00:00Z`, hours),
    ],
  }
}

/** No promoted run exists, so nothing was evaluated. */
export function noUsableRunEvaluation(): LocationNoUsableRunEvaluation {
  return { status: 'no_forecast', reason: 'no_usable_run' }
}

/** A run exists but offers no future horizon. */
export function noHorizonEvaluation(): LocationNoHorizonEvaluation {
  return { status: 'no_forecast', reason: 'no_horizon', ...appliedRun(), candidates: [] }
}

/** The run's remaining horizon is shorter than the requested duration. */
export function insufficientHorizonEvaluation(): LocationInsufficientHorizonEvaluation {
  return { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...appliedRun(), candidates: [] }
}

/** The server could not evaluate for now. */
export function temporaryFailureEvaluation(): TemporaryFailureEvaluation {
  return { status: 'temporary_failure' }
}

/** The successful answer to `request`, by default its ready evaluation. */
export function evaluationAnswer(
  request: LocationEvaluationRequest,
  evaluation: LocationEvaluationOutcome = readyEvaluation(request.durationHours),
): LocationAnswer<LocationEvaluationResponse> {
  const { latitude, longitude, durationHours } = request
  return { status: 200, body: { selected: { latitude, longitude }, durationHours, consultedAt, evaluation } }
}

const EVALUATION_REFUSAL_STATUS: Record<LocationApiError['code'], number> = {
  invalid_request: 400,
  outside_galicia: 422,
  eligibility_unavailable: 503,
  busy: 503,
}

/** A validation, eligibility or temporary refusal of an evaluation request. */
export function evaluationRefusal(code: LocationApiError['code']): LocationAnswer<LocationApiError> {
  return { status: EVALUATION_REFUSAL_STATUS[code], body: { code } }
}

/** The text of the example name search. */
export function searchRequest(): GeographicNameSearchRequest {
  return { text: 'Santiago' }
}

/** The results of the example search: a population and an NGBE item, which alone lists its point. */
function searchResults(): GeographicNameCandidate[] {
  const place = { municipality: 'Santiago de Compostela', province: 'A Coruña' }
  return [
    { source: 'cartociudad_population', id: '15078000101', name: 'Santiago de Compostela', kind: { code: 'population' }, ...place },
    {
      source: 'ngbe',
      id: '2641093',
      name: 'Monte de Santiago',
      kind: { code: 'ngbe', ngbeCode: '4.1.2' },
      ...place,
      coordinate: { latitude: 42.8936, longitude: -8.5731 },
    },
  ]
}

/** Each result with its resolved point; the population resolves to the example coordinate. */
function resolvedNames(): ResolvedGeographicName[] {
  const { latitude, longitude } = evaluationRequest()
  return searchResults().map((result) => (
    result.source === 'ngbe' ? result : { ...result, coordinate: { latitude, longitude } }
  ))
}

/** A search answer, by default complete with one result per source. */
export function searchAnswer(
  { results = searchResults(), mayBeIncomplete = false }: Partial<GeographicNameSearchResponse> = {},
): LocationAnswer<GeographicNameSearchResponse> {
  return { status: 200, body: { results, mayBeIncomplete } }
}

/** A complete search that found nothing. */
export function emptySearchAnswer(): LocationAnswer<GeographicNameSearchResponse> {
  return searchAnswer({ results: [] })
}

const SEARCH_REFUSAL_STATUS: Record<GeographicNameSearchApiError['code'], number> = {
  invalid_request: 400,
  source_unavailable: 503,
  busy: 503,
}

/** A validation or temporary refusal of a name search. */
export function searchRefusal(code: GeographicNameSearchApiError['code']): LocationAnswer<GeographicNameSearchApiError> {
  return { status: SEARCH_REFUSAL_STATUS[code], body: { code } }
}

/** The exact source and identifier of each result of the example search. */
export function nameSelections(): Record<'population' | 'ngbe', GeographicNameResolutionRequest> {
  const [population, ngbe] = searchResults().map(({ source, id }) => ({ source, id }))
  return { population: population!, ngbe: ngbe! }
}

/** The resolved point of a selection of the example search; any other selection is a test error. */
export function resolutionAnswer(selection: GeographicNameResolutionRequest): LocationAnswer<ResolvedGeographicName> {
  const resolved = resolvedNames().find((name) => name.source === selection.source && name.id === selection.id)
  if (resolved === undefined) {
    throw new Error(`no scripted geographic name for ${selection.source} ${selection.id}`)
  }
  return { status: 200, body: resolved }
}

const RESOLUTION_REFUSAL_STATUS: Record<GeographicNameResolutionApiError['code'], number> = {
  invalid_request: 400,
  result_unavailable: 404,
  source_unavailable: 503,
  busy: 503,
}

/** A validation, missing-result or temporary refusal of a name resolution. */
export function resolutionRefusal(
  code: GeographicNameResolutionApiError['code'],
): LocationAnswer<GeographicNameResolutionApiError> {
  return { status: RESOLUTION_REFUSAL_STATUS[code], body: { code } }
}
