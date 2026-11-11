/**
 * One bounded resolveGeographicName request and the runtime recognition of
 * its answer. Only the selected source and identifier are sent, exactly as
 * chosen; a selection whose shape the server would refuse is refused
 * without a request. The caller owns cancellation; this module adds a
 * finite browser deadline above the server's 3-second resolution budget and
 * releases its timer and caller listener on every outcome. Cancellation and
 * the deadline win over a transport that settles afterwards. Nothing is
 * retried, logged or stored, and no raw error reaches the outcome.
 *
 * A success is recognized only when it describes the selected pair with its
 * source's kind, nonempty labels and a finite WGS 84 point other than 0,0;
 * anything else is unexpected as a whole. A recognized point may lie outside
 * Galicia: it prepares coordinates for review and is never confirmation
 * authority or a geographic verdict.
 */
import { resolveGeographicName } from '../../generated'
import type { GeographicNameResolutionApiError, ResolvedGeographicName } from '../../generated/types.gen'

/** Browser bound for one resolution, above the server's 3-second budget. */
const NAME_RESOLUTION_DEADLINE_MS = 10_000

/** The exact source and identifier of a chosen search result. */
export type NameSelection =
  | { source: 'cartociudad_population', id: string }
  | { source: 'ngbe', id: string }

export type NameResolutionRefusal = GeographicNameResolutionApiError['code']

/** Why a resolution produced neither a point nor a refusal the page can present. */
export type NameResolutionFailure = 'unexpected_response' | 'network' | 'timeout'

export type NameResolutionOutcome =
  | { kind: 'resolved', name: ResolvedGeographicName }
  | { kind: 'refused', code: NameResolutionRefusal }
  | { kind: 'failed', cause: NameResolutionFailure }
  | { kind: 'aborted' }

type Fields = Record<string, unknown>

const ID_PATTERNS: Record<NameSelection['source'], RegExp> = {
  cartociudad_population: /^[A-Za-z0-9_.:-]{1,64}$/,
  ngbe: /^[0-9]{1,20}$/,
}
const NGBE_CLASS = /^[1-9][0-9]*(\.[1-9][0-9]*){0,2}$/
const REFUSALS: Record<number, ReadonlySet<unknown>> = {
  400: new Set(['invalid_request']),
  404: new Set(['result_unavailable']),
  503: new Set(['source_unavailable', 'busy']),
}

function isObject(value: unknown): value is Fields {
  return typeof value === 'object' && value !== null
}

const isLabel = (value: unknown) => typeof value === 'string' && value.length > 0
const isOptionalLabel = (value: unknown) => value === undefined || isLabel(value)
const isWithin = (value: unknown, bound: number) => typeof value === 'number' && Number.isFinite(value) && Math.abs(value) <= bound

function isSelection(value: unknown): value is NameSelection {
  if (!isObject(value) || (value.source !== 'cartociudad_population' && value.source !== 'ngbe')) {
    return false
  }
  return typeof value.id === 'string' && ID_PATTERNS[value.source].test(value.id)
}

function isUsablePoint(value: unknown): boolean {
  return isObject(value)
    && isWithin(value.latitude, 90) && isWithin(value.longitude, 180)
    && !(value.latitude === 0 && value.longitude === 0)
}

function hasSourceKind(body: Fields, source: NameSelection['source']): boolean {
  if (!isObject(body.kind)) {
    return false
  }
  return source === 'ngbe'
    ? body.kind.code === 'ngbe' && typeof body.kind.ngbeCode === 'string' && NGBE_CLASS.test(body.kind.ngbeCode)
    : body.kind.code === 'population'
}

function describesSelection(body: unknown, selection: NameSelection): body is ResolvedGeographicName {
  return isObject(body)
    && body.source === selection.source && body.id === selection.id
    && hasSourceKind(body, selection.source)
    && isLabel(body.name) && isOptionalLabel(body.municipality) && isOptionalLabel(body.province)
    && isUsablePoint(body.coordinate)
}

type GeneratedResult = Awaited<ReturnType<typeof resolveGeographicName>>

function classify(result: GeneratedResult, selection: NameSelection): NameResolutionOutcome {
  const status = result.response?.status
  if (status === undefined) {
    return { kind: 'failed', cause: 'network' }
  }
  // The generated client sets error only on refusals and unreadable bodies.
  if (!('error' in result)) {
    return status === 200 && describesSelection(result.data, selection)
      ? { kind: 'resolved', name: result.data }
      : { kind: 'failed', cause: 'unexpected_response' }
  }
  const error: unknown = result.error
  const code = isObject(error) ? error.code : undefined
  return REFUSALS[status]?.has(code)
    ? { kind: 'refused', code: code as NameResolutionRefusal }
    : { kind: 'failed', cause: 'unexpected_response' }
}

/**
 * Resolves a chosen search result once. Resolves refused invalid_request
 * without a request when the selection is malformed, and aborted when
 * `signal` aborts before settlement, without a request when it already has;
 * never rejects.
 */
export async function requestGeographicNameResolution(selection: NameSelection, signal: AbortSignal): Promise<NameResolutionOutcome> {
  if (signal.aborted) {
    return { kind: 'aborted' }
  }
  if (!isSelection(selection)) {
    return { kind: 'refused', code: 'invalid_request' }
  }
  const pair: NameSelection = { source: selection.source, id: selection.id }
  const transport = new AbortController()
  let timedOut = false
  const cancel = () => transport.abort()
  const deadline = setTimeout(() => {
    timedOut = true
    transport.abort()
  }, NAME_RESOLUTION_DEADLINE_MS)
  signal.addEventListener('abort', cancel)
  try {
    const result = await resolveGeographicName({ body: pair, signal: transport.signal })
    if (signal.aborted) {
      return { kind: 'aborted' }
    }
    return timedOut ? { kind: 'failed', cause: 'timeout' } : classify(result, pair)
  } finally {
    clearTimeout(deadline)
    signal.removeEventListener('abort', cancel)
  }
}
