<script setup lang="ts">
/**
 * Live public route catalogue for one interface locale, optionally limited to
 * an area and a maximum intended duration that the server applies, appending
 * further pages of 20 on explicit request. With a location, the filters come
 * from the URL before the first request and every choice is shared in it.
 * Following a route in this tab remembers the explored list; returning to the
 * same history entry renders it again at once, without a request, so the
 * router can restore its scroll position, and gives keyboard focus back to the
 * followed link unless the visitor already placed it elsewhere.
 *
 * Route pages and their single in-flight request belong to
 * useRouteCataloguePages; this component composes them with the filters,
 * focus and feedback. Renders only returned summaries in response order;
 * failures show generic localized feedback.
 *
 * With a configured style, the optional map sits before the list. Its
 * markers are the loaded cards; searching its area or resetting it applies
 * the filters like a duration choice. Selecting a marker highlights and
 * scrolls to that card without moving focus; replacing the results clears
 * the selection, which only a visitor's activation sets. A same-tab return
 * also restores a ready map's view and the selection.
 */
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue'

import type { RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { DURATION_LIMITS, detailPath, type Bbox, type CatalogueFilters } from './navigation-query'
import RouteCatalogueCard from './RouteCatalogueCard.vue'
import RouteCatalogueMap from './RouteCatalogueMap.vue'
import { useCatalogueNavigation, type CatalogueLocation } from './useCatalogueNavigation'
import { useRouteCataloguePages } from './useRouteCataloguePages'

const props = defineProps<{
  locale: Locale
  /** URL the filters are shared through; without it they stay out of any URL. */
  location?: CatalogueLocation
  /** Deployment-configured cartographic style; without it there is no map. */
  styleUrl?: string
}>()

const heading = ref<HTMLHeadingElement>()
const retryButton = ref<HTMLButtonElement>()
const statusLine = ref<HTMLParagraphElement>()
const list = ref<HTMLUListElement>()
const continueButton = ref<HTMLButtonElement>()
const durationSelectId = useId()
const cardIdPrefix = useId()
const catalogueMap = ref<InstanceType<typeof RouteCatalogueMap>>()
// An absent filter is unrestricted; the generated client then omits it.
const { filters, rejected, restore, apply, returned, follow } = useCatalogueNavigation(props.location)
const snapshot = returned()
const { state, appendState, routes, nextCursor, busy, load, loadMore: appendPage } = useRouteCataloguePages(filters, snapshot)
const selectedRouteId = ref(snapshot?.selectedRouteId)

const text = computed(() => messages[props.locale].catalogue)
const statusMessage = computed(() => {
  if (state.value === 'empty') {
    return emptyMessage(filters.value)
  }
  if (state.value !== 'success') {
    return text.value[state.value]
  }
  if (appendState.value === 'loading') {
    return text.value.loadingMore
  }
  if (appendState.value === 'error') {
    return text.value.moreError
  }
  if (appendState.value === 'end') {
    return text.value.noMore
  }
  return nextCursor.value === undefined ? text.value.loaded : `${text.value.loaded} ${text.value.moreRemaining}`
})

function emptyMessage({ bbox, maxDurationMinutes }: CatalogueFilters): string {
  if (bbox !== undefined) {
    return maxDurationMinutes === undefined ? text.value.areaEmpty : text.value.areaDurationEmpty
  }
  return maxDurationMinutes === undefined ? text.value.empty : text.value.filteredEmpty
}

// Appends the page after the current cursor. Only a visitor still on the
// continuation control is moved, to the first new link or else to the
// terminal message.
async function loadMore(): Promise<void> {
  const accepted = await appendPage((append) => ({ append, ownsFocus: document.activeElement === continueButton.value }))
  if (accepted === undefined || !accepted.ownsFocus) {
    return
  }
  const { firstNew, routes: appended } = accepted.append
  await nextTick()
  // A first-page load during the render replaces the routes this append showed.
  if (routes.value === appended) {
    const firstNewLink = list.value?.children[firstNew]?.querySelector('a')
    ;(firstNewLink ?? statusLine.value)?.focus()
  }
}

async function retry(): Promise<void> {
  if (busy()) {
    return
  }
  heading.value?.focus()
  const settled = await load()
  if (settled && state.value === 'error') {
    await nextTick()
    retryButton.value?.focus()
  }
}

function selectDuration(event: Event): void {
  const value = Number((event.target as HTMLSelectElement).value)
  replaceFilters({ ...filters.value, maxDurationMinutes: DURATION_LIMITS.find((limit) => limit === value) })
}

function replaceFilters(next: CatalogueFilters): void {
  apply(next)
  void load()
}

function applyArea(area: Bbox): void {
  replaceFilters({ ...filters.value, bbox: area })
}

function resetArea(): void {
  replaceFilters({ ...filters.value, bbox: undefined })
}

function cardId(routeId: string): string {
  return `${cardIdPrefix}-${routeId}`
}

// Only the visitor's activation selects, so only it scrolls; immediate
// scrolling also respects reduced motion. The card scrolls once it shows its
// selected indication, so it fits as rendered, and not if a later change
// replaced the selection meanwhile.
async function selectRoute(routeId: string): Promise<void> {
  selectedRouteId.value = routeId
  await nextTick()
  if (selectedRouteId.value === routeId) {
    document.getElementById(cardId(routeId))?.scrollIntoView({ block: 'nearest' })
  }
}

function openRoute(event: MouseEvent, route: RouteSummary): void {
  const list = {
    routes: routes.value,
    nextCursor: nextCursor.value,
    append: appendState.value,
    mapView: catalogueMap.value?.activatedView(),
    selectedRouteId: selectedRouteId.value,
  }
  follow(event, route.id, detailPath(props.locale, route.id), list)
}

// Mounting renders a returned list, so focus moves without any delay that a
// visitor's own movement could overtake.
function focusOrigin(routeId: string): void {
  const focused = document.activeElement
  if (focused !== null && focused !== document.body) {
    return
  }
  const index = routes.value.findIndex((route) => route.id === routeId)
  list.value?.children[index]?.querySelector('a')?.focus({ preventScroll: true })
}

watch(routes, (current) => {
  if (!current.some((route) => route.id === selectedRouteId.value)) {
    selectedRouteId.value = undefined
  }
})

// Linked filters are read only in the browser, so the generated shell and
// its hydration never depend on a query string.
onMounted(() => {
  if (snapshot !== undefined) {
    focusOrigin(snapshot.originRouteId)
    return
  }
  restore()
  void load()
})
</script>

<template>
  <section class="space-y-6">
    <div class="space-y-2">
      <h1
        ref="heading"
        tabindex="-1"
        class="m-0 font-heading text-3xl font-bold tracking-tight text-ink sm:text-4xl"
      >
        {{ text.title }}
      </h1>
      <p class="m-0 max-w-2xl text-base text-ink-muted">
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
      class="m-0 text-sm text-ink-muted"
    >
      {{ statusMessage }}
    </p>
    <div
      data-link-notices
      role="status"
      class="space-y-2"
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
      class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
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
      @apply="applyArea"
      @reset="resetArea"
      @select="selectRoute"
    />
    <ul
      v-if="state === 'success'"
      ref="list"
      class="route-catalogue-list m-0 grid list-none gap-5 p-0 md:grid-cols-2"
    >
      <RouteCatalogueCard
        v-for="route in routes"
        :id="cardId(route.id)"
        :key="route.id"
        :locale="locale"
        :route="route"
        :selected="route.id === selectedRouteId"
        @open="openRoute($event, route)"
      />
    </ul>
    <button
      v-if="state === 'success' && nextCursor !== undefined"
      ref="continueButton"
      type="button"
      class="mx-auto flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-border-strong bg-surface px-6 py-2.5 text-sm font-semibold text-ink transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
      @click="loadMore"
    >
      {{ appendState === 'error' ? text.retry : text.loadMore }}
    </button>
  </section>
</template>
