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
import RouteCatalogueMap from './RouteCatalogueMap.vue'
import { displayText, routeFactFormat } from './route-facts'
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
const factLabels = computed(() => messages[props.locale].routeFacts)
const facts = computed(() => routeFactFormat(props.locale))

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
  <section>
    <h1
      ref="heading"
      tabindex="-1"
    >
      {{ text.title }}
    </h1>
    <label :for="durationSelectId">{{ text.duration.label }}</label>
    <select
      :id="durationSelectId"
      :value="filters.maxDurationMinutes ?? ''"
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
    <p
      ref="statusLine"
      role="status"
      aria-live="polite"
      :tabindex="appendState === 'end' ? -1 : undefined"
    >
      {{ statusMessage }}
    </p>
    <div
      data-link-notices
      role="status"
    >
      <p
        v-for="parameter in rejected"
        :key="parameter"
      >
        {{ text.linkNotices[parameter] }}
      </p>
    </div>
    <button
      v-if="state === 'error'"
      ref="retryButton"
      type="button"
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
    >
      <li
        v-for="route in routes"
        :id="cardId(route.id)"
        :key="route.id"
        :data-selected="route.id === selectedRouteId ? 'true' : undefined"
        class="route-card"
      >
        <h2>
          <a
            :href="detailPath(locale, route.id)"
            :lang="displayText(route.name, locale).lang"
            @click="openRoute($event, route)"
          >{{ displayText(route.name, locale).text }}</a>
        </h2>
        <p v-if="route.origin === 'synced'">
          {{ text.syncedRoute }}
        </p>
        <p v-if="route.id === selectedRouteId">
          {{ messages[locale].catalogueMap.selected }}
        </p>
        <dl>
          <dt>{{ factLabels.duration }}</dt>
          <dd>{{ facts.duration(route.intendedDurationMinutes) }}</dd>
          <dt>{{ factLabels.distance }}</dt>
          <dd>{{ facts.distance(route.distanceMeters) }}</dd>
          <dt>{{ factLabels.ascent }}</dt>
          <dd>{{ facts.ascent(route.ascentMeters) }}</dd>
        </dl>
      </li>
    </ul>
    <button
      v-if="state === 'success' && nextCursor !== undefined"
      ref="continueButton"
      type="button"
      @click="loadMore"
    >
      {{ appendState === 'error' ? text.retry : text.loadMore }}
    </button>
  </section>
</template>

<style scoped>
/* Selection is shown by a thick border and text, not by colour alone. */
.route-card[data-selected='true'] {
  border-inline-start: 0.375rem solid currentColor;
  padding-inline-start: 0.75rem;
}
</style>
