/**
 * One bounded evaluateLocation consultation and the runtime recognition of
 * its answer. The caller owns cancellation; this module adds a finite browser
 * deadline that lets the server's 8-second evaluation budget settle, and
 * releases its timer and caller listener on every outcome. Cancellation and
 * the deadline win over a transport that settles afterwards. Nothing is
 * retried, logged or stored, and no raw error reaches the caller.
 *
 * Recognition covers what the consultation presents: the selected identity
 * and duration, the consultation instant, the outcome with its applied policy
 * version and run, and each candidate's instants, category, principal
 * limiting condition and single-point condition evidence. A response that
 * disagrees anywhere is unexpected as a whole, so no partial candidate list
 * is ever presented. Every outcome with a run also carries its evaluated
 * point: the normalized queried coordinate and at most one effective
 * coordinate per known variable; an outcome without a run carries none.
 */
import { evaluateLocation } from '../../generated'
import type {
  Coordinate,
  LocationApiError,
  LocationDurationHours,
  LocationEvaluationResponse,
} from '../../generated/types.gen'
import { utcInstantMs } from '../hikingevaluation/candidate-evidence'
import { isPresentedLocationEvidence } from './location-condition-evidence'

/** The duration consulted when the caller names none, as the public contract's fallback. */
const DEFAULT_LOCATION_DURATION_HOURS: LocationDurationHours = 2

/** Browser bound for one consultation, above the server's 8-second evaluation budget. */
const LOCATION_REQUEST_DEADLINE_MS = 10_000

export type LocationRefusal = LocationApiError['code']

/** Why a consultation produced no evaluation or refusal the page can present. */
export type LocationFailure = 'unexpected_response' | 'network' | 'timeout'

export type LocationRequestOutcome =
  | { kind: 'evaluated', response: LocationEvaluationResponse }
  | { kind: 'refused', code: LocationRefusal }
  | { kind: 'failed', cause: LocationFailure }
  | { kind: 'aborted' }

type Fields = Record<string, unknown>

const HOUR_MS = 3_600_000
const EFFECTIVE_VARIABLES = new Set<unknown>(['air_temperature', 'hourly_precipitation', 'wind_speed', 'wind_direction', 'snow_level'])
const CATEGORIES = new Set<unknown>(['favorable', 'mixed', 'unfavorable', 'incomplete'])
const LIMITED_CATEGORIES = new Set<unknown>(['mixed', 'unfavorable'])
const REFUSALS: Record<number, ReadonlySet<unknown>> = {
  400: new Set(['invalid_request']),
  422: new Set(['outside_galicia']),
  503: new Set(['eligibility_unavailable', 'busy']),
}

function isObject(value: unknown): value is Fields {
  return typeof value === 'object' && value !== null
}

const isFiniteNumber = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value)
const isNonEmptyText = (value: unknown) => typeof value === 'string' && value.length > 0
const isAge = (value: unknown) => isFiniteNumber(value) && value >= 0
const isWithin = (value: unknown, bound: number) => isFiniteNumber(value) && Math.abs(value) <= bound

function isCoordinate(value: unknown): boolean {
  return isObject(value) && isWithin(value.latitude, 90) && isWithin(value.longitude, 180)
}

const isEffectivePoint = (value: unknown): value is Fields => (
  isObject(value) && EFFECTIVE_VARIABLES.has(value.variable) && isCoordinate(value.coordinate)
)

/** The queried coordinate and each supplied variable's effective one; absent variables have no entry. */
function isPresentedPoint(value: unknown): boolean {
  if (!isObject(value) || !isCoordinate(value.forecastCoordinate) || !Array.isArray(value.effectivePoints)) {
    return false
  }
  const effective: unknown[] = value.effectivePoints
  return effective.every(isEffectivePoint) && new Set(effective.map((item) => item.variable)).size === effective.length
}

function isPresentedRun(value: unknown): boolean {
  return isObject(value)
    && isNonEmptyText(value.model)
    && isNonEmptyText(value.grid)
    && utcInstantMs(value.referenceTime) !== undefined
    && isAge(value.runAgeSeconds)
    && Array.isArray(value.warnings)
    && value.warnings.every((warning) => isObject(warning) && warning.code === 'stale_run' && isAge(warning.ageSeconds))
}

/** The principal limiter shares its window's category; its shape and point are part of the evidence. */
function isPrincipalLimiter(value: unknown, category: unknown): boolean {
  return isObject(value) && value.category === category
}

