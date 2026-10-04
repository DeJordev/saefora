/**
 * Sole owner of the live getRouteEvaluation consultation behind one route
 * detail, together with the publication/evaluation pair it shows.
 *
 * A static publication for the same route is shown at once; every valid
 * opening then makes one joint consultation after mounting. A valid response
 * replaces facts, token and evaluation together; a valid publication with a
 * malformed evaluation keeps only its facts; withdrawal or a whole-operation
 * failure removes the earlier pair. A malformed id is unavailable without a
 * request.
 *
 * One AbortController and one consultation counter govern opening and every
 * explicit retry: at most one request is active, a route change or unmount
 * aborts it and invalidates its settlement, and a superseded settlement never
 * reaches state. Focus belongs to the component; a retry result exposes
 * `owns()` so a deferred focus move can confirm the consultation is current.
 */
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'

import { getRouteEvaluation } from '../../generated'
import { routeEvaluation, type EvaluationView, type RouteEvaluation } from './route-evaluation'
import { isRouteId, type RoutePublication } from './route-publication'

export type DetailState = 'loading' | 'shown' | 'unavailable' | 'error'

export type ConsultationOutcome =
  | { kind: 'shown', publication: RoutePublication, evaluation: RouteEvaluation | undefined }
  | { kind: 'unavailable' }
  | { kind: 'error' }

/** Which explicit control asked for a repeated consultation. */
export type RetryKind = 'route' | 'evaluation'

/** A retry outcome that still owns the consultation when it settled. */
export interface RetrySettlement {
  outcome: ConsultationOutcome
  /** Whether no route change or unmount has happened since settlement. */
  owns: () => boolean
}

/** Identifies the detail being consulted; read reactively. */
export interface ConsultationSource {
  routeId: () => string
  /** Guarded static publication; used only when it belongs to routeId. */
  initial: () => RoutePublication | undefined
}

async function requestRoute(routeId: string, signal: AbortSignal): Promise<ConsultationOutcome> {
  try {
    const result = await getRouteEvaluation({ path: { routeId }, signal })
    // 400 cannot name a route and 404 is the generic unavailable answer.
    const status = result.response?.status
    if (status === 404 || status === 400) {
      return { kind: 'unavailable' }
    }
    const current = result.error === undefined ? routeEvaluation(result.data, routeId) : undefined
    return current === undefined ? { kind: 'error' } : { kind: 'shown', ...current }
  } catch {
    return { kind: 'error' }
  }
}

/**
 * Opens the route from `source`, consults it after mounting and again on each
 * route or initial-publication change, and cancels on unmount.
 */
export function useRouteDetailConsultation(source: ConsultationSource) {
  const state = ref<DetailState>('loading')
  const publication = shallowRef<RoutePublication>()
  const evaluationView = shallowRef<EvaluationView>({ kind: 'loading', retrying: false })
  // The latest response replaced a different shown publication.
  const replaced = ref(false)
  const requesting = ref(false)
  let activeRequest: AbortController | undefined
  // Identifies the current consultation; a route change or unmount replaces it.
  let consultation = 0

  const shownPublication = computed(() => (state.value === 'shown' ? publication.value : undefined))

  function cancel(): void {
    activeRequest?.abort()
    activeRequest = undefined
    requesting.value = false
  }

  // Resolves the outcome only while this request still owns the consultation.
  async function consult(): Promise<ConsultationOutcome | undefined> {
    const request = new AbortController()
    activeRequest = request
    requesting.value = true
    const outcome = await requestRoute(source.routeId(), request.signal)
    if (activeRequest !== request) {
      return undefined
    }
    activeRequest = undefined
    requesting.value = false
    return outcome
  }

  /** Applies a settled outcome; callers decide focus before or after. */
  function show(outcome: ConsultationOutcome): void {
    const shownToken = shownPublication.value?.publicationToken
    if (outcome.kind !== 'shown') {
      publication.value = undefined
      replaced.value = false
      state.value = outcome.kind
      return
    }
    replaced.value = shownToken !== undefined && shownToken !== outcome.publication.publicationToken
    publication.value = outcome.publication
    evaluationView.value = outcome.evaluation === undefined
      ? { kind: 'invalid' }
      : { kind: 'evaluated', evaluation: outcome.evaluation }
    state.value = 'shown'
  }

  // Starts a consultation of the current route without touching focus.
  function open(): void {
    cancel()
    consultation += 1
    publication.value = undefined
    replaced.value = false
    evaluationView.value = { kind: 'loading', retrying: false }
    const routeId = source.routeId()
    if (!isRouteId(routeId)) {
      state.value = 'unavailable'
      return
    }
    const initial = source.initial()
    if (initial?.route.id === routeId) {
      publication.value = initial
      state.value = 'shown'
      return
    }
    state.value = 'loading'
  }

  async function openLive(): Promise<void> {
    if (!isRouteId(source.routeId())) {
      return
    }
    const owner = consultation
    const outcome = await consult()
    // A route change may start after the request settles but before this resumes.
    if (outcome !== undefined && owner === consultation) {
      show(outcome)
    }
  }

  /**
   * Repeats the joint consultation for an explicit retry. Resolves undefined
   * when a request is already active or the result was superseded; otherwise
   * the caller applies the outcome with `show` after reading focus.
   */
  async function retry(kind: RetryKind): Promise<RetrySettlement | undefined> {
    if (activeRequest !== undefined) {
      return undefined
    }
    const owner = consultation
    if (kind === 'evaluation') {
      evaluationView.value = { kind: 'loading', retrying: true }
    }
    const outcome = await consult()
    if (outcome === undefined || owner !== consultation) {
      return undefined
    }
    return { outcome, owns: () => owner === consultation }
  }

  open()

  watch([source.routeId, source.initial], () => {
    open()
    void openLive()
  })

  onMounted(() => {
    void openLive()
  })

  onBeforeUnmount(() => {
    cancel()
    consultation += 1
  })

  return { state, publication, evaluationView, replaced, requesting, shownPublication, show, retry }
}
