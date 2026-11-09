/**
 * Sole owner of the submitted geographic-name searches behind one location
 * page, together with their draft text and local result choice.
 *
 * Typing requests nothing: every draft write, even one restoring earlier
 * text, revokes the current search, clears its outcome and choice and
 * returns to idle. A submission takes an immutable snapshot of the validated
 * text; invalid text settles as an invalid request without one. A valid
 * submission, even of identical text, publishes loading synchronously and
 * supersedes the previous search. Authority moves before the previous
 * request is aborted, so a superseded settlement is ignored even if its
 * transport never honours the abort; cancellation only releases resources.
 * A reset and unmounting revoke the same way, and a reset also clears the
 * draft. Only the current search settles visible state, never focus.
 *
 * The choice is a source/identifier pair present in the current results. It
 * is local to the page: it never resolves, consults or confirms a point.
 * Nothing is polled, queued, retried automatically or logged.
 */
import { computed, onBeforeUnmount, shallowRef } from 'vue'

import type { GeographicNameCandidate } from '../../generated/types.gen'
import { requestGeographicNameSearch, submittedSearchText, type NameSearchOutcome } from './name-search-request'

export type SettledSearchOutcome = Exclude<NameSearchOutcome, { kind: 'aborted' }>

export type NameSearchView =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'settled', outcome: SettledSearchOutcome }

/** The identity of one search result, exact to its source. */
export type NameSearchChoice = Pick<GeographicNameCandidate, 'source' | 'id'>

const INVALID_REQUEST: SettledSearchOutcome = Object.freeze({ kind: 'refused', code: 'invalid_request' })

function isRetryable(outcome: SettledSearchOutcome): boolean {
  switch (outcome.kind) {
    case 'found':
      return false
    case 'refused':
      return outcome.code !== 'invalid_request'
    default:
      return true
  }
}

/** Owns the page's name searches and cancels the current one on unmount. */
export function useLocationNameSearch() {
  const text = shallowRef('')
  const view = shallowRef<NameSearchView>({ kind: 'idle' })
  const choice = shallowRef<NameSearchChoice>()
  // The search allowed to settle and the text it submitted; replacing it revokes the previous one.
  let current: AbortController | undefined
  let submitted: string | undefined

  const loading = computed(() => view.value.kind === 'loading')
  const retryable = computed(() => view.value.kind === 'settled' && isRetryable(view.value.outcome))

  function revoke(next: NameSearchView): void {
    const previous = current
    current = undefined
    submitted = undefined
    choice.value = undefined
    view.value = next
    previous?.abort()
  }

  /** The search text; writing it revokes any search and clears its outcome and choice. */
  const draft = computed({
    get: () => text.value,
    set: (next: string) => {
      text.value = next
      revoke({ kind: 'idle' })
    },
  })

  async function start(snapshot: string): Promise<void> {
    revoke({ kind: 'loading' })
    const request = new AbortController()
    current = request
    submitted = snapshot
    const outcome = await requestGeographicNameSearch(snapshot, request.signal)
    if (current !== request || outcome.kind === 'aborted') {
      return
    }
    view.value = { kind: 'settled', outcome }
  }

  /** Searches the draft, superseding any search; invalid text settles without a request. */
  function submit(): void {
    const snapshot = submittedSearchText(text.value)
    if (snapshot === undefined) {
      revoke({ kind: 'settled', outcome: INVALID_REQUEST })
      return
    }
    void start(snapshot)
  }

  /** Searches the submitted text again when its outcome admits a retry; returns whether it did. */
  function retry(): boolean {
    if (!retryable.value || submitted === undefined) {
      return false
    }
    void start(submitted)
    return true
  }

  /** Chooses a candidate present in the current results; returns whether it did. */
  function choose(candidate: NameSearchChoice): boolean {
    const shown = view.value
    if (shown.kind !== 'settled' || shown.outcome.kind !== 'found') {
      return false
    }
    const present = shown.outcome.response.results.some(({ source, id }) => source === candidate.source && id === candidate.id)
    if (present) {
      choice.value = Object.freeze({ source: candidate.source, id: candidate.id })
    }
    return present
  }

  /** Abandons the current search and clears the draft, outcome and choice without requesting anything. */
  function reset(): void {
    text.value = ''
    revoke({ kind: 'idle' })
  }

  onBeforeUnmount(() => revoke({ kind: 'idle' }))

  return { draft, view, choice, loading, retryable, submit, retry, choose, reset }
}
