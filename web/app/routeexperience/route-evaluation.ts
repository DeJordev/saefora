/**
 * Runtime recognition of a live route evaluation response. Static generation
 * keeps only route facts (route-publication.ts); the evaluation exists only
 * in the browser, after a live consultation, and is recognized here.
 *
 * The publication and the evaluation are recognized separately: a valid
 * publication with a malformed evaluation keeps its facts and drops the whole
 * evaluation, so a candidate list never renders partially or with a changed
 * category. Validation covers the fields the evaluation summary presents —
 * status, reason, duration, candidate instants, categories and the principal
 * limit's indicator. Other evidence (policy, run, points, indicators,
 * absences, warnings) is preserved unchanged and is not validated here.
 */
import type { CandidateWindow, RouteEvaluationOutcome } from '../../generated/types.gen'
import { routePublication, type RoutePublication } from './route-publication'

/** The evaluated duration and outcome of one publication, as the server supplied them. */
export type RouteEvaluation = {
  /** Ceiling in hours of the route's intended duration. */
  durationHours: number
  outcome: RouteEvaluationOutcome
}

/**
 * What the evaluation summary presents: a consultation in progress (an
 * explicit retry keeps its control mounted), a recognized evaluation of any
 * outcome, or a valid publication whose evaluation was malformed.
 */
export type EvaluationView =
  | { kind: 'loading', retrying: boolean }
  | { kind: 'evaluated', evaluation: RouteEvaluation }
  | { kind: 'invalid' }

/** A recognized publication and, when it is presentable, its evaluation. */
export type RecognizedRouteEvaluation = {
  publication: RoutePublication
  evaluation: RouteEvaluation | undefined
}

/** Mirrors the server's longest evaluated rounded duration, which unsupported_duration reports. */
const MAX_DURATION_HOURS = 12
const HOUR_MS = 3_600_000
// Go serializes UTC instants this way; seconds may carry a fraction.
const UTC_INSTANT = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/
const CATEGORIES = new Set(['favorable', 'mixed', 'unfavorable', 'incomplete'])
const LIMITED_CATEGORIES = new Set(['mixed', 'unfavorable'])
const INDICATORS = new Set(['precipitation', 'wind', 'temperature', 'daylight'])

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

/** Returns the epoch milliseconds of a real UTC calendar instant, or undefined. */
function instantMs(value: unknown): number | undefined {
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

function isPresentedCandidate(value: unknown, durationHours: number): value is CandidateWindow {
  if (!isObject(value) || typeof value.category !== 'string' || !CATEGORIES.has(value.category)) {
    return false
  }
  const start = instantMs(value.start)
  const end = instantMs(value.end)
  if (start === undefined || end === undefined || start % HOUR_MS !== 0 || end - start !== durationHours * HOUR_MS) {
    return false
  }
  if (!LIMITED_CATEGORIES.has(value.category)) {
    return value.limitingCondition === undefined
  }
  const limit = value.limitingCondition
  return isObject(limit) && typeof limit.indicator === 'string' && INDICATORS.has(limit.indicator)
}

function hasPresentedCandidates(outcome: Record<string, unknown>, durationHours: number): boolean {
  const candidates = outcome.candidates
  return Array.isArray(candidates)
    && candidates.length > 0
    && candidates.every((candidate) => isPresentedCandidate(candidate, durationHours))
}

function hasNoCandidates(outcome: Record<string, unknown>): boolean {
  return Array.isArray(outcome.candidates) && outcome.candidates.length === 0
}

function isSupportedOutcome(outcome: Record<string, unknown>, durationHours: number): boolean {
  switch (outcome.status) {
    case 'ready':
      return hasPresentedCandidates(outcome, durationHours)
    case 'no_forecast':
      return (outcome.reason === 'no_promoted_run' && outcome.candidates === undefined)
        || (outcome.reason === 'no_horizon' && hasNoCandidates(outcome))
    case 'insufficient_horizon':
      return outcome.reason === 'horizon_shorter_than_duration' && hasNoCandidates(outcome)
    case 'temporary_failure':
      return outcome.candidates === undefined
    default:
      return false
  }
}

function isPresentedOutcome(value: unknown, durationHours: number): value is RouteEvaluationOutcome {
  if (!isObject(value)) {
    return false
  }
  if (durationHours > MAX_DURATION_HOURS) {
    return value.status === 'unsupported_duration'
      && value.maximumDurationHours === MAX_DURATION_HOURS
      && value.candidates === undefined
  }
  return isSupportedOutcome(value, durationHours)
}

/**
 * Recognizes a route evaluation response body for the requested route.
 * Returns undefined when the publication itself is not valid; otherwise the
 * publication with its evaluation, or with no evaluation when the duration
 * disagrees with the route's minutes or any presented field is malformed.
 */
export function routeEvaluation(body: unknown, routeId: string): RecognizedRouteEvaluation | undefined {
  const publication = routePublication(body, routeId)
  if (publication === undefined || !isObject(body)) {
    return undefined
  }
  const durationHours = body.evaluationDurationHours
  const coherent = durationHours === Math.ceil(publication.route.intendedDurationMinutes / 60)
  if (!coherent || !isPresentedOutcome(body.evaluation, durationHours)) {
    return { publication, evaluation: undefined }
  }
  return { publication, evaluation: { durationHours, outcome: body.evaluation } }
}
