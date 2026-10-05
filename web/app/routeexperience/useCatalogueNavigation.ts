/**
 * Ownership of the catalogue filters shared through the URL. The applied
 * filters are read once from the location before the first request, malformed
 * link parameters are reported and removed, and every later filter change
 * replaces the current history entry, so Back never walks through filter
 * choices. Request settlements never write the URL: only the restoring read
 * and an explicit application do.
 */
import { shallowRef } from 'vue'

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
    location?.replace(catalogueLocationQuery(location.query(), next))
  }

  return { filters, rejected, restore, apply }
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
  }
}
