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
 * version and run, and each candidate's instants, category and principal
 * limiting condition. A response that disagrees anywhere is unexpected as a
 * whole, so no partial candidate list is ever presented. Unpresented evidence
 * (indicators, provenance points) passes through unvalidated.
 */
import { evaluateLocation } from '../../generated'
import type { Coordinate, LocationApiError, LocationEvaluationResponse } from '../../generated/types.gen'

/** The only duration this delivery stage consults. */
export const LOCATION_DURATION_HOURS = 2

/** Browser bound for one consultation, above the server's 8-second evaluation budget. */
export const LOCATION_REQUEST_DEADLINE_MS = 10_000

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
const UTC_INSTANT = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/
const CATEGORIES = new Set<unknown>(['favorable', 'mixed', 'unfavorable', 'incomplete'])
const LIMITED_CATEGORIES = new Set<unknown>(['mixed', 'unfavorable'])
const REFUSALS: Record<number, ReadonlySet<unknown>> = {
  400: new Set(['invalid_request']),
  422: new Set(['outside_galicia']),
  503: new Set(['eligibility_unavailable', 'busy']),
}

function isObject(value: unknown): value is Fields {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

const isFiniteNumber = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value)
const isNonEmptyText = (value: unknown) => typeof value === 'string' && value.length > 0
const isAge = (value: unknown) => isFiniteNumber(value) && value >= 0

/** Epoch milliseconds of a real UTC calendar instant, or undefined. */
function utcInstantMs(value: unknown): number | undefined {
  if (typeof value !== 'string' || !UTC_INSTANT.test(value)) {
    return undefined
  }
  const ms = Date.parse(value)
  // Date.parse rolls impossible days over; the round trip rejects them.
  if (!Number.isFinite(ms) || new Date(ms).toISOString().slice(0, 10) !== value.slice(0, 10)) {
    return undefined
  }
  return ms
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

function hasLimiterValue(limit: Fields): boolean {
  switch (limit.indicator) {
    case 'daylight':
      // Only an unfavourable window that reaches the next UTC date omits both solar times.
      if (limit.sunrise === undefined && limit.sunset === undefined) {
        return limit.category === 'unfavorable'
      }
      return utcInstantMs(limit.sunrise) !== undefined && utcInstantMs(limit.sunset) !== undefined
    case 'wind':
      return isFiniteNumber(limit.value)
        && (limit.windDirectionDegrees === undefined || isFiniteNumber(limit.windDirectionDegrees))
    case 'precipitation':
    case 'temperature':
      return isFiniteNumber(limit.value)
    default:
      return false
  }
}

/** The principal limiter shares its window's category, at the location's only point. */
function isPrincipalLimiter(value: unknown, category: unknown): boolean {
  return isObject(value)
    && value.category === category
    && value.pointOrder === 1
    && utcInstantMs(value.instant) !== undefined
    && hasLimiterValue(value)
}

/** Returns the candidate's start, or undefined when it is not presentable. */
function presentedStart(value: unknown): number | undefined {
  if (!isObject(value) || !CATEGORIES.has(value.category)) {
    return undefined
  }
  const start = utcInstantMs(value.start)
  const end = utcInstantMs(value.end)
  if (start === undefined || end === undefined || start % HOUR_MS !== 0
    || end - start !== LOCATION_DURATION_HOURS * HOUR_MS) {
    return undefined
  }
  const limited = LIMITED_CATEGORIES.has(value.category)
  const presentable = limited ? isPrincipalLimiter(value.limitingCondition, value.category) : value.limitingCondition === undefined
  return presentable ? start : undefined
}

/** Whether every candidate is presentable and their starts strictly increase. */
function hasChronologicalCandidates(candidates: unknown, minimum: number): boolean {
  if (!Array.isArray(candidates) || candidates.length < minimum) {
    return false
  }
  let previous = -Infinity
  for (const candidate of candidates) {
    const start = presentedStart(candidate)
    if (start === undefined || start <= previous) {
      return false
    }
    previous = start
  }
  return true
}

function isRunBearing(outcome: Fields, minimumCandidates: number): boolean {
  return isNonEmptyText(outcome.policyVersion)
    && isPresentedRun(outcome.forecast)
    && hasChronologicalCandidates(outcome.candidates, minimumCandidates)
}

function isRunless(outcome: Fields): boolean {
  return outcome.forecast === undefined && outcome.candidates === undefined
}

function isPresentedOutcome(value: unknown): boolean {
  if (!isObject(value)) {
    return false
  }
  switch (value.status) {
    case 'ready':
      return isRunBearing(value, 1)
    case 'no_forecast':
      return (value.reason === 'no_usable_run' && isRunless(value))
        || (value.reason === 'no_horizon' && isRunBearing(value, 0) && (value.candidates as unknown[]).length === 0)
    case 'insufficient_horizon':
      return value.reason === 'horizon_shorter_than_duration'
        && isRunBearing(value, 0) && (value.candidates as unknown[]).length === 0
    case 'temporary_failure':
      return isRunless(value)
    default:
      return false
  }
}

function isResponseFor(body: unknown, selected: Coordinate): body is LocationEvaluationResponse {
  return isObject(body)
    && isObject(body.selected)
    && body.selected.latitude === selected.latitude
    && body.selected.longitude === selected.longitude
    && body.durationHours === LOCATION_DURATION_HOURS
    && utcInstantMs(body.consultedAt) !== undefined
    && isPresentedOutcome(body.evaluation)
}

type GeneratedResult = Awaited<ReturnType<typeof evaluateLocation>>

function classify(result: GeneratedResult, selected: Coordinate): LocationRequestOutcome {
  const status = result.response?.status
  if (status === undefined) {
    return { kind: 'failed', cause: 'network' }
  }
  // The generated client sets error only on refusals and unreadable bodies.
  if (!('error' in result)) {
    return isResponseFor(result.data, selected)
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
 * Consults the 2-hour evaluation of a confirmed coordinate once. Resolves
 * aborted when `signal` aborts before settlement, without a request when it
 * already has; never rejects.
 */
export async function requestLocationEvaluation(selected: Coordinate, signal: AbortSignal): Promise<LocationRequestOutcome> {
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
      body: { latitude: selected.latitude, longitude: selected.longitude, durationHours: LOCATION_DURATION_HOURS },
      signal: transport.signal,
    })
    if (signal.aborted) {
      return { kind: 'aborted' }
    }
    return timedOut ? { kind: 'failed', cause: 'timeout' } : classify(result, selected)
  } finally {
    clearTimeout(deadline)
    signal.removeEventListener('abort', cancel)
  }
}
