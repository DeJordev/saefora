/**
 * Coordinates a chosen geographic name with the page's coordinate form: the
 * chosen result is resolved by useLocationNameResolution, and only its
 * current success writes both drafts at once, clearing their errors. Drafts
 * stay as they are while a resolution is pending or after it fails.
 *
 * The named association is review metadata, never confirmation authority.
 * It is withdrawn synchronously, keeping the drafts, by another choice, by
 * any search change the search reports, by a manual input event on either
 * coordinate (even one writing the same value), by opening another entry, by
 * a locale change and on unmount. A valid confirmation revokes a pending
 * resolution so a late point cannot overwrite the submitted drafts, while a
 * prepared point's review may remain beside the weather it was confirmed
 * for. Nothing here consults weather, writes the address or moves focus.
 */
import { computed, watch } from 'vue'

import type { Coordinate } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import type { useLocationCoordinateEntry } from './useLocationCoordinateEntry'
import { useLocationNameResolution } from './useLocationNameResolution'

type CoordinateEntry = Pick<ReturnType<typeof useLocationCoordinateEntry>, 'submit' | 'restore'>

/** Binds name resolution to `entry`, the page's single coordinate form. */
export function useLocationNamedPoint(entry: CoordinateEntry, locale: () => Locale) {
  const { selection, view, loading, retryable, resolve, retry, reset } = useLocationNameResolution()

  // Synchronous, so a current success restores both drafts in the same tick it settles.
  watch(view, (next) => {
    if (next.kind === 'settled' && next.outcome.kind === 'resolved') {
      entry.restore(next.outcome.name.coordinate)
    }
  }, { flush: 'sync' })
  watch(locale, reset, { flush: 'sync' })

  /** Parses the drafts; a valid confirmation revokes a pending resolution before the caller consults. */
  function submit(): Coordinate | undefined {
    const coordinate = entry.submit()
    if (coordinate !== undefined && loading.value) {
      reset()
    }
    return coordinate
  }

  /** The name whose resolved point the drafts still hold, or none once withdrawn. */
  function preparedName(): string | undefined {
    const current = view.value
    return current.kind === 'settled' && current.outcome.kind === 'resolved' ? current.outcome.name.name : undefined
  }

  /** Opens an entry's coordinate, or none, after withdrawing any named association. */
  function restore(coordinate: Coordinate | undefined): void {
    reset()
    entry.restore(coordinate)
  }

  return {
    /** LocationNameSelection's props and retry listener for the current resolution. */
    review: computed(() => ({ selection: selection.value, view: view.value, retryable: retryable.value, onRetry: retry })),
    /** LocationSearch's listeners: an admitted choice is resolved; any invalidation withdraws it, keeping the drafts. */
    searchEvents: { choose: resolve, invalidate: reset },
    /** Withdraws the named association after a manual coordinate input event, keeping the drafts. */
    withdraw: reset,
    submit,
    preparedName,
    restore,
  }
}
