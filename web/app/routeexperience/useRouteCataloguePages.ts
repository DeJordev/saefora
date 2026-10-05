/**
 * Ownership of the catalogue's route pages under the applied filters: the
 * loaded summaries in response order, the opaque continuation cursor and the
 * first-page and continuation states.
 *
 * Owns exactly one in-flight generated listRoutes request at a time: a new
 * first page or unmount of the owning component aborts it, and a settlement
 * that no longer belongs to the active request never changes state or cursor.
 * Continuations repeat the applied filters with the exact opaque cursor of the
 * last successful page; a failed page keeps its cursor for retry and an empty
 * additional page ends the catalogue. Failures are reported only as states,
 * never as upstream details. Call only during component setup.
 */
import { onBeforeUnmount, ref, shallowRef, type Ref } from 'vue'

import { listRoutes } from '../../generated'
import type { RouteList, RouteSummary } from '../../generated/types.gen'
import type { CatalogueSnapshot } from './catalogue-return'
import type { CatalogueFilters } from './navigation-query'

const PAGE_SIZE = 20

/** First-page state of the catalogue. */
export type CataloguePageState = 'loading' | 'empty' | 'success' | 'error'

/** Continuation feedback once a first page succeeded; 'end' admits no further page. */
export type CatalogueAppendState = 'idle' | 'loading' | 'error' | 'end'

/** A continuation page accepted into the catalogue. */
export type CatalogueAppend = {
  /** Index of the first appended summary. */
  firstNew: number
  /** The whole route array the append produced. */
  routes: readonly RouteSummary[]
}

/**
 * Route pages for the given applied filters, starting from a returned
 * snapshot when there is one.
 */
export function useRouteCataloguePages(filters: Readonly<Ref<CatalogueFilters>>, snapshot: CatalogueSnapshot | undefined) {
  const state = ref<CataloguePageState>(snapshot === undefined ? 'loading' : 'success')
  const appendState = ref<CatalogueAppendState>(snapshot?.append ?? 'idle')
  const routes = shallowRef<readonly RouteSummary[]>(snapshot?.routes ?? [])
  const nextCursor = ref<string | undefined>(snapshot?.nextCursor)
  let activeRequest: AbortController | undefined

  function startRequest(): AbortController {
    activeRequest?.abort()
    activeRequest = new AbortController()
    return activeRequest
  }

  // True when the request still owns the catalogue; ownership is then released.
  function settle(request: AbortController): boolean {
    if (activeRequest !== request) {
      return false
    }
    activeRequest = undefined
    return true
  }

  /** Whether a request is in flight. */
  function busy(): boolean {
    return activeRequest !== undefined
  }

  /**
   * Replaces the catalogue with the first page of the applied filters.
   * Resolves true only when this load settled as the active request.
   */
  async function load(): Promise<boolean> {
    const request = startRequest()
    routes.value = []
    nextCursor.value = undefined
    appendState.value = 'idle'
    state.value = 'loading'

    const page = await requestPage(filters.value, undefined, request.signal)
    if (!settle(request)) {
      return false
    }
    if (page === undefined) {
      state.value = 'error'
      return true
    }
    routes.value = page.items
    nextCursor.value = page.nextCursor
    state.value = page.items.length === 0 ? 'empty' : 'success'
    return true
  }

  /**
   * Appends the page after the current cursor, unless a request is in flight
   * or none remains. `accepting` runs synchronously when the page is accepted,
   * before the change renders, so the caller can observe the page as it was;
   * its result is resolved, or undefined when no page was accepted.
   */
  async function loadMore<T>(accepting: (append: CatalogueAppend) => T): Promise<T | undefined> {
    const cursor = nextCursor.value
    if (activeRequest !== undefined || cursor === undefined) {
      return undefined
    }
    const request = startRequest()
    appendState.value = 'loading'

    const page = await requestPage(filters.value, cursor, request.signal)
    if (!settle(request)) {
      return undefined
    }
    if (page === undefined) {
      appendState.value = 'error'
      return undefined
    }
    // An empty page is terminal even if it unexpectedly carries a cursor.
    const ended = page.items.length === 0 || page.nextCursor === undefined
    const appended = [...routes.value, ...page.items]
    const accepted = accepting({ firstNew: routes.value.length, routes: appended })
    routes.value = appended
    nextCursor.value = ended ? undefined : page.nextCursor
    appendState.value = ended ? 'end' : 'idle'
    return accepted
  }

  onBeforeUnmount(() => {
    activeRequest?.abort()
    activeRequest = undefined
  })

  return { state, appendState, routes, nextCursor, busy, load, loadMore }
}

async function requestPage(
  { bbox, maxDurationMinutes }: CatalogueFilters,
  cursor: string | undefined,
  signal: AbortSignal,
): Promise<RouteList | undefined> {
  try {
    const area = bbox === undefined ? undefined : [...bbox] as [number, number, number, number]
    const result = await listRoutes({ query: { limit: PAGE_SIZE, bbox: area, maxDurationMinutes, cursor }, signal })
    return Array.isArray(result.data?.items) ? result.data : undefined
  } catch {
    return undefined
  }
}
