/**
 * Sole owner of the evaluateLocation consultation behind one location page,
 * together with the confirmed selection it belongs to.
 *
 * A consultation takes a snapshot of the coordinate and duration. Starting
 * one publishes that selection and the loading state synchronously, removing
 * the previous outcome before anything is awaited. It first transfers
 * authority to the new consultation and only then aborts the previous
 * request, so a superseded settlement is ignored even if its transport never
 * honours the abort; cancellation only releases resources. Unmounting
 * invalidates the current consultation in the same order. A reset does the
 * same and then clears the selection and returns to idle, so no late outcome
 * restores a result, retry or selection; it writes no history, moves no focus
 * and starts no request. Only the current consultation settles visible state,
 * never focus.
 *
 * A retry consults the current selection again and is admitted only while
 * its settled outcome is temporary; a retry already loading admits no other.
 * Nothing is polled, queued, retried automatically or logged.
 */
import { computed, onBeforeUnmount, shallowRef } from 'vue'

import type { Coordinate, LocationDurationHours } from '../../generated/types.gen'
import { requestLocationEvaluation, type LocationRequestOutcome } from './location-request'

/** What started a consultation; only a retry keeps retry admitted while loading. */
export type ConsultationTrigger = 'confirmation' | 'retry'

export type SettledOutcome = Exclude<LocationRequestOutcome, { kind: 'aborted' }>

export type ConsultationView =
  | { kind: 'idle' }
  | { kind: 'loading', trigger: ConsultationTrigger }
  | { kind: 'settled', outcome: SettledOutcome }

/** The confirmed point and duration a consultation belongs to. */
export interface ConsultationSelection {
  coordinate: Coordinate
  durationHours: LocationDurationHours
}

function isRetryable(outcome: SettledOutcome): boolean {
  switch (outcome.kind) {
    case 'evaluated':
      return outcome.response.evaluation.status === 'temporary_failure'
    case 'refused':
      return outcome.code === 'eligibility_unavailable' || outcome.code === 'busy'
    default:
      return true
  }
}

/** Owns the page's consultations and cancels the current one on unmount. */
export function useLocationConsultation() {
  const selection = shallowRef<ConsultationSelection>()
  const view = shallowRef<ConsultationView>({ kind: 'idle' })
  // The consultation allowed to settle; replacing it revokes the previous one.
  let current: AbortController | undefined

  const loading = computed(() => view.value.kind === 'loading')
  const retryable = computed(() => {
    const shown = view.value
    if (shown.kind === 'loading') {
      return shown.trigger === 'retry'
    }
    return shown.kind === 'settled' && isRetryable(shown.outcome)
  })

  function revoke(): void {
    const previous = current
    current = undefined
    previous?.abort()
  }

  async function start(next: ConsultationSelection, trigger: ConsultationTrigger): Promise<void> {
    revoke()
    const request = new AbortController()
    current = request
    selection.value = next
    view.value = { kind: 'loading', trigger }
    const outcome = await requestLocationEvaluation(next.coordinate, request.signal, next.durationHours)
    if (current !== request || outcome.kind === 'aborted') {
      return
    }
    view.value = { kind: 'settled', outcome }
  }

  /** Confirms `next` as the selection and consults it, superseding any consultation. */
  function consult(next: ConsultationSelection): void {
    void start(next, 'confirmation')
  }

  /** Consults the current selection again when its outcome admits a retry; returns whether it did. */
  function retry(): boolean {
    if (loading.value || !retryable.value || selection.value === undefined) {
      return false
    }
    void start(selection.value, 'retry')
    return true
  }

  /** Abandons the current consultation and clears the selection without requesting anything. */
  function reset(): void {
    revoke()
    selection.value = undefined
    view.value = { kind: 'idle' }
  }

  onBeforeUnmount(revoke)

  return { selection, view, loading, retryable, consult, retry, reset }
}
