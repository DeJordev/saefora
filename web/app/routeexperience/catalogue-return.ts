/**
 * Tab-local memory of the one catalogue exploration a same-tab detail visit
 * can return to. It lives only in this page's memory: a reload, another tab
 * or a direct entry starts without it, and nothing is written to storage,
 * cookies or the server.
 *
 * A single origin is kept, identified by its history position and full URL,
 * and only the detail entry opened right after it is its visit. The snapshot
 * holds catalogue summaries, the applied filters, the opaque continuation
 * cursor and the settled continuation state; never requests, abort
 * controllers, DOM nodes, evaluations or detail data. The scroll offset is
 * not kept: the router saves it in the history entry and restores it, so it
 * stays the only scroll owner. A
 * restored list is an exploration convenience, not a statement that those
 * routes remain public.
 */
import type { RouteSummary } from '../../generated/types.gen'
import type { CatalogueFilters } from './navigation-query'

/** Identity of the catalogue history entry: its router position and full path with query. */
export type CatalogueEntry = { position: number, fullPath: string }

/** Identity of a detail history entry: its router position and path without query. */
export type DetailEntry = { position: number, path: string }

/** Continuation state when leaving; an in-flight page is abandoned. */
export type DepartingAppend = 'idle' | 'loading' | 'error' | 'end'

/** The catalogue exploration being left for a detail visit. */
export type CatalogueDeparture = {
  catalogue: CatalogueEntry
  /** Path of the detail being opened, without query. */
  detailPath: string
  /** Route whose link was followed, so a return can restore its focus. */
  originRouteId: string
  filters: CatalogueFilters
  routes: readonly RouteSummary[]
  nextCursor: string | undefined
  append: DepartingAppend
}

/** What a return restores; the continuation is never left loading. */
export type CatalogueSnapshot = {
  filters: CatalogueFilters
  routes: readonly RouteSummary[]
  nextCursor: string | undefined
  append: 'idle' | 'error' | 'end'
  originRouteId: string
}

type Origin = { catalogue: CatalogueEntry, detailPath: string, snapshot: CatalogueSnapshot }

/** A single-origin return memory; the application uses `catalogueReturn`. */
export function createCatalogueReturn() {
  let origin: Origin | undefined

  function ownsDetail(entry: DetailEntry): boolean {
    return origin !== undefined && entry.position === origin.catalogue.position + 1 && entry.path === origin.detailPath
  }

  return {
    /** Records the exploration being left, replacing any earlier origin; a list without routes records none. */
    depart(departure: CatalogueDeparture): void {
      if (departure.routes.length === 0) {
        origin = undefined
        return
      }
      origin = {
        catalogue: { ...departure.catalogue },
        detailPath: departure.detailPath,
        snapshot: {
          filters: { ...departure.filters },
          routes: [...departure.routes],
          nextCursor: departure.nextCursor,
          // An abandoned page is retried from the same cursor on request.
          append: departure.append === 'loading' ? 'idle' : departure.append,
          originRouteId: departure.originRouteId,
        },
      }
    },

    /** The snapshot of the given catalogue entry, when it is the recorded origin. */
    restore(entry: CatalogueEntry): CatalogueSnapshot | undefined {
      const matches = origin?.catalogue.position === entry.position && origin.catalogue.fullPath === entry.fullPath
      return matches ? origin?.snapshot : undefined
    },

    /** Whether the detail entry is the visit opened from the recorded origin. */
    ownsDetail,

    /** The origin's full path when the detail entry is its visit. */
    returnPath(entry: DetailEntry): string | undefined {
      return ownsDetail(entry) ? origin?.catalogue.fullPath : undefined
    },

    /** Forgets the origin, as when the catalogue applies new filters. */
    invalidate(): void {
      origin = undefined
    },
  }
}

/** The return memory of this browser tab. */
export const catalogueReturn = createCatalogueReturn()
