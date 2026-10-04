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
 * reaches state. Focus belongs to the component; a retry or refresh result
 * exposes `owns()` so a deferred focus move can confirm the consultation is
 * current.
 *
 * A manual refresh is offered only while a recognized evaluation other than
 * a temporary failure is shown (the retained pair). While it is pending the
 * pair stays shown untouched. A recognized non-temporary answer replaces the
 * whole pair; 400/404 clears it as unavailable; any other answer (transport,
 * HTTP, invalid publication or evaluation, or temporary_failure even with a
 * new token) keeps the earlier pair and marks the update as failed.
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

/** Whether a manual refresh is pending and how the latest one ended. */
export type RefreshProgress = 'idle' | 'updating' | 'updated' | 'failed'

/** How a manual refresh ended: replaced, kept after a failure, or unavailable. */
export type RefreshSettlement = {
  result: 'updated' | 'failed' | 'unavailable'
  /** What `holdsFocus` reported just before the settlement was applied. */
  heldFocus: boolean
  /** Whether no route change or unmount has happened since settlement. */
  owns: () => boolean
}

/** A settled consultation outcome and whether its consultation is still current. */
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
  // The latest manual refresh; any other settlement or opening resets it.
  const refreshState = ref<RefreshProgress>('idle')
  let activeRequest: AbortController | undefined
  // Identifies the current consultation; a route change or unmount replaces it.
  let consultation = 0

  const shownPublication = computed(() => (state.value === 'shown' ? publication.value : undefined))
  const shownEvaluation = computed(() => {
    const view = evaluationView.value
    return state.value === 'shown' && view.kind === 'evaluated' ? view.evaluation : undefined
  })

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

  // Settles a request that was not cancelled. A route change may still start
  // after it settles and before the caller resumes, so callers apply the
  // outcome only while `owns()` holds.
  async function consultCurrent(): Promise<RetrySettlement | undefined> {
    const owner = consultation
    const outcome = await consult()
    return outcome && { outcome, owns: () => owner === consultation }
  }

  /** Applies a settled outcome; callers decide focus before or after. */
  function show(outcome: ConsultationOutcome): void {
    refreshState.value = 'idle'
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
    refreshState.value = 'idle'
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
    const settled = await consultCurrent()
    if (settled?.owns()) {
      show(settled.outcome)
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
    if (kind === 'evaluation') {
      evaluationView.value = { kind: 'loading', retrying: true }
    }
    const settled = await consultCurrent()
    return settled?.owns() ? settled : undefined
  }

  /**
   * Consults again for the shown recognized evaluation. Resolves undefined
   * when nothing is refreshable, a request is already active or the result
   * was superseded. `holdsFocus` is read at settlement, before the DOM can
   * change, so the caller knows whether its control still owned focus.
   */
  async function refresh(holdsFocus: () => boolean): Promise<RefreshSettlement | undefined> {
    const retained = shownEvaluation.value
    if (activeRequest !== undefined || retained === undefined || retained.outcome.status === 'temporary_failure') {
      return undefined
    }
    refreshState.value = 'updating'
    const current = await consultCurrent()
    if (!current?.owns()) {
      return undefined
    }
    const { outcome } = current
    const settled = { heldFocus: holdsFocus(), owns: current.owns }
    if (outcome.kind === 'unavailable') {
      show(outcome)
      return { result: 'unavailable', ...settled }
    }
    const recognized = outcome.kind === 'shown' ? outcome.evaluation : undefined
    if (recognized === undefined || recognized.outcome.status === 'temporary_failure') {
      refreshState.value = 'failed'
      return { result: 'failed', ...settled }
    }
    show(outcome)
    refreshState.value = 'updated'
    return { result: 'updated', ...settled }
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

  return {
    state,
    evaluationView,
    replaced,
    requesting,
    refreshState,
    shownPublication,
    shownEvaluation,
    show,
    retry,
    refresh,
  }
}
