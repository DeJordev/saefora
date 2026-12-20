/**
 * Ownership of the catalogue's route pages under the applied filters: the
 * loaded summaries in response order, the opaque continuation cursor and the
 * first-page and continuation states.
 *
 * Owns exactly one in-flight generated listRoutes chain at a time: a new
 * first page or unmount of the owning component aborts it, and a settlement
 * that no longer belongs to the active request never changes state or cursor.
 * `load()` requests batches of 100 and drains `nextCursor` automatically up to
 * a defensive page limit and without repeating cursors. A failed later page
 * keeps the routes loaded so far and its cursor for retry via `loadMore()`.
 * Failures are reported only as states, never as upstream details. Call only
 * during component setup.
 */
import { onBeforeUnmount, ref, shallowRef, type Ref } from 'vue'

import { listRoutes } from '../../generated'
import type { RouteList, RouteSummary } from '../../generated/types.gen'
import type { CatalogueSnapshot } from './catalogue-return'
import type { CatalogueFilters } from './navigation-query'

const PAGE_SIZE = 100
const MAX_PAGES = 20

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

  async function drainCursors(
    request: AbortController,
    startCursor: string,
    onFirstAccepted?: () => void,
  ): Promise<{ settled: boolean, firstNew: number | undefined }> {
    const seenCursors = new Set<string>()
    const initialLength = routes.value.length
    let cursor: string | undefined = startCursor
    let pagesFetched = 0
    let firstNew: number | undefined

    while (cursor !== undefined && pagesFetched < MAX_PAGES && !seenCursors.has(cursor)) {
      seenCursors.add(cursor)
      nextCursor.value = cursor
      appendState.value = 'loading'

      const page = await requestPage(filters.value, cursor, request.signal)
      if (activeRequest !== request) {
        return { settled: false, firstNew }
      }
      if (page === undefined) {
        settle(request)
        nextCursor.value = cursor
        appendState.value = 'error'
        return { settled: true, firstNew }
      }
      pagesFetched += 1
      if (firstNew === undefined) {
        firstNew = routes.value.length
        onFirstAccepted?.()
      }
      if (page.items.length === 0) {
        cursor = undefined
        break
      }
      routes.value = [...routes.value, ...page.items]
      cursor = page.nextCursor
    }

    settle(request)
    nextCursor.value = cursor !== undefined && !seenCursors.has(cursor) ? cursor : undefined
    appendState.value = onFirstAccepted !== undefined && routes.value.length === initialLength ? 'end' : 'idle'
    return { settled: true, firstNew }
  }

  /**
   * Replaces the catalogue with the applied filters, draining `nextCursor`
   * automatically in batches of 100. Resolves true only when this load settled
   * as the active request.
   */
  async function load(): Promise<boolean> {
    const request = startRequest()
    routes.value = []
    nextCursor.value = undefined
    appendState.value = 'idle'
    state.value = 'loading'

    const page = await requestPage(filters.value, undefined, request.signal)
    if (activeRequest !== request) {
      return false
    }
    if (page === undefined) {
      settle(request)
      state.value = 'error'
      return true
    }
    if (page.items.length === 0) {
      settle(request)
      state.value = 'empty'
      return true
    }
    routes.value = page.items
    state.value = 'success'
    if (page.nextCursor === undefined) {
      settle(request)
      return true
    }
    return (await drainCursors(request, page.nextCursor)).settled
  }

  /**
   * Resumes draining from the current cursor, unless a request is in flight or
   * none remains. `accepting` runs synchronously when the first page is
   * accepted, before the change renders, so the caller can observe the list as
   * it was; resolves with the final append range and its result, or undefined
   * when no page was accepted.
   */
  async function loadMore<T>(accepting: () => T): Promise<{ append: CatalogueAppend, value: T } | undefined> {
    const cursor = nextCursor.value
    if (activeRequest !== undefined || cursor === undefined) {
      return undefined
    }
    const request = startRequest()
    let hasAccepted = false
    let value: T | undefined
    const result = await drainCursors(request, cursor, () => {
      hasAccepted = true
      value = accepting()
    })
    if (!result.settled || !hasAccepted || result.firstNew === undefined) {
      return undefined
    }
    return { append: { firstNew: result.firstNew, routes: routes.value }, value: value as T }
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
