<script setup lang="ts">
/**
 * Editorial facts of one published route for one interface locale: name,
 * description, exact duration, distance, ascent, recorded access-review date
 * and public attribution. It never presents forecast or evaluation data.
 *
 * A static publication for the same route renders before JavaScript without a
 * request. Otherwise the browser makes one owned getRouteEvaluation request
 * per consultation and shows only a route and token validated together; a
 * malformed id is unavailable without a request. A route change or unmount
 * aborts the consultation, clears earlier facts and makes every late
 * settlement and pending focus move inert. Retry is explicit, keeps focus on
 * its button while loading and moves focus afterwards only when the button
 * still owns it. Initial loading never moves focus. Later changes of the
 * shown publication, including its removal, are emitted as `shown` so the
 * page can describe the route it presents.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'

import { getRouteEvaluation } from '../../generated'
import { messages, type Locale } from '../i18n/messages'
import { displayText, routeFactFormat } from './route-facts'
import { isRouteId, routePublication, type RoutePublication } from './route-publication'

const props = defineProps<{
  locale: Locale
  routeId: string
  /** Guarded static publication; used only when it belongs to routeId. */
  initial?: RoutePublication
}>()

const emit = defineEmits<{
  shown: [publication: RoutePublication | undefined]
}>()

const catalogueHref: Record<Locale, string> = { gl: '/rutas/', es: '/es/rutas/' }

type State = 'loading' | 'shown' | 'unavailable' | 'error'
type Outcome = { kind: 'shown'; publication: RoutePublication } | { kind: 'unavailable' } | { kind: 'error' }

const state = ref<State>('loading')
const publication = shallowRef<RoutePublication>()
const requesting = ref(false)
const heading = ref<HTMLHeadingElement>()
const statusLine = ref<HTMLParagraphElement>()
const retryButton = ref<HTMLButtonElement>()
let activeRequest: AbortController | undefined
// Identifies the current consultation; a route change or unmount replaces it.
let consultation = 0

const text = computed(() => messages[props.locale].detail)
const factLabels = computed(() => messages[props.locale].routeFacts)
const facts = computed(() => routeFactFormat(props.locale))
const shownPublication = computed(() => (state.value === 'shown' ? publication.value : undefined))
const shownRoute = computed(() => shownPublication.value?.route)
const name = computed(() => shownRoute.value && displayText(shownRoute.value.name, props.locale))
const description = computed(() => shownRoute.value && displayText(shownRoute.value.shortDescription, props.locale))
const statusMessage = computed(() => {
  if (requesting.value || state.value === 'loading') {
    return text.value.loading
  }
  return state.value === 'shown' ? text.value.loaded : text.value[state.value]
})

async function requestRoute(routeId: string, signal: AbortSignal): Promise<Outcome> {
  try {
    const result = await getRouteEvaluation({ path: { routeId }, signal })
    // 400 cannot name a route and 404 is the generic unavailable answer.
    const status = result.response?.status
    if (status === 404 || status === 400) {
      return { kind: 'unavailable' }
    }
    const current = result.error === undefined ? routePublication(result.data, routeId) : undefined
    return current === undefined ? { kind: 'error' } : { kind: 'shown', publication: current }
  } catch {
    return { kind: 'error' }
  }
}

function cancel(): void {
  activeRequest?.abort()
  activeRequest = undefined
  requesting.value = false
}

// Resolves the outcome only while this request still owns the consultation.
async function consult(): Promise<Outcome | undefined> {
  const request = new AbortController()
  activeRequest = request
  requesting.value = true
  const outcome = await requestRoute(props.routeId, request.signal)
  if (activeRequest !== request) {
    return undefined
  }
  activeRequest = undefined
  requesting.value = false
  return outcome
}

function show(outcome: Outcome): void {
  publication.value = outcome.kind === 'shown' ? outcome.publication : undefined
  state.value = outcome.kind
}

// Starts a consultation of the current route without touching focus.
function open(): void {
  cancel()
  consultation += 1
  publication.value = undefined
  if (!isRouteId(props.routeId)) {
    state.value = 'unavailable'
    return
  }
  if (props.initial?.route.id === props.routeId) {
    show({ kind: 'shown', publication: props.initial })
    return
  }
  state.value = 'loading'
}

async function openLive(): Promise<void> {
  if (state.value !== 'loading') {
    return
  }
  const owner = consultation
  const outcome = await consult()
  // A route change may start after the request settles but before this resumes.
  if (outcome !== undefined && owner === consultation) {
    show(outcome)
  }
}

async function retry(): Promise<void> {
  if (activeRequest !== undefined) {
    return
  }
  const owner = consultation
  const outcome = await consult()
  if (outcome === undefined || owner !== consultation) {
    return
  }
  const ownsFocus = document.activeElement === retryButton.value
  show(outcome)
  if (!ownsFocus || outcome.kind === 'error') {
    return
  }
  await nextTick()
  if (owner === consultation) {
    ;(outcome.kind === 'shown' ? heading.value : statusLine.value)?.focus()
  }
}

open()

watch(shownPublication, (current) => emit('shown', current))

watch([() => props.routeId, () => props.initial], () => {
  open()
  void openLive()
})

onMounted(() => {
  void openLive()
})

onBeforeUnmount(() => {
  cancel()
  consultation += 1
})
</script>

<template>
  <article>
    <h1
      ref="heading"
      tabindex="-1"
      :lang="name?.lang"
    >
      {{ name?.text ?? text.title }}
    </h1>
    <p
      ref="statusLine"
      role="status"
      aria-live="polite"
      :tabindex="state === 'unavailable' ? -1 : undefined"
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
    <template v-if="shownRoute">
      <p
        data-description
        :lang="description?.lang"
      >
        {{ description?.text }}
      </p>
      <dl>
        <dt>{{ factLabels.duration }}</dt>
        <dd>{{ facts.duration(shownRoute.intendedDurationMinutes) }}</dd>
        <dt>{{ factLabels.distance }}</dt>
        <dd>{{ facts.distance(shownRoute.distanceMeters) }}</dd>
        <dt>{{ factLabels.ascent }}</dt>
        <dd>{{ facts.ascent(shownRoute.ascentMeters) }}</dd>
        <dt>{{ text.accessReviewed }}</dt>
        <dd>
          <time :datetime="shownRoute.accessReviewedOn">{{ facts.calendarDay(shownRoute.accessReviewedOn) }}</time>
        </dd>
        <dt>{{ text.attribution }}</dt>
        <dd>{{ shownRoute.rights.publicAttribution }}</dd>
      </dl>
      <p>{{ text.accessNote }}</p>
    </template>
    <a :href="catalogueHref[locale]">{{ text.catalogueLink }}</a>
  </article>
</template>
