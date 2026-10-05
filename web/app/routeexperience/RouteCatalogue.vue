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
 * Owns exactly one in-flight generated listRoutes request at a time: a new
 * duration choice or unmount aborts it, and a settlement that no longer
 * belongs to the active request never changes state, cursor or focus.
 * Continuations repeat the applied filters with the exact opaque cursor of the
 * last successful page; a failed page keeps its cursor for retry and an empty
 * additional page ends the catalogue. Renders only returned summaries in
 * response order; failures show generic localized feedback.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useId } from 'vue'

import { listRoutes } from '../../generated'
import type { RouteList, RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { DURATION_LIMITS, detailPath, type CatalogueFilters } from './navigation-query'
import { displayText, routeFactFormat } from './route-facts'
import { useCatalogueNavigation, type CatalogueLocation } from './useCatalogueNavigation'

const props = defineProps<{
  locale: Locale
  /** URL the filters are shared through; without it they stay out of any URL. */
  location?: CatalogueLocation
}>()

const PAGE_SIZE = 20

type State = 'loading' | 'empty' | 'success' | 'error'
// Continuation feedback once a first page succeeded; 'end' admits no further page.
type AppendState = 'idle' | 'loading' | 'error' | 'end'

const state = ref<State>('loading')
const appendState = ref<AppendState>('idle')
const routes = shallowRef<readonly RouteSummary[]>([])
const nextCursor = ref<string>()
const heading = ref<HTMLHeadingElement>()
const retryButton = ref<HTMLButtonElement>()
const statusLine = ref<HTMLParagraphElement>()
const list = ref<HTMLUListElement>()
const continueButton = ref<HTMLButtonElement>()
const durationSelectId = useId()
// An absent filter is unrestricted; the generated client then omits it.
const { filters, rejected, restore, apply, returned, follow } = useCatalogueNavigation(props.location)
let activeRequest: AbortController | undefined

const snapshot = returned()
if (snapshot !== undefined) {
  routes.value = snapshot.routes
  nextCursor.value = snapshot.nextCursor
  appendState.value = snapshot.append
  state.value = 'success'
}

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

// Resolves true only when this load settled as the active request.
async function load(): Promise<boolean> {
  const request = startRequest()
  routes.value = []
  nextCursor.value = undefined
  appendState.value = 'idle'
  state.value = 'loading'

  const page = await requestPage(filters.value, undefined, request.signal)
  if (!settle(request)) {
    return false
  }
  if (page === undefined) {
    state.value = 'error'
    return true
  }
  routes.value = page.items
  nextCursor.value = page.nextCursor
  state.value = page.items.length === 0 ? 'empty' : 'success'
  return true
}

// Appends the page after the current cursor. Only a visitor still on the
// continuation control is moved, to the first new link or else to the
// terminal message.
async function loadMore(): Promise<void> {
  const cursor = nextCursor.value
  if (activeRequest !== undefined || cursor === undefined) {
    return
  }
  const request = startRequest()
  appendState.value = 'loading'

  const page = await requestPage(filters.value, cursor, request.signal)
  if (!settle(request)) {
    return
  }
  if (page === undefined) {
    appendState.value = 'error'
    return
  }
  const ownsFocus = document.activeElement === continueButton.value
  const firstNew = routes.value.length
  // An empty page is terminal even if it unexpectedly carries a cursor.
  const ended = page.items.length === 0 || page.nextCursor === undefined
  const appended = [...routes.value, ...page.items]
  routes.value = appended
  nextCursor.value = ended ? undefined : page.nextCursor
  appendState.value = ended ? 'end' : 'idle'
  if (!ownsFocus) {
    return
  }
  await nextTick()
  // A first-page load during the render replaces the routes this append showed.
  if (routes.value === appended) {
    const firstNewLink = list.value?.children[firstNew]?.querySelector('a')
    ;(firstNewLink ?? statusLine.value)?.focus()
  }
}

async function retry(): Promise<void> {
  if (activeRequest !== undefined) {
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
  apply({ ...filters.value, maxDurationMinutes: DURATION_LIMITS.find((limit) => limit === value) })
  void load()
}

function openRoute(event: MouseEvent, route: RouteSummary): void {
  const list = { routes: routes.value, nextCursor: nextCursor.value, append: appendState.value }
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

onBeforeUnmount(() => {
  activeRequest?.abort()
  activeRequest = undefined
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
    <ul
      v-if="state === 'success'"
      ref="list"
    >
      <li
        v-for="route in routes"
        :key="route.id"
      >
        <h2>
          <a
            :href="detailPath(locale, route.id)"
            :lang="displayText(route.name, locale).lang"
            @click="openRoute($event, route)"
          >{{ displayText(route.name, locale).text }}</a>
        </h2>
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
