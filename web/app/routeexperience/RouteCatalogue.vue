<script setup lang="ts">
/**
 * First page of the live public route catalogue for one interface locale,
 * optionally limited to a maximum intended duration that the server applies.
 *
 * Owns exactly one in-flight generated listRoutes request at a time: a new
 * duration choice or unmount aborts it, and a settlement that no longer
 * belongs to the active request never changes state or focus. Renders only
 * returned summaries in response order; failures show generic localized
 * feedback with one retry of the selected limit.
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

const state = ref<State>('loading')
const routes = shallowRef<readonly RouteSummary[]>([])
const hasMore = ref(false)
const heading = ref<HTMLHeadingElement>()
const retryButton = ref<HTMLButtonElement>()
const durationSelectId = useId()
// Undefined means any duration: the request then omits the limit entirely.
const maxDuration = ref<DurationLimit>()
let activeRequest: AbortController | undefined

const text = computed(() => messages[props.locale].catalogue)
const statusMessage = computed(() => {
  if (state.value === 'empty' && maxDuration.value !== undefined) {
    return text.value.filteredEmpty
  }
  if (state.value !== 'success') {
    return text.value[state.value]
  }
  return hasMore.value ? `${text.value.loaded} ${text.value.moreRemaining}` : text.value.loaded
})
const numbers = computed(() => ({
  distance: new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 1 }),
  ascent: new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 0 }),
}))

async function requestFirstPage(
  maxDurationMinutes: DurationLimit | undefined,
  signal: AbortSignal,
): Promise<RouteList | undefined> {
  const query = maxDurationMinutes === undefined ? { limit: PAGE_SIZE } : { limit: PAGE_SIZE, maxDurationMinutes }
  try {
    const result = await listRoutes({ query, signal })
    return Array.isArray(result.data?.items) ? result.data : undefined
  } catch {
    return undefined
  }
}

// Resolves true only when this load settled as the active request.
async function load(): Promise<boolean> {
  activeRequest?.abort()
  const request = new AbortController()
  activeRequest = request
  routes.value = []
  hasMore.value = false
  state.value = 'loading'

  const page = await requestFirstPage(maxDuration.value, request.signal)
  if (activeRequest !== request) {
    return false
  }
  activeRequest = undefined
  if (page === undefined) {
    state.value = 'error'
    return true
  }
  routes.value = page.items
  hasMore.value = page.nextCursor !== undefined
  state.value = page.items.length === 0 ? 'empty' : 'success'
  return true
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
      role="status"
      aria-live="polite"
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
    <ul v-if="state === 'success'">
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
  </section>
</template>