/** Returns the candidate's start, or undefined when it is not a presentable window of `hours`. */
function presentedStart(value: unknown, hours: LocationDurationHours): number | undefined {
  if (!isObject(value) || !CATEGORIES.has(value.category)) {
    return undefined
  }
  const start = utcInstantMs(value.start)
  const end = utcInstantMs(value.end)
  if (start === undefined || end === undefined || start % HOUR_MS !== 0
    || end - start !== hours * HOUR_MS) {
    return undefined
  }
  const limitPresented = LIMITED_CATEGORIES.has(value.category)
    ? isPrincipalLimiter(value.limitingCondition, value.category)
    : value.limitingCondition === undefined
  return limitPresented && isPresentedLocationEvidence(value) ? start : undefined
}

/** Whether there is at least one candidate, every one presentable, with strictly increasing starts. */
function hasChronologicalCandidates(candidates: unknown, hours: LocationDurationHours): boolean {
  if (!Array.isArray(candidates) || candidates.length === 0) {
    return false
  }
  let previous = -Infinity
  for (const candidate of candidates) {
    const start = presentedStart(candidate, hours)
    if (start === undefined || start <= previous) {
      return false
    }
    previous = start
  }
  return true
}

function isRunBearing(outcome: Fields): boolean {
  return isNonEmptyText(outcome.policyVersion) && isPresentedRun(outcome.forecast) && isPresentedPoint(outcome.point)
}

function hasNoCandidates(outcome: Fields): boolean {
  return Array.isArray(outcome.candidates) && outcome.candidates.length === 0
}

function isRunless(outcome: Fields): boolean {
  return outcome.forecast === undefined && outcome.candidates === undefined && outcome.point === undefined
}

function isPresentedOutcome(value: unknown, hours: LocationDurationHours): boolean {
  if (!isObject(value)) {
    return false
  }
  switch (value.status) {
    case 'ready':
      return isRunBearing(value) && hasChronologicalCandidates(value.candidates, hours)
    case 'no_forecast':
      return (value.reason === 'no_usable_run' && isRunless(value))
        || (value.reason === 'no_horizon' && isRunBearing(value) && hasNoCandidates(value))
    case 'insufficient_horizon':
      return value.reason === 'horizon_shorter_than_duration' && isRunBearing(value) && hasNoCandidates(value)
    case 'temporary_failure':
      return isRunless(value)
    default:
      return false
  }
}

function isResponseFor(body: unknown, selected: Coordinate, hours: LocationDurationHours): body is LocationEvaluationResponse {
  return isObject(body)
    && isObject(body.selected)
    && body.selected.latitude === selected.latitude
    && body.selected.longitude === selected.longitude
    && body.durationHours === hours
    && utcInstantMs(body.consultedAt) !== undefined
    && isPresentedOutcome(body.evaluation, hours)
}

type GeneratedResult = Awaited<ReturnType<typeof evaluateLocation>>

function classify(result: GeneratedResult, selected: Coordinate, hours: LocationDurationHours): LocationRequestOutcome {
  const status = result.response?.status
  if (status === undefined) {
    return { kind: 'failed', cause: 'network' }
  }
  // The generated client sets error only on refusals and unreadable bodies.
  if (!('error' in result)) {
    return isResponseFor(result.data, selected, hours)
      ? { kind: 'evaluated', response: result.data }
      : { kind: 'failed', cause: 'unexpected_response' }
  }
  const error: unknown = result.error
  const code = isObject(error) ? error.code : undefined
  return REFUSALS[status]?.has(code)
    ? { kind: 'refused', code: code as LocationRefusal }
    : { kind: 'failed', cause: 'unexpected_response' }
}

/**
 * Consults the evaluation of a confirmed coordinate for `durationHours` once,
 * recognizing only an answer for that coordinate and duration. Resolves
 * aborted when `signal` aborts before settlement, without a request when it
 * already has; never rejects.
 */
export async function requestLocationEvaluation(
  selected: Coordinate,
  signal: AbortSignal,
  durationHours: LocationDurationHours = DEFAULT_LOCATION_DURATION_HOURS,
): Promise<LocationRequestOutcome> {
  if (signal.aborted) {
    return { kind: 'aborted' }
  }
  const transport = new AbortController()
  let timedOut = false
  const cancel = () => transport.abort()
  const deadline = setTimeout(() => {
    timedOut = true
    transport.abort()
  }, LOCATION_REQUEST_DEADLINE_MS)
  signal.addEventListener('abort', cancel)
  try {
    const result = await evaluateLocation({
      body: { latitude: selected.latitude, longitude: selected.longitude, durationHours },
      signal: transport.signal,
    })
    if (signal.aborted) {
      return { kind: 'aborted' }
    }
    return timedOut ? { kind: 'failed', cause: 'timeout' } : classify(result, selected, durationHours)
  } finally {
    clearTimeout(deadline)
    signal.removeEventListener('abort', cancel)
  }
}
