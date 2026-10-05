/**
 * Tab-local memory of the one catalogue exploration a same-tab detail visit
 * can return to. It lives only in this page's memory: a reload, another tab
 * or a direct entry starts without it, and nothing is written to storage,
 * cookies or the server.
 *
 * A single origin is kept, identified by its history position and full URL,
 * and only the detail entry opened right after it is its visit. The snapshot
 * holds catalogue summaries, the applied filters, the opaque continuation
 * cursor, the settled continuation state and, for a map that was ready, its
 * plain finite centre and zoom and the selected route; never requests, abort
 * controllers, DOM nodes, map instances, evaluations or detail data. A
 * restored map view only recreates the map in this tab: a reload, a shared
 * link or another tab still needs explicit activation. The scroll offset is
 * not kept: the router saves it in the history entry and restores it, so it
 * stays the only scroll owner. A
 * restored list is an exploration convenience, not a statement that those
 * routes remain public.
 */
import type { RouteSummary } from '../../generated/types.gen'
import type { MapView } from './catalogue-map'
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
  /** View of the catalogue map when it was ready; absent otherwise. */
  mapView?: MapView
  /** Route selected on the map, if any. */
  selectedRouteId?: string
}

/** What a return restores; the continuation is never left loading. */
export type CatalogueSnapshot = {
  filters: CatalogueFilters
  routes: readonly RouteSummary[]
  nextCursor: string | undefined
  append: 'idle' | 'error' | 'end'
  originRouteId: string
  mapView?: MapView
  selectedRouteId?: string
}

type Origin = { catalogue: CatalogueEntry, detailPath: string, snapshot: CatalogueSnapshot }

/** A single-origin return memory; the application uses `catalogueReturn`. */
export function createCatalogueReturn() {
  let origin: Origin | undefined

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
          mapView: plainView(departure.mapView),
          selectedRouteId: departure.routes.some((route) => route.id === departure.selectedRouteId)
            ? departure.selectedRouteId
            : undefined,
        },
      }
    },

    /** The snapshot of the given catalogue entry, when it is the recorded origin. */
    restore(entry: CatalogueEntry): CatalogueSnapshot | undefined {
      const matches = origin?.catalogue.position === entry.position && origin.catalogue.fullPath === entry.fullPath
      return matches ? origin?.snapshot : undefined
    },

    /** The origin's full path when the detail entry is the visit opened right after it. */
    returnPath(entry: DetailEntry): string | undefined {
      const owned = origin?.catalogue.position === entry.position - 1 && origin.detailPath === entry.path
      return owned ? origin?.catalogue.fullPath : undefined
    },

    /** Forgets the origin, as when the catalogue applies new filters. */
    invalidate(): void {
      origin = undefined
    },
  }
}

function plainView(view: MapView | undefined): MapView | undefined {
  if (view === undefined || ![...view.center, view.zoom].every(Number.isFinite)) {
    return undefined
  }
  return { center: [view.center[0], view.center[1]], zoom: view.zoom, pendingArea: view.pendingArea === true }
}

/** The return memory of this browser tab. */
export const catalogueReturn = createCatalogueReturn()
