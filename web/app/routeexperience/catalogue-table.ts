/**
 * Pure row projection, column definitions and status messaging for the route
 * catalogue table.
 */
import type { RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import type { UiDataTableColumn } from '../ui/UiDataTable.vue'
import type { CatalogueFilters } from './navigation-query'
import { displayRouteName, routeFactFormat, stageText } from './route-facts'
import type { ListedRoute } from './static-listing'
import type { CatalogueAppendState, CataloguePageState } from './useRouteCataloguePages'

/** Formatted facts of one route in a generated listing. */
export type ListingRow = Record<string, unknown> & {
  id: string
  nameText: string
  nameLang?: Locale | ''
  duration: string
  distance: string
  ascent: string
}

export type CatalogueRow = ListingRow & {
  route: RouteSummary
  /** The Camiño of a stage. */
  stage?: string
  originLabel: string
}

/** Builds the columns of a generated listing, which works without scripts and so cannot sort. */
export function listingColumns(locale: Locale): UiDataTableColumn<ListingRow>[] {
  const columns = messages[locale].catalogue.columns
  return [
    { key: 'name', label: columns.name, rowHeader: true },
    { key: 'duration', label: columns.duration, numeric: true },
    { key: 'distance', label: columns.distance, numeric: true },
    { key: 'ascent', label: columns.ascent, numeric: true },
  ]
}

// Visitors may search a stage by the name its source gives it.
function sourceNameOf(route: RouteSummary): string {
  return route.origin === 'synced' ? route.name.text : ''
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
      searchValue: row => [row.nameText, sourceNameOf(row.route), row.stage].join(' '),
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

/** Projects route facts into formatted listing rows. */
export function listingRows(routes: readonly ListedRoute[], locale: Locale): ListingRow[] {
  const facts = routeFactFormat(locale)
  return routes.map((route) => {
    const name = displayRouteName(route, locale)
    return {
      id: route.id,
      nameText: name.text,
      nameLang: name.lang,
      duration: facts.duration(route.intendedDurationMinutes),
      distance: facts.distance(route.distanceMeters),
      ascent: facts.ascent(route.ascentMeters),
    }
  })
}

/** Projects returned route summaries into formatted table rows. */
export function catalogueTableRows(routes: readonly RouteSummary[], locale: Locale): CatalogueRow[] {
  const origins = messages[locale].catalogue.origins
  return listingRows(routes, locale).map((row, index) => {
    const route = routes[index]!
    return { ...row, route, stage: stageText(route, locale), originLabel: route.origin === 'synced' ? origins.synced : origins.manual }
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
