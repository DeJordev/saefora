/**
 * Runtime recognition of a live route evaluation response. Static generation
 * keeps only route facts (route-publication.ts); the evaluation exists only
 * in the browser, after a live consultation, and is recognized here.
 *
 * The publication and the evaluation are recognized separately: a valid
 * publication with a malformed evaluation keeps its facts and drops the whole
 * evaluation, so a candidate list never renders partially or with a changed
 * category. Validation covers the fields the evaluation presents — status,
 * reason, duration, consultation instant, the applied policy version and the
 * run of each run-bearing outcome, candidate instants and categories, and each
 * candidate's condition evidence (candidate-evidence.ts). Any nonempty policy
 * version is recognized, including one the page cannot explain. Supplied ages
 * are only checked as finite and nonnegative: they need not equal any
 * timestamp difference. Unpresented fields (evaluation points) are preserved
 * unchanged and are not validated here.
 */
import type {
  CandidateWindow, InsufficientHorizonEvaluation, NoForecastEvaluation, ReadyEvaluation, RouteEvaluationOutcome,
} from '../../generated/types.gen'
import { isPresentedEvidence, utcInstantMs } from '../hikingevaluation/candidate-evidence'
import { routePublication, type RoutePublication } from './route-publication'

/** The evaluated duration and outcome of one publication, as the server supplied them. */
export type RouteEvaluation = {
  /** Ceiling in hours of the route's intended duration. */
  durationHours: number
  /** UTC instant at which the server consulted the forecast. */
  consultedAt: string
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
const CATEGORIES = new Set(['favorable', 'mixed', 'unfavorable', 'incomplete'])
const LIMITED_CATEGORIES = new Set(['mixed', 'unfavorable'])

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

const isNonEmptyText = (value: unknown) => typeof value === 'string' && value.length > 0
const isAge = (value: unknown) => typeof value === 'number' && Number.isFinite(value) && value >= 0

function isRunWarning(value: unknown): boolean {
  return isObject(value) && value.code === 'stale_run' && isAge(value.ageSeconds)
}

function isPresentedRun(value: unknown): boolean {
  return isObject(value)
    && isNonEmptyText(value.model)
    && isNonEmptyText(value.grid)
    && utcInstantMs(value.referenceTime) !== undefined
    && isAge(value.runAgeSeconds)
    && Array.isArray(value.warnings)
    && value.warnings.every(isRunWarning)
}

function isPresentedEvaluation(outcome: Record<string, unknown>): boolean {
  return isNonEmptyText(outcome.policyVersion) && isPresentedRun(outcome.forecast)
}

function isPresentedCandidate(value: unknown, durationHours: number): value is CandidateWindow {
  if (!isObject(value) || typeof value.category !== 'string' || !CATEGORIES.has(value.category)) {
    return false
  }
  const start = utcInstantMs(value.start)
  const end = utcInstantMs(value.end)
  if (start === undefined || end === undefined || start % HOUR_MS !== 0 || end - start !== durationHours * HOUR_MS) {
    return false
  }
  const limited = value.limitingCondition !== undefined
  return limited === LIMITED_CATEGORIES.has(value.category) && isPresentedEvidence(value)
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
      return isPresentedEvaluation(outcome) && hasPresentedCandidates(outcome, durationHours)
    case 'no_forecast':
      return (outcome.reason === 'no_promoted_run' && outcome.candidates === undefined && outcome.forecast === undefined)
        || (outcome.reason === 'no_horizon' && isPresentedEvaluation(outcome) && hasNoCandidates(outcome))
    case 'insufficient_horizon':
      return outcome.reason === 'horizon_shorter_than_duration'
        && isPresentedEvaluation(outcome)
        && hasNoCandidates(outcome)
    case 'temporary_failure':
      return outcome.candidates === undefined && outcome.forecast === undefined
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
      && value.forecast === undefined
      && value.candidates === undefined
  }
  return isSupportedOutcome(value, durationHours)
}

/**
 * Recognizes a route evaluation response body for the requested route.
 * Returns undefined when the publication itself is not valid; otherwise the
 * publication with its evaluation, or with no evaluation when the duration
 * disagrees with the route's minutes or any presented field, including the
 * consultation instant, is malformed.
 */
export function routeEvaluation(body: unknown, routeId: string): RecognizedRouteEvaluation | undefined {
  const publication = routePublication(body, routeId)
  if (publication === undefined || !isObject(body)) {
    return undefined
  }
  const durationHours = body.evaluationDurationHours
  const coherent = durationHours === Math.ceil(publication.route.intendedDurationMinutes / 60)
  const consultedAt = body.consultedAt
  const consulted = typeof consultedAt === 'string' && utcInstantMs(consultedAt) !== undefined
  if (!coherent || !consulted || !isPresentedOutcome(body.evaluation, durationHours)) {
    return { publication, evaluation: undefined }
  }
  return { publication, evaluation: { durationHours, consultedAt, outcome: body.evaluation } }
}

/** An outcome that evaluated a promoted run, and so carries its policy and forecast. */
type RunBearingOutcome = ReadyEvaluation | InsufficientHorizonEvaluation | (NoForecastEvaluation & { reason: 'no_horizon' })

/** Whether the outcome is ready, no_horizon or insufficient_horizon. */
export function isRunBearing(outcome: RouteEvaluationOutcome): outcome is RunBearingOutcome {
  return outcome.status === 'ready' || outcome.status === 'insufficient_horizon'
    || (outcome.status === 'no_forecast' && outcome.reason === 'no_horizon')
}

/** The policy version the server applied; outcomes without a run applied none. */
export function appliedPolicyVersion(evaluation: RouteEvaluation): string | undefined {
  return isRunBearing(evaluation.outcome) ? evaluation.outcome.policyVersion : undefined
}
