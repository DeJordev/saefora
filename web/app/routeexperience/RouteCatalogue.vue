<script setup lang="ts">
/**
 * Live public route catalogue for one interface locale, optionally limited to
 * a maximum intended duration that the server applies, appending further
 * pages of 20 on explicit request.
 *
 * Owns exactly one in-flight generated listRoutes request at a time: a new
 * duration choice or unmount aborts it, and a settlement that no longer
 * belongs to the active request never changes state, cursor or focus.
 * Continuations repeat the applied limit with the exact opaque cursor of the
 * last successful page; a failed page keeps its cursor for retry and an empty
 * additional page ends the catalogue. Renders only returned summaries in
 * response order; failures show generic localized feedback.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useId } from 'vue'

import { listRoutes } from '../../generated'
import type { LocalizedText, RouteList, RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'

const props = defineProps<{
  locale: Locale
}>()

const PAGE_SIZE = 20
const DURATION_LIMITS = [120, 240, 360, 480] as const
type DurationLimit = typeof DURATION_LIMITS[number]
const detailBase: Record<Locale, string> = { gl: '/rutas/', es: '/es/rutas/' }
// Browsers without Galician ICU data would otherwise fall back to English
// separators; Spanish shares Galician numeric conventions.
const numberLocales: Record<Locale, string[]> = { gl: ['gl', 'es'], es: ['es'] }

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
// Undefined means any duration; the generated client then omits the limit.
const maxDuration = ref<DurationLimit>()
let activeRequest: AbortController | undefined
// Advanced by every first-page load, so the post-render focus work of an
// append can tell that the catalogue it extended was replaced.
let generation = 0

const text = computed(() => messages[props.locale].catalogue)
const statusMessage = computed(() => {
  if (state.value === 'empty' && maxDuration.value !== undefined) {
    return text.value.filteredEmpty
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
const numbers = computed(() => ({
  distance: new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 1 }),
  ascent: new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 0 }),
}))

async function requestPage(
  maxDurationMinutes: DurationLimit | undefined,
  cursor: string | undefined,
  signal: AbortSignal,
): Promise<RouteList | undefined> {
  try {
    const result = await listRoutes({ query: { limit: PAGE_SIZE, maxDurationMinutes, cursor }, signal })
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
  generation++
  routes.value = []
  nextCursor.value = undefined
  appendState.value = 'idle'
  state.value = 'loading'

  const page = await requestPage(maxDuration.value, undefined, request.signal)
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
  const owner = generation
  appendState.value = 'loading'

  const page = await requestPage(maxDuration.value, cursor, request.signal)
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
  routes.value = [...routes.value, ...page.items]
  nextCursor.value = ended ? undefined : page.nextCursor
  appendState.value = ended ? 'end' : 'idle'
  if (!ownsFocus) {
    return
  }
  await nextTick()
  if (generation === owner) {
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
  maxDuration.value = DURATION_LIMITS.find((limit) => limit === value)
  void load()
}

function displayName(name: LocalizedText): { text: string; lang?: 'gl' } {
  if (props.locale === 'gl') {
    return { text: name.gl }
  }
  return name.es === undefined ? { text: name.gl, lang: 'gl' } : { text: name.es }
}

function detailHref(route: RouteSummary): string {
  return `${detailBase[props.locale]}${encodeURIComponent(route.id)}/`
}

// Exact editorial duration; the catalogue never rounds it up.
function formatDuration(minutes: number): string {
  const { hours: h, minutes: min } = text.value.units
  const wholeHours = Math.floor(minutes / 60)
  const remainder = minutes % 60
  if (wholeHours === 0) {
    return `${remainder} ${min}`
  }
  return remainder === 0 ? `${wholeHours} ${h}` : `${wholeHours} ${h} ${remainder} ${min}`
}

function formatDistance(meters: number): string {
  return `${numbers.value.distance.format(meters / 1000)} ${text.value.units.kilometres}`
}

function formatAscent(meters: number): string {
  return `${numbers.value.ascent.format(meters)} ${text.value.units.metres}`
}

onMounted(() => {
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
      :value="maxDuration ?? ''"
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
            :href="detailHref(route)"
            :lang="displayName(route.name).lang"
          >{{ displayName(route.name).text }}</a>
        </h2>
        <dl>
          <dt>{{ text.facts.duration }}</dt>
          <dd>{{ formatDuration(route.intendedDurationMinutes) }}</dd>
          <dt>{{ text.facts.distance }}</dt>
          <dd>{{ formatDistance(route.distanceMeters) }}</dd>
          <dt>{{ text.facts.ascent }}</dt>
          <dd>{{ formatAscent(route.ascentMeters) }}</dd>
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
