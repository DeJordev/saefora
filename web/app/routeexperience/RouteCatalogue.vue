<script setup lang="ts">
/**
 * Live public route catalogue for one interface locale, optionally limited to
 * an area and a maximum intended duration that the server applies. Loads all
 * matching routes automatically in batches of 100 and renders them in a
 * full-width interactive `UiDataTable` (search, sorting and pagination).
 * With a location, filters come from the URL before the first request and
 * every choice is shared in it. Same-tab returns restore the explored routes,
 * filters, map view and selection without refetching and return focus to the
 * followed route link even when it sits on a later table page.
 * A generated listing fills the page until the first live answer or filter,
 * which replaces it for good: it never stands in for a failed catalogue.
 */
import { computed, nextTick, onMounted, ref, shallowRef, useId, watch } from 'vue'

import type { RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import UiDataTable from '../ui/UiDataTable.vue'
import { catalogueStatusMessage, catalogueTableColumns, catalogueTableRows } from './catalogue-table'
import { DURATION_LIMITS, detailPath, type Bbox, type CatalogueFilters } from './navigation-query'
import RouteCatalogueMap from './RouteCatalogueMap.vue'
import RouteStaticListing from './RouteStaticListing.vue'
import type { ListedRoute } from './static-listing'
import { useCatalogueNavigation, type CatalogueLocation } from './useCatalogueNavigation'
import { useRouteCataloguePages } from './useRouteCataloguePages'

const props = defineProps<{
  locale: Locale
  /** URL the filters are shared through; without it they stay out of any URL. */
  location?: CatalogueLocation
  /** Deployment-configured cartographic style; without it there is no map. */
  styleUrl?: string
  /** Routes known when the page was generated; without them it opens empty. */
  listing?: readonly ListedRoute[]
}>()

const heading = ref<HTMLHeadingElement>()
const retryButton = ref<HTMLButtonElement>()
const statusLine = ref<HTMLParagraphElement>()
const tableContainer = ref<HTMLDivElement>()
const dataTable = ref<{ revealRow: (targetKey: string) => boolean }>()
const continueButton = ref<HTMLButtonElement>()
const durationSelectId = useId()
const catalogueMap = ref<InstanceType<typeof RouteCatalogueMap>>()

const { filters, rejected, restore, apply, returned, follow } = useCatalogueNavigation(props.location)
const snapshot = returned()
const { state, appendState, routes, nextCursor, busy, load, loadMore: appendPage } = useRouteCataloguePages(filters, snapshot)
const selectedRouteId = ref(snapshot?.selectedRouteId)
const listing = shallowRef(snapshot === undefined ? props.listing : undefined)
const mounted = ref(false)

const text = computed(() => messages[props.locale].catalogue)
const mapText = computed(() => messages[props.locale].catalogueMap)
const columns = computed(() => catalogueTableColumns(props.locale))
const rows = computed(() => catalogueTableRows(routes.value, props.locale))
// Before any script runs nothing is loading: the generated listing is complete.
const listingIsStatic = computed(() => listing.value !== undefined && !mounted.value)
// While the listing fills the page, a visible load notice would only shift it.
const statusIsPassive = computed(() => listing.value !== undefined || (state.value === 'success' && appendState.value === 'idle'))

const statusMessage = computed(() => listingIsStatic.value
  ? ''
  : catalogueStatusMessage(props.locale, state.value, appendState.value, filters.value, nextCursor.value !== undefined))

function findRouteLink(routeId: string): HTMLAnchorElement | null {
  return [...(tableContainer.value?.querySelectorAll<HTMLAnchorElement>('a[data-route-link]') ?? [])]
    .find(link => link.dataset.routeLink === routeId) ?? null
}

async function loadMore(): Promise<void> {
  const accepted = await appendPage(() => document.activeElement === continueButton.value)
  if (accepted === undefined || !accepted.value) return
  const { firstNew, routes: appended } = accepted.append
  await nextTick()
  if (routes.value !== appended) return
  const targetRoute = appended[firstNew]
  if (targetRoute !== undefined) {
    dataTable.value?.revealRow(targetRoute.id)
    await nextTick()
    if (routes.value !== appended) return
    const targetLink = findRouteLink(targetRoute.id)
    if (targetLink !== null) {
      targetLink.focus()
      return
    }
  }
  statusLine.value?.focus()
}

async function retry(): Promise<void> {
  if (busy()) return
  heading.value?.focus()
  const settled = await load()
  if (settled && state.value === 'error') {
    await nextTick()
    retryButton.value?.focus()
  }
}

function replaceFilters(next: CatalogueFilters): void {
  apply(next)
  listing.value = undefined
  void load()
}

function selectDuration(event: Event): void {
  const value = Number((event.target as HTMLSelectElement).value)
  replaceFilters({ ...filters.value, maxDurationMinutes: DURATION_LIMITS.find(limit => limit === value) })
}

async function selectRoute(routeId: string): Promise<void> {
  selectedRouteId.value = routeId
  dataTable.value?.revealRow(routeId)
  await nextTick()
  if (selectedRouteId.value === routeId) {
    tableContainer.value?.querySelector('tr[data-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }
}

function openRoute(event: MouseEvent, route: RouteSummary): void {
  follow(event, route.id, detailPath(props.locale, route.id), {
    routes: routes.value,
    nextCursor: nextCursor.value,
    append: appendState.value,
    mapView: catalogueMap.value?.activatedView(),
    selectedRouteId: selectedRouteId.value,
  })
}

async function focusOrigin(routeId: string): Promise<void> {
  const focused = document.activeElement
  if (focused !== null && focused !== document.body) return
  const revealed = dataTable.value?.revealRow(routeId) ?? false
  const immediate = findRouteLink(routeId)
  if (immediate !== null) {
    immediate.focus({ preventScroll: true })
    return
  }
  if (!revealed) return
  await nextTick()
  const current = document.activeElement
  if (current === null || current === document.body) {
    findRouteLink(routeId)?.focus({ preventScroll: true })
  }
}

// Runs before the answer renders, while a listed link can still hold focus.
watch(state, async (current) => {
  if (current === 'loading' || listing.value === undefined) return
  const focusedId = (document.activeElement as HTMLElement | null)?.dataset.listedRoute
  listing.value = undefined
  if (focusedId === undefined) return
  await nextTick()
  dataTable.value?.revealRow(focusedId)
  await nextTick()
  const target = findRouteLink(focusedId) ?? heading.value
  target?.focus()
})

watch(routes, (current) => {
  if (selectedRouteId.value !== undefined && !current.some(route => route.id === selectedRouteId.value)) {
    selectedRouteId.value = undefined
  }
})

// Linked filters are read only in the browser, so the generated shell and
// its hydration never depend on a query string.
onMounted(() => {
  mounted.value = true
  if (snapshot !== undefined) {
    if (selectedRouteId.value !== undefined) dataTable.value?.revealRow(selectedRouteId.value)
    void focusOrigin(snapshot.originRouteId)
    return
  }
  restore()
  if (filters.value.bbox !== undefined || filters.value.maxDurationMinutes !== undefined) listing.value = undefined
  void load()
})
</script>

<template>
  <section class="flex flex-col gap-6">
    <div class="flex flex-col gap-2">
      <h1
        ref="heading"
        tabindex="-1"
        class="m-0 font-heading text-3xl font-bold tracking-tight text-ink sm:text-4xl"
      >
        {{ text.title }}
      </h1>
      <p class="m-0 text-base text-ink-muted">
        {{ text.description }}
      </p>
    </div>
    <div class="rounded-2xl border border-border bg-surface p-4 shadow-[var(--shadow-card)]">
      <p class="field m-0 flex-row flex-wrap items-center gap-3">
        <label
          :for="durationSelectId"
          class="text-sm font-semibold text-ink-muted"
        >{{ text.duration.label }}</label>
        <select
          :id="durationSelectId"
          :value="filters.maxDurationMinutes ?? ''"
          class="min-h-11 rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-sm font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          @change="selectDuration"
        >
          <option value="">
            {{ text.duration.any }}
          </option>
          <option
            v-for="limit in DURATION_LIMITS"
            :key="limit"
            :value="limit"
          >
            {{ text.duration.limits[limit] }}
          </option>
        </select>
      </p>
    </div>
    <p
      ref="statusLine"
      role="status"
      aria-live="polite"
      :tabindex="appendState === 'end' ? -1 : undefined"
      :class="statusIsPassive ? 'visually-hidden m-0' : 'm-0 text-sm text-ink-muted'"
    >
      {{ statusMessage }}
    </p>
    <div
      v-show="rejected.length > 0"
      data-link-notices
      role="status"
      class="flex flex-col gap-2"
    >
      <p
        v-for="parameter in rejected"
        :key="parameter"
        class="m-0 rounded-xl border border-eval-mixed-border bg-eval-mixed-bg px-4 py-2.5 text-sm font-medium text-eval-mixed-fg"
      >
        {{ text.linkNotices[parameter] }}
      </p>
    </div>
    <button
      v-if="state === 'error'"
      ref="retryButton"
      type="button"
      class="inline-flex min-h-11 w-fit cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
      @click="retry"
    >
      {{ text.retry }}
    </button>
    <RouteCatalogueMap
      v-if="styleUrl"
      ref="catalogueMap"
      :locale="locale"
      :style-url="styleUrl"
      :routes="routes"
      :more-remaining="nextCursor !== undefined"
      :applied-area="filters.bbox"
      :selected-route-id="selectedRouteId"
      :restored-view="snapshot?.mapView"
      @apply="(area: Bbox) => replaceFilters({ ...filters, bbox: area })"
      @reset="() => replaceFilters({ ...filters, bbox: undefined })"
      @select="selectRoute"
    />
    <RouteStaticListing
      v-if="listing"
      :locale="locale"
      :listing="listing"
    />
    <div
      v-if="state === 'success'"
      ref="tableContainer"
      class="flex flex-col gap-4"
    >
      <UiDataTable
        ref="dataTable"
        :caption="text.tableCaption"
        :columns="columns"
        :rows="rows"
        row-key="id"
        :locale="locale"
        hide-caption
        searchable
        :search-label="text.searchLabel"
        :search-placeholder="text.searchPlaceholder"
        :empty-search-message="text.searchEmpty"
        :row-search-text="row => row.route.id"
        paginated
        :initial-page-size="10"
        :selected-row-key="selectedRouteId ?? null"
      >
        <template #cell-name="{ row }">
          <div class="flex flex-wrap items-center gap-2 whitespace-normal">
            <a
              :href="detailPath(locale, row.route.id)"
              :lang="row.nameLang"
              :data-route-link="row.route.id"
              class="inline-flex min-h-11 items-center font-semibold text-ink no-underline underline-offset-4 hover:text-secondary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
              @click="openRoute($event, row.route)"
            >{{ row.nameText }}</a>
            <span
              v-if="row.stage"
              data-camino
              class="text-xs text-ink-muted"
            >{{ row.stage }}</span>
            <span
              v-if="row.route.id === selectedRouteId"
              class="inline-flex items-center rounded-full border border-eval-favorable-border bg-eval-favorable-bg px-2.5 py-0.5 text-xs font-semibold text-eval-favorable-fg"
            >{{ mapText.selected }}</span>
          </div>
        </template>
        <template #cell-origin="{ row }">
          <span
            class="inline-flex items-center rounded-full border border-border bg-surface-subtle px-2.5 py-0.5 text-xs font-medium text-ink-muted"
          >{{ row.originLabel }}</span>
        </template>
      </UiDataTable>
      <button
        v-if="nextCursor !== undefined"
        ref="continueButton"
        data-catalogue-continue
        type="button"
        class="mx-auto flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-border-strong bg-surface px-6 py-2.5 text-sm font-semibold text-ink transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
        @click="loadMore"
      >
        {{ appendState === 'error' ? text.retry : text.loadMore }}
      </button>
    </div>
  </section>
</template>
