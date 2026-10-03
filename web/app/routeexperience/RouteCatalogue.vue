<script setup lang="ts">
/**
 * First page of the live public route catalogue for one interface locale.
 *
 * Owns exactly one in-flight generated listRoutes request at a time: the
 * request is aborted on unmount and a settlement that no longer belongs to
 * the active request never changes state. Renders only returned summaries in
 * response order; failures show generic localized feedback with one retry.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'

import { listRoutes } from '../../generated'
import type { LocalizedText, RouteList, RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'

const props = defineProps<{
  locale: Locale
}>()

const PAGE_SIZE = 20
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
let activeRequest: AbortController | undefined

const text = computed(() => messages[props.locale].catalogue)
const statusMessage = computed(() => {
  if (state.value !== 'success') {
    return text.value[state.value]
  }
  return hasMore.value ? `${text.value.loaded} ${text.value.moreRemaining}` : text.value.loaded
})
const numbers = computed(() => ({
  distance: new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 1 }),
  ascent: new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 0 }),
}))

async function requestFirstPage(signal: AbortSignal): Promise<RouteList | undefined> {
  try {
    const result = await listRoutes({ query: { limit: PAGE_SIZE }, signal })
    return Array.isArray(result.data?.items) ? result.data : undefined
  } catch {
    return undefined
  }
}

async function load(): Promise<void> {
  const request = new AbortController()
  activeRequest = request
  state.value = 'loading'

  const page = await requestFirstPage(request.signal)
  if (activeRequest !== request) {
    return
  }
  activeRequest = undefined
  if (page === undefined) {
    state.value = 'error'
    return
  }
  routes.value = page.items
  hasMore.value = page.nextCursor !== undefined
  state.value = page.items.length === 0 ? 'empty' : 'success'
}

async function retry(): Promise<void> {
  if (activeRequest !== undefined) {
    return
  }
  heading.value?.focus()
  await load()
  if (state.value === 'error') {
    await nextTick()
    retryButton.value?.focus()
  }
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
  const request = activeRequest
  activeRequest = undefined
  request?.abort()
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
