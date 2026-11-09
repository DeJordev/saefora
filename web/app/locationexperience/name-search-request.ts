/**
 * One bounded searchGeographicNames request and the runtime recognition of
 * its answer. The submitted draft is trimmed and validated as the server
 * does, without normalization; an invalid draft is refused without a
 * request. The caller owns cancellation; this module adds a finite browser
 * deadline above the server's 5-second search budget and releases its timer
 * and caller listener on every outcome. Cancellation and the deadline win
 * over a transport that settles afterwards. Nothing is retried, logged or
 * stored, and neither the text nor a raw error reaches the outcome.
 *
 * Recognition keeps the server's order and checks every result's source,
 * identifier, kind, labels and, for NGBE only, its point. A response that
 * disagrees anywhere is unexpected as a whole, so no partial list is ever
 * presented as complete, empty or incomplete. A recognized point is search
 * metadata only, never authority to confirm a location.
 */
import { searchGeographicNames } from '../../generated'
import type { GeographicNameSearchApiError, GeographicNameSearchResponse } from '../../generated/types.gen'

/** Browser bound for one search, above the server's 5-second search budget. */
const NAME_SEARCH_DEADLINE_MS = 10_000

const MIN_TEXT_CODE_POINTS = 2
const MAX_TEXT_CODE_POINTS = 100
const MAX_RESULTS = 10

export type NameSearchRefusal = GeographicNameSearchApiError['code']

/** Why a search produced no results or refusal the page can present. */
export type NameSearchFailure = 'unexpected_response' | 'network' | 'timeout'

export type NameSearchOutcome =
  | { kind: 'found', response: GeographicNameSearchResponse }
  | { kind: 'refused', code: NameSearchRefusal }
  | { kind: 'failed', cause: NameSearchFailure }
  | { kind: 'aborted' }

type Fields = Record<string, unknown>

const EDGE_SPACE = /^\p{White_Space}+|\p{White_Space}+$/gu
// Controls are rejected like the server; unpaired surrogates are malformed Unicode.
const FORBIDDEN_CHARACTER = /[\p{Cc}\p{Cs}]/u
const POPULATION_ID = /^[A-Za-z0-9_.:-]{1,64}$/
const NGBE_ID = /^[0-9]{1,20}$/
const NGBE_CLASS = /^[1-9][0-9]*(\.[1-9][0-9]*){0,2}$/
const REFUSALS: Record<number, ReadonlySet<unknown>> = {
  400: new Set(['invalid_request']),
  503: new Set(['source_unavailable', 'busy']),
}

function isObject(value: unknown): value is Fields {
  return typeof value === 'object' && value !== null
}

const matches = (value: unknown, pattern: RegExp) => typeof value === 'string' && pattern.test(value)
const isLabel = (value: unknown) => typeof value === 'string' && value.length > 0
const isOptionalLabel = (value: unknown) => value === undefined || isLabel(value)
const isWithin = (value: unknown, bound: number) => typeof value === 'number' && Number.isFinite(value) && Math.abs(value) <= bound

/**
 * Returns the text a draft submits: trimmed of Unicode white space, 2–100
 * code points, without controls or malformed Unicode. Undefined when the
 * server would refuse it, so no request is made.
 */
export function submittedSearchText(draft: string): string | undefined {
  const text = draft.replace(EDGE_SPACE, '')
  const length = [...text].length
  if (length < MIN_TEXT_CODE_POINTS || length > MAX_TEXT_CODE_POINTS || FORBIDDEN_CHARACTER.test(text)) {
    return undefined
  }
  return text
}

function isCoordinate(value: unknown): boolean {
  return isObject(value) && isWithin(value.latitude, 90) && isWithin(value.longitude, 180)
}

function hasLabels(candidate: Fields): boolean {
  return isLabel(candidate.name) && isOptionalLabel(candidate.municipality) && isOptionalLabel(candidate.province)
}

function isPopulation(candidate: Fields): boolean {
  return matches(candidate.id, POPULATION_ID)
    && isObject(candidate.kind) && candidate.kind.code === 'population'
    && candidate.coordinate === undefined
}

function isNgbe(candidate: Fields): boolean {
  return matches(candidate.id, NGBE_ID)
    && isObject(candidate.kind) && candidate.kind.code === 'ngbe' && matches(candidate.kind.ngbeCode, NGBE_CLASS)
    && isCoordinate(candidate.coordinate)
}

function isCandidate(value: unknown): boolean {
  if (!isObject(value) || !hasLabels(value)) {
    return false
  }
  switch (value.source) {
    case 'cartociudad_population':
      return isPopulation(value)
    case 'ngbe':
      return isNgbe(value)
    default:
      return false
  }
}

function isSearchResponse(body: unknown): body is GeographicNameSearchResponse {
  return isObject(body)
    && typeof body.mayBeIncomplete === 'boolean'
    && Array.isArray(body.results)
    && body.results.length <= MAX_RESULTS
    && body.results.every(isCandidate)
}

type GeneratedResult = Awaited<ReturnType<typeof searchGeographicNames>>

function classify(result: GeneratedResult): NameSearchOutcome {
  const status = result.response?.status
  if (status === undefined) {
    return { kind: 'failed', cause: 'network' }
  }
  // The generated client sets error only on refusals and unreadable bodies.
  if (!('error' in result)) {
    return status === 200 && isSearchResponse(result.data)
      ? { kind: 'found', response: result.data }
      : { kind: 'failed', cause: 'unexpected_response' }
  }
  const error: unknown = result.error
  const code = isObject(error) ? error.code : undefined
  return REFUSALS[status]?.has(code)
    ? { kind: 'refused', code: code as NameSearchRefusal }
    : { kind: 'failed', cause: 'unexpected_response' }
}

/**
 * Searches geographic names for a submitted draft once. Resolves refused
 * invalid_request without a request when the draft is invalid, and aborted
 * when `signal` aborts before settlement, without a request when it already
 * has; never rejects.
 */
export async function requestGeographicNameSearch(draft: string, signal: AbortSignal): Promise<NameSearchOutcome> {
  if (signal.aborted) {
    return { kind: 'aborted' }
  }
  const text = submittedSearchText(draft)
  if (text === undefined) {
    return { kind: 'refused', code: 'invalid_request' }
  }
  const transport = new AbortController()
  let timedOut = false
  const cancel = () => transport.abort()
  const deadline = setTimeout(() => {
    timedOut = true
    transport.abort()
  }, NAME_SEARCH_DEADLINE_MS)
  signal.addEventListener('abort', cancel)
  try {
    const result = await searchGeographicNames({ body: { text }, signal: transport.signal })
    if (signal.aborted) {
      return { kind: 'aborted' }
    }
    return timedOut ? { kind: 'failed', cause: 'timeout' } : classify(result)
  } finally {
    clearTimeout(deadline)
    signal.removeEventListener('abort', cancel)
  }
}
