/**
 * Ownership of the catalogue filters shared through the URL and of the return
 * to an explored list. The applied filters are read once from the location
 * before the first request, malformed link parameters are reported and
 * removed, and every later filter change replaces the current history entry,
 * so Back never walks through filter choices. Request settlements never write
 * the URL: only the restoring read and an explicit application do.
 *
 * Following a route records the exploration as this tab's single return
 * origin before opening the detail in a new history entry; a return to that
 * same entry hands the snapshot back instead of requesting again. New filters
 * forget the origin.
 */
import { shallowRef } from 'vue'

import type { RouteSummary } from '../../generated/types.gen'
import type { MapView } from './catalogue-map'
import { catalogueReturn, type CatalogueEntry, type CatalogueSnapshot, type DepartingAppend } from './catalogue-return'
import {
  catalogueLocationQuery,
  recognizeCatalogueQuery,
  type CatalogueFilters,
  type CatalogueParameter,
  type QueryInput,
  type QueryOutput,
} from './navigation-query'

/** The browser location of the catalogue page, as narrow as the catalogue needs. */
export type CatalogueLocation = {
  /** The current URL query. */
  query(): QueryInput
  /** Replaces the current history entry's query, keeping its path and hash. */
  replace(query: QueryOutput): void
  /** Identity of the current history entry, or undefined when none is known. */
  entry(): CatalogueEntry | undefined
  /** Opens an internal path in a new history entry without reloading the page. */
  open(path: string): void
}

/** The explored list being left for a route. */
export type ExploredList = {
  routes: readonly RouteSummary[]
  nextCursor: string | undefined
  append: DepartingAppend
  /** View of the catalogue map when it was ready. */
  mapView?: MapView
  selectedRouteId?: string
}

/**
 * Applied catalogue filters bound to an optional location. Without a location
 * the filters start unrestricted and stay out of any URL.
 */
export function useCatalogueNavigation(location: CatalogueLocation | undefined) {
  const filters = shallowRef<CatalogueFilters>({})
  const rejected = shallowRef<readonly CatalogueParameter[]>([])

  /** Adopts the linked filters and repairs the URL when it is not their normalized form. */
  function restore(): void {
    if (location === undefined) {
      return
    }
    const current = location.query()
    const recognized = recognizeCatalogueQuery(current)
    filters.value = recognized.filters
    rejected.value = recognized.rejected
    const normalized = catalogueLocationQuery(current, recognized.filters)
    if (normalized.bbox !== current.bbox || normalized.maxDurationMinutes !== current.maxDurationMinutes) {
      location.replace(normalized)
    }
  }

  /** Applies chosen filters, replacing the URL and dismissing link notices. */
  function apply(next: CatalogueFilters): void {
    filters.value = next
    rejected.value = []
    catalogueReturn.invalidate()
    location?.replace(catalogueLocationQuery(location.query(), next))
  }

  /**
   * The snapshot of this history entry when it is the recorded origin, whose
   * filters then apply. Only a client navigation can find one: a loaded page
   * starts without any.
   */
  function returned(): CatalogueSnapshot | undefined {
    const entry = location?.entry()
    const snapshot = entry === undefined ? undefined : catalogueReturn.restore(entry)
    if (snapshot !== undefined) {
      filters.value = snapshot.filters
    }
    return snapshot
  }

  /**
   * Handles a route link activation: a plain click records the explored list
   * as the return origin and opens the route's detail in this tab; anything
   * else is left to the link's real href.
   */
  function follow(event: MouseEvent, routeId: string, detailPath: string, list: ExploredList): void {
    if (location === undefined || !followsInPlace(event)) {
      return
    }
    event.preventDefault()
    const entry = location.entry()
    if (entry !== undefined) {
      catalogueReturn.depart({ catalogue: entry, detailPath, originRouteId: routeId, filters: filters.value, ...list })
    }
    location.open(detailPath)
  }

  return { filters, rejected, restore, apply, returned, follow }
}

/** How a detail page reaches the catalogue again. */
export type CatalogueReturnNavigation = {
  /** Full path of the catalogue this visit was opened from in this tab, if any. */
  returnPath(): string | undefined
  /** Returns to the previous history entry. */
  back(): void
  /** Opens an internal path in a new history entry without reloading the page. */
  open(path: string): void
}

/**
 * Whether a link activation should navigate within this tab: a plain primary
 * click. Modified and middle clicks keep the browser's own behaviour, such
 * as opening a new tab, and never touch this tab's return origin.
 */
export function followsInPlace(event: MouseEvent): boolean {
  return !event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
}

/**
 * The router's current location as a catalogue location. Call only during
 * page setup. It reads the router rather than the page route, which still
 * describes the query-free prerendered path while a generated page hydrates,
 * and replaces with the exact current path, since a query-only location
 * would be rebuilt from the route record without its trailing slash.
 */
export function useRouterCatalogueLocation(): CatalogueLocation {
  const router = useRouter()
  return {
    query: () => router.currentRoute.value.query,
    replace: (query) => {
      const { path, hash } = router.currentRoute.value
      void router.replace({ path, query, hash })
    },
    entry: () => {
      const position = historyPosition()
      return position === undefined ? undefined : { position, fullPath: router.currentRoute.value.fullPath }
    },
    open: (path) => {
      void router.push(path)
    },
  }
}

/**
 * The router's history as the catalogue return of a detail page. Call only
 * during page setup. Only the detail entry opened right after the recorded
 * origin returns to it.
 */
export function useRouterReturnNavigation(): CatalogueReturnNavigation {
  const router = useRouter()
  return {
    returnPath: () => {
      const position = historyPosition()
      return position === undefined ? undefined : catalogueReturn.returnPath({ position, path: router.currentRoute.value.path })
    },
    back: () => router.back(),
    open: (path) => {
      void router.push(path)
    },
  }
}

// The router numbers its history entries in history.state; the server has none.
function historyPosition(): number | undefined {
  const position: unknown = typeof window === 'undefined' ? undefined : window.history.state?.position
  return typeof position === 'number' ? position : undefined
}
