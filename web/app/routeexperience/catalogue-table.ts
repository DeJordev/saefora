/**
 * Pure row projection, column definitions and status messaging for the route
 * catalogue table.
 */
import type { RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import type { UiDataTableColumn } from '../ui/UiDataTable.vue'
import type { CatalogueFilters } from './navigation-query'
import { displayText, routeFactFormat } from './route-facts'
import type { CatalogueAppendState, CataloguePageState } from './useRouteCataloguePages'

export type CatalogueRow = Record<string, unknown> & {
  id: string
  route: RouteSummary
  nameText: string
  nameLang?: Locale | ''
  duration: string
  distance: string
  ascent: string
  originLabel: string
}

/** Builds the five sortable catalogue table columns for one locale. */
export function catalogueTableColumns(locale: Locale): UiDataTableColumn<CatalogueRow>[] {
  const columns = messages[locale].catalogue.columns
  return [
    {
      key: 'name',
      label: columns.name,
      rowHeader: true,
      sortable: true,
      sortValue: row => row.nameText,
      searchValue: row => row.nameText,
    },
    {
      key: 'duration',
      label: columns.duration,
      numeric: true,
      sortable: true,
      searchable: false,
      sortValue: row => row.route.intendedDurationMinutes,
    },
    {
      key: 'distance',
      label: columns.distance,
      numeric: true,
      sortable: true,
      searchable: false,
      sortValue: row => row.route.distanceMeters,
    },
    {
      key: 'ascent',
      label: columns.ascent,
      numeric: true,
      sortable: true,
      searchable: false,
      sortValue: row => row.route.ascentMeters,
    },
    {
      key: 'origin',
      label: columns.origin,
      sortable: true,
      sortValue: row => row.originLabel,
      searchValue: row => row.originLabel,
    },
  ]
}

/** Projects returned route summaries into formatted table rows. */
export function catalogueTableRows(routes: readonly RouteSummary[], locale: Locale): CatalogueRow[] {
  const facts = routeFactFormat(locale)
  const origins = messages[locale].catalogue.origins
  return routes.map((route) => {
    const name = displayText(route.name, locale)
    return {
      id: route.id,
      route,
      nameText: name.text,
      nameLang: name.lang,
      duration: facts.duration(route.intendedDurationMinutes),
      distance: facts.distance(route.distanceMeters),
      ascent: facts.ascent(route.ascentMeters),
      originLabel: route.origin === 'synced' ? origins.synced : origins.manual,
    }
  })
}

function emptyCatalogueMessage(locale: Locale, { bbox, maxDurationMinutes }: CatalogueFilters): string {
  const text = messages[locale].catalogue
  if (bbox !== undefined) {
    return maxDurationMinutes === undefined ? text.areaEmpty : text.areaDurationEmpty
  }
  return maxDurationMinutes === undefined ? text.empty : text.filteredEmpty
}

/** Formats the accessible status message for the current catalogue load state. */
export function catalogueStatusMessage(
  locale: Locale,
  state: CataloguePageState,
  appendState: CatalogueAppendState,
  filters: CatalogueFilters,
  hasMore: boolean,
): string {
  const text = messages[locale].catalogue
  if (state === 'empty') return emptyCatalogueMessage(locale, filters)
  if (state !== 'success') return text[state]
  if (appendState === 'loading') return text.loadingMore
  if (appendState === 'error') return text.moreError
  if (appendState === 'end') return text.noMore
  return hasMore ? `${text.loaded} ${text.moreRemaining}` : text.loaded
}
