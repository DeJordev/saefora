/**
 * Sole owner of the evaluateLocation consultation behind one location page,
 * together with the confirmed selection it belongs to.
 *
 * A confirmation takes an immutable snapshot of the coordinate and duration.
 * Starting one publishes that selection and the loading state synchronously,
 * removing the previous outcome and accepted result before anything is
 * awaited, even when the values are identical. It first transfers authority
 * to the new consultation and only then aborts the previous request, so a
 * superseded settlement is ignored even if its transport never honours the
 * abort; cancellation only releases resources. Unmounting invalidates the
 * current consultation in the same order and clears the accepted result; a
 * reset does too, then clears the selection and returns to idle. Only the
 * current consultation settles visible state, never focus.
 *
 * The accepted result is the last non-temporary evaluation of the current
 * selection. A refresh consults that selection again and is admitted only
 * while such an evaluation is settled; a retry is admitted only while the
 * settled outcome is temporary. Both keep the accepted result, and its
 * original consultation time, while loading and after a temporary outcome; a
 * new accepted evaluation replaces it, even without candidates, and a
 * non-retryable refusal clears it. A refresh or retry already loading admits
 * no other. Nothing is polled, queued, retried automatically or logged.
 */
import { computed, onBeforeUnmount, shallowRef } from 'vue'

import type { Coordinate, LocationDurationHours, LocationEvaluationResponse } from '../../generated/types.gen'
import { requestLocationEvaluation, type LocationRequestOutcome } from './location-request'

/** What started a consultation; a retry or refresh keeps its own admission while loading. */
export type ConsultationTrigger = 'confirmation' | 'retry' | 'refresh'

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

function isAccepted(outcome: SettledOutcome): outcome is Extract<SettledOutcome, { kind: 'evaluated' }> {
  return outcome.kind === 'evaluated' && !isRetryable(outcome)
}

function snapshot(next: ConsultationSelection): ConsultationSelection {
  return Object.freeze({ coordinate: Object.freeze({ ...next.coordinate }), durationHours: next.durationHours })
}

/** Owns the page's consultations and cancels the current one on unmount. */
export function useLocationConsultation() {
  const selection = shallowRef<ConsultationSelection>()
  const view = shallowRef<ConsultationView>({ kind: 'idle' })
  const accepted = shallowRef<LocationEvaluationResponse>()
  // The consultation allowed to settle; replacing it revokes the previous one.
  let current: AbortController | undefined

  const loading = computed(() => view.value.kind === 'loading')
  const admits = (trigger: ConsultationTrigger, settled: (outcome: SettledOutcome) => boolean) => computed(() => {
    const shown = view.value
    if (shown.kind === 'loading') {
      return shown.trigger === trigger
    }
    return shown.kind === 'settled' && settled(shown.outcome)
  })
  const retryable = admits('retry', isRetryable)
  const refreshable = admits('refresh', isAccepted)

  function revoke(): void {
    const previous = current
    current = undefined
    previous?.abort()
  }

  function settle(outcome: SettledOutcome): void {
    if (isAccepted(outcome)) {
      accepted.value = outcome.response
    } else if (!isRetryable(outcome)) {
      accepted.value = undefined
    }
    view.value = { kind: 'settled', outcome }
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
    settle(outcome)
  }

  /** Confirms `next` as the selection and consults it, superseding any consultation and accepted result. */
  function consult(next: ConsultationSelection): void {
    accepted.value = undefined
    void start(snapshot(next), 'confirmation')
  }

  function again(trigger: Exclude<ConsultationTrigger, 'confirmation'>, admits: (outcome: SettledOutcome) => boolean): boolean {
    const shown = view.value
    if (shown.kind !== 'settled' || !admits(shown.outcome) || selection.value === undefined) {
      return false
    }
    void start(selection.value, trigger)
    return true
  }

  /** Consults the current selection again when its outcome admits a retry; returns whether it did. */
  function retry(): boolean {
    return again('retry', isRetryable)
  }

  /** Consults the current selection again when an accepted evaluation is settled; returns whether it did. */
  function refresh(): boolean {
    return again('refresh', isAccepted)
  }

  /** Abandons the current consultation and clears the selection without requesting anything. */
  function reset(): void {
    revoke()
    selection.value = undefined
    accepted.value = undefined
    view.value = { kind: 'idle' }
  }

  onBeforeUnmount(() => {
    revoke()
    accepted.value = undefined
  })

  return { selection, view, accepted, loading, retryable, refreshable, consult, retry, refresh, reset }
}
