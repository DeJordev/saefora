/**
 * Opens the shareable location link of the current address once the page is
 * mounted, never while prerendering, and owns its corrections.
 *
 * Mounting recognizes `location.hash` once and hands the selection to `open`,
 * which publishes it and consults a recognized point through the page's single
 * consultation owner. A fragment that needed corrections is repaired at once
 * with history.replaceState, keeping the history state, path, query and every
 * unrelated fragment entry, so no history entry, reload or request is added.
 * A well-formed linked date stays pending until an accepted evaluation
 * answers it; an unavailable one is then removed in the same way.
 *
 * Corrections are identifiers for the owner's localized status; nothing moves
 * focus. A new confirmation supersedes the link: its pending date and
 * corrections are withdrawn. No hashchange or popstate is observed, and nothing
 * is stored, logged or requested here.
 */
import { onMounted, ref } from 'vue'

import type { LinkedDayResolution } from './LocationCandidateDays.vue'
import { hashWithoutDate, recognizeLocationLink, type LinkCorrection, type LocationLinkRecognition } from './navigation-query'

/** Why the opened link was corrected, including a linked date the accepted evaluation does not offer. */
export type LinkNotice = LinkCorrection | 'date_unavailable'

/** Opens the current address's link through `open` on mount. */
export function useLocationLink(open: (link: LocationLinkRecognition) => void) {
  const notices = ref<LinkNotice[]>([])
  /** The linked local start day still awaiting an accepted evaluation. */
  const linkedDate = ref<string>()

  function replaceFragment(hash: string): void {
    history.replaceState(history.state, '', `${location.pathname}${location.search}${hash}`)
  }

  onMounted(() => {
    const link = recognizeLocationLink(location.hash)
    if (link.repairedHash !== undefined) {
      replaceFragment(link.repairedHash)
    }
    notices.value = link.corrections
    linkedDate.value = link.date
    open(link)
  })

  /** Applies how the accepted evaluation answered the linked date. */
  function resolveLinkedDay({ outcome }: LinkedDayResolution): void {
    linkedDate.value = undefined
    if (outcome === 'unavailable') {
      replaceFragment(hashWithoutDate(location.hash))
      notices.value = [...notices.value, 'date_unavailable']
    }
  }

  /** Withdraws the link's pending date and corrections in favour of a new confirmation. */
  function supersede(): void {
    linkedDate.value = undefined
    notices.value = []
  }

  return { notices, linkedDate, resolveLinkedDay, supersede }
}
