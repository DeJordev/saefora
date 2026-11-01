/**
 * Keeps the confirmed location selection in the address and opens the
 * shareable link of each address entry the page reaches, never while
 * prerendering, owning its corrections.
 *
 * Mounting, every popstate and an external fragment change recognize
 * `location.hash` and hand the selection to `open`, which restores it and
 * consults a recognized point, or resets without one, through the page's
 * single consultation owner. Every traversal is opened, also between two
 * entries with the same address; only a hashchange for the address already
 * opened or written, or one no longer describing the current address, is
 * ignored. Entries of another path belong to another page and are left alone.
 * A fragment that needed corrections is repaired at once with
 * history.replaceState, so no history entry, reload or request is added. A
 * well-formed linked date stays pending until an accepted evaluation answers
 * it; an unavailable one is then removed in the same way.
 *
 * Every valid confirmation pushes one entry without a date, also for the
 * current point, and supersedes the link: its pending date and corrections are
 * withdrawn. A duration change replaces the entry and keeps its explicit date
 * until an accepted evaluation reconciles the shown day elsewhere, which then
 * removes it. A chosen day replaces the entry with its date; an automatic day
 * is never written. Each write keeps the history state, path, query and every
 * unrelated fragment entry.
 *
 * Corrections are identifiers for the owner's localized status; nothing moves
 * focus. Listeners live from mount to unmount, and nothing is stored, logged
 * or requested here.
 */
import { onBeforeUnmount, onMounted, ref } from 'vue'

import type { DayReport, LinkedDayResolution } from './LocationCandidateDays.vue'
import {
  addressLocationHash,
  hashWithoutDate,
  recognizeLocationLink,
  type LinkCorrection,
  type LocationLinkRecognition,
  type SharedSelection,
} from './navigation-query'

/** Why the opened link was corrected, including a linked date the accepted evaluation does not offer. */
export type LinkNotice = LinkCorrection | 'date_unavailable'

type HistoryWrite = 'push' | 'replace'

/** Opens the link of each address entry the page reaches through `open` and writes later selections into the address. */
export function useLocationLink(open: (link: LocationLinkRecognition) => void) {
  const notices = ref<LinkNotice[]>([])
  /** The linked local start day still awaiting an accepted evaluation. */
  const linkedDate = ref<string>()
  // The address last opened or written, so a hashchange reporting it is a companion.
  let handledAddress = ''
  let ownedPath = ''

  function writeFragment(write: HistoryWrite, hash: string): void {
    const url = `${location.pathname}${location.search}${hash}`
    if (write === 'push') {
      history.pushState(history.state, '', url)
    } else {
      history.replaceState(history.state, '', url)
    }
    handledAddress = location.href
  }

  const addressDate = () => recognizeLocationLink(location.hash).date

  function openAddress(): void {
    if (location.pathname !== ownedPath) {
      return
    }
    const link = recognizeLocationLink(location.hash)
    if (link.repairedHash !== undefined) {
      writeFragment('replace', link.repairedHash)
    }
    handledAddress = location.href
    notices.value = link.corrections
    linkedDate.value = link.date
    open(link)
  }

  function openChangedFragment({ newURL }: HashChangeEvent): void {
    if (newURL === location.href && newURL !== handledAddress) {
      openAddress()
    }
  }

  onMounted(() => {
    ownedPath = location.pathname
    addEventListener('popstate', openAddress)
    addEventListener('hashchange', openChangedFragment)
    openAddress()
  })

  onBeforeUnmount(() => {
    removeEventListener('popstate', openAddress)
    removeEventListener('hashchange', openChangedFragment)
  })

  /** Applies how the accepted evaluation answered the linked date. */
  function resolveLinkedDay({ outcome }: LinkedDayResolution): void {
    linkedDate.value = undefined
    if (outcome === 'unavailable') {
      writeFragment('replace', hashWithoutDate(location.hash))
      notices.value = [...notices.value, 'date_unavailable']
    }
  }

  /** Pushes a valid confirmation, withdrawing the link's pending date and corrections. */
  function pushConfirmation(selection: SharedSelection): void {
    linkedDate.value = undefined
    notices.value = []
    writeFragment('push', addressLocationHash(location.hash, { ...selection, date: undefined }))
  }

  /** Replaces the entry with a new duration, keeping the explicit date pending reconciliation. */
  function replaceDuration(selection: SharedSelection): void {
    writeFragment('replace', addressLocationHash(location.hash, { ...selection, date: addressDate() }))
  }

  /** Writes a chosen day, or removes an explicit date an accepted evaluation no longer shows. */
  function reportDay(report: DayReport, selection: SharedSelection | undefined): void {
    if (report.cause === 'choice' && selection !== undefined) {
      writeFragment('replace', addressLocationHash(location.hash, { ...selection, date: report.date }))
      return
    }
    const date = addressDate()
    if (report.cause === 'reconciliation' && date !== undefined && date !== report.date) {
      writeFragment('replace', hashWithoutDate(location.hash))
    }
  }

  return { notices, linkedDate, resolveLinkedDay, pushConfirmation, replaceDuration, reportDay }
}
