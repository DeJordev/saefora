/**
 * Sole owner of the geographic-name resolution behind one location page: the
 * immutable selection being resolved and its idle, loading or settled state.
 *
 * Resolving takes a frozen snapshot of the chosen source and identifier,
 * publishes loading synchronously and supersedes any previous resolution,
 * even of the same pair. Authority moves before the previous request is
 * aborted, so a superseded settlement is ignored even if its transport never
 * honours the abort; cancellation only releases resources. A reset and
 * unmounting revoke the same way and clear the selection. Only temporary
 * failures admit an explicit retry of the same selection; an invalid
 * selection or an unavailable result invites another choice instead.
 *
 * The owner never writes coordinate drafts, consults weather, moves focus or
 * stores anything. Nothing is polled, queued, retried automatically or logged.
 */
import { computed, onBeforeUnmount, shallowRef } from 'vue'

import { requestGeographicNameResolution, type NameResolutionOutcome, type NameSelection } from './name-resolution-request'

export type SettledResolutionOutcome = Exclude<NameResolutionOutcome, { kind: 'aborted' }>

export type NameResolutionView =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'settled', outcome: SettledResolutionOutcome }

function isRetryable(outcome: SettledResolutionOutcome): boolean {
  switch (outcome.kind) {
    case 'resolved':
      return false
    case 'refused':
      return outcome.code === 'busy' || outcome.code === 'source_unavailable'
    default:
      return true
  }
}

/** Owns the page's name resolution and cancels the current one on unmount. */
export function useLocationNameResolution() {
  const selection = shallowRef<Readonly<NameSelection>>()
  const view = shallowRef<NameResolutionView>({ kind: 'idle' })
  // The resolution allowed to settle; replacing it revokes the previous one.
  let current: AbortController | undefined

  const loading = computed(() => view.value.kind === 'loading')
  const retryable = computed(() => view.value.kind === 'settled' && isRetryable(view.value.outcome))

  function revoke(next: NameResolutionView, chosen?: Readonly<NameSelection>): void {
    const previous = current
    current = undefined
    selection.value = chosen
    view.value = next
    previous?.abort()
  }

  async function start(chosen: Readonly<NameSelection>): Promise<void> {
    revoke({ kind: 'loading' }, chosen)
    const request = new AbortController()
    current = request
    const outcome = await requestGeographicNameResolution(chosen, request.signal)
    if (current !== request || outcome.kind === 'aborted') {
      return
    }
    view.value = { kind: 'settled', outcome }
  }

  /** Resolves a chosen search result, superseding any resolution. */
  function resolve(chosen: NameSelection): void {
    void start(Object.freeze({ source: chosen.source, id: chosen.id }))
  }

  /** Resolves the same selection again when its outcome admits a retry; returns whether it did. */
  function retry(): boolean {
    const chosen = selection.value
    if (!retryable.value || chosen === undefined) {
      return false
    }
    void start(chosen)
    return true
  }

  /** Abandons the current resolution and clears its selection and outcome without requesting anything. */
  function reset(): void {
    revoke({ kind: 'idle' })
  }

  onBeforeUnmount(reset)

  return { selection, view, loading, retryable, resolve, retry, reset }
}
