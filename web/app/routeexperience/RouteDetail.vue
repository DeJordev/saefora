<script setup lang="ts">
/**
 * One published route for one interface locale: its editorial facts (name,
 * description, exact duration, distance, ascent, recorded access-review date
 * and public attribution) followed by the summary of its live evaluation.
 *
 * A static publication for the same route renders before JavaScript. Every
 * valid opening then makes one live consultation; a token other than the
 * shown one is announced without naming what changed.
 *
 * The consultation, its ownership and the shown pair belong to
 * useRouteDetailConsultation; this component owns focus. Route and evaluation
 * retries are explicit. A retry keeps focus on its control while loading and
 * moves focus afterwards only when that control still owns it and the
 * consultation is still current. Initial loading never moves focus. Changes
 * of the shown publication, including its removal, are emitted as `shown` so
 * the page can describe the route it presents. The summary is keyed by route
 * id, so its selected day survives a same-route replacement, even with a
 * changed token, but never reaches another route.
 */
import { computed, nextTick, ref, watch } from 'vue'

import { messages, type Locale } from '../i18n/messages'
import RouteEvaluationSummary from './RouteEvaluationSummary.vue'
import { displayText, routeFactFormat } from './route-facts'
import type { RoutePublication } from './route-publication'
import { useRouteDetailConsultation, type ConsultationOutcome } from './useRouteDetailConsultation'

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

const { state, evaluationView, replaced, requesting, shownPublication, show, retry: consultAgain }
  = useRouteDetailConsultation({ routeId: () => props.routeId, initial: () => props.initial })
const heading = ref<HTMLHeadingElement>()
const statusLine = ref<HTMLParagraphElement>()
const retryButton = ref<HTMLButtonElement>()
const summary = ref<InstanceType<typeof RouteEvaluationSummary>>()

const text = computed(() => messages[props.locale].detail)
const factLabels = computed(() => messages[props.locale].routeFacts)
const facts = computed(() => routeFactFormat(props.locale))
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

async function retry(): Promise<void> {
  const settled = await consultAgain('route')
  if (settled === undefined) {
    return
  }
  const { outcome } = settled
  const ownsFocus = document.activeElement === retryButton.value
  show(outcome)
  if (!ownsFocus || outcome.kind === 'error') {
    return
  }
  await nextTick()
  if (settled.owns()) {
    ;(outcome.kind === 'shown' ? heading.value : statusLine.value)?.focus()
  }
}

// Focus target after an evaluation retry, or undefined when the control stays.
function evaluationRetryFocus(outcome: ConsultationOutcome): (() => void) | undefined {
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
  const settled = await consultAgain('evaluation')
  if (settled === undefined) {
    return
  }
  const ownsFocus = summary.value?.retryHasFocus() === true
  show(settled.outcome)
  const moveFocus = ownsFocus ? evaluationRetryFocus(settled.outcome) : undefined
  if (moveFocus === undefined) {
    return
  }
  await nextTick()
  if (settled.owns()) {
    moveFocus()
  }
}

watch(shownPublication, (current) => emit('shown', current))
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
