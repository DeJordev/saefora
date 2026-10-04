<script setup lang="ts">
/**
 * One published route for one interface locale: its editorial facts (name,
 * description, exact duration, distance, ascent, recorded access-review date
 * and public attribution) followed by the summary of its live evaluation.
 *
 * A static publication for the same route renders before JavaScript. Every
 * valid opening then makes one owned getRouteEvaluation consultation, and a
 * valid response replaces the facts, token and evaluation together; a token
 * other than the shown one is announced without naming what changed. A valid
 * publication with a malformed evaluation keeps only its facts. Withdrawal or
 * a whole-operation failure removes earlier facts and evaluation. A malformed
 * id is unavailable without a request.
 *
 * Route and evaluation retries are explicit and reissue the joint
 * consultation under the same ownership: a route change or unmount aborts it,
 * clears earlier data and makes every late settlement and pending focus move
 * inert. A retry keeps focus on its control while loading and moves focus
 * afterwards only when that control still owns it. Initial loading never
 * moves focus. Changes of the shown publication, including its removal, are
 * emitted as `shown` so the page can describe the route it presents. The
 * summary is keyed by route id, so its selected day survives a same-route
 * replacement, even with a changed token, but never reaches another route.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'

import { getRouteEvaluation } from '../../generated'
import { messages, type Locale } from '../i18n/messages'
import RouteEvaluationSummary from './RouteEvaluationSummary.vue'
import { routeEvaluation, type EvaluationView, type RouteEvaluation } from './route-evaluation'
import { displayText, routeFactFormat } from './route-facts'
import { isRouteId, type RoutePublication } from './route-publication'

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
type Outcome =
  | { kind: 'shown', publication: RoutePublication, evaluation: RouteEvaluation | undefined }
  | { kind: 'unavailable' }
  | { kind: 'error' }

const state = ref<State>('loading')
const publication = shallowRef<RoutePublication>()
const evaluationView = shallowRef<EvaluationView>({ kind: 'loading', retrying: false })
// The latest response replaced a different shown publication.
const replaced = ref(false)
const requesting = ref(false)
const heading = ref<HTMLHeadingElement>()
const statusLine = ref<HTMLParagraphElement>()
const retryButton = ref<HTMLButtonElement>()
const summary = ref<InstanceType<typeof RouteEvaluationSummary>>()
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
  // An evaluation retry keeps the route shown; only route loading is announced here.
  if (state.value === 'loading' || (requesting.value && state.value === 'error')) {
    return text.value.loading
  }
  if (state.value === 'shown') {
    return replaced.value ? text.value.replaced : text.value.loaded
  }
  return text.value[state.value]
})

async function requestRoute(routeId: string, signal: AbortSignal): Promise<Outcome> {
  try {
    const result = await getRouteEvaluation({ path: { routeId }, signal })
    // 400 cannot name a route and 404 is the generic unavailable answer.
    const status = result.response?.status
    if (status === 404 || status === 400) {
      return { kind: 'unavailable' }
    }
    const current = result.error === undefined ? routeEvaluation(result.data, routeId) : undefined
    return current === undefined ? { kind: 'error' } : { kind: 'shown', ...current }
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
  const shownToken = shownPublication.value?.publicationToken
  if (outcome.kind !== 'shown') {
    publication.value = undefined
    replaced.value = false
    state.value = outcome.kind
    return
  }
  replaced.value = shownToken !== undefined && shownToken !== outcome.publication.publicationToken
  publication.value = outcome.publication
  evaluationView.value = outcome.evaluation === undefined
    ? { kind: 'invalid' }
    : { kind: 'evaluated', evaluation: outcome.evaluation }
  state.value = 'shown'
}

// Starts a consultation of the current route without touching focus.
function open(): void {
  cancel()
  consultation += 1
  publication.value = undefined
  replaced.value = false
  evaluationView.value = { kind: 'loading', retrying: false }
  if (!isRouteId(props.routeId)) {
    state.value = 'unavailable'
    return
  }
  if (props.initial?.route.id === props.routeId) {
    publication.value = props.initial
    state.value = 'shown'
    return
  }
  state.value = 'loading'
}

async function openLive(): Promise<void> {
  if (!isRouteId(props.routeId)) {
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

// Focus target after an evaluation retry, or undefined when the control stays.
function evaluationRetryFocus(outcome: Outcome): (() => void) | undefined {
  if (outcome.kind === 'unavailable') {
    return () => statusLine.value?.focus()
  }
  if (outcome.kind === 'error') {
    return () => retryButton.value?.focus()
  }
  const settled = evaluationView.value
  const stillRetryable = settled.kind === 'invalid'
    || (settled.kind === 'evaluated' && settled.evaluation.outcome.status === 'temporary_failure')
  return stillRetryable ? undefined : () => summary.value?.focusHeading()
}

async function retryEvaluation(): Promise<void> {
  if (activeRequest !== undefined) {
    return
  }
  const owner = consultation
  evaluationView.value = { kind: 'loading', retrying: true }
  const outcome = await consult()
  if (outcome === undefined || owner !== consultation) {
    return
  }
  const ownsFocus = summary.value?.retryHasFocus() === true
  show(outcome)
  const moveFocus = ownsFocus ? evaluationRetryFocus(outcome) : undefined
  if (moveFocus === undefined) {
    return
  }
  await nextTick()
  if (owner === consultation) {
    moveFocus()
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
      <RouteEvaluationSummary
        :key="routeId"
        ref="summary"
        :locale="locale"
        :intended-duration-minutes="shownRoute.intendedDurationMinutes"
        :view="evaluationView"
        @retry="retryEvaluation"
      />
    </template>
    <a :href="catalogueHref[locale]">{{ text.catalogueLink }}</a>
  </article>
</template>
