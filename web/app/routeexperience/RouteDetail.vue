<script setup lang="ts">
/**
 * One published route for one interface locale: its name and facts followed by
 * the summary of its live evaluation.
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
 * changed token, but never reaches another route. A day requested by a
 * shared link is handed to the summary, and the summary's accepted day is
 * re-emitted as `day` for the page to share.
 *
 * The catalogue link keeps a real href. With navigation, a plain click on it
 * goes back to the catalogue this visit was opened from in this tab, whose
 * filtered URL the href then shows, so it restores like browser Back; any
 * other visit opens the initial catalogue of its locale. The return is
 * resolved after mounting, so the generated page never depends on it.
 *
 * The forecast context follows the summary for any recognized evaluation.
 * Its refresh control is withheld for a temporary failure, whose summary
 * retry already covers it. Refresh keeps focus on its control; only when an
 * unavailable answer removes the focused control does focus move to the
 * route status line, and only if the consultation is still current.
 *
 * With a configured style, the shown publication's map follows the facts. A
 * withdrawal that removes a focused route control moves focus to the
 * unavailable status line, unless focus has since moved elsewhere.
 *
 * The methodology disclosure comes last for as long as route facts are shown,
 * explaining the applied policy or, without one, the documented policy. It is
 * closed by each newly accepted evaluation, including an identical refresh,
 * and by any change of the shown route; a day change, a rerender or a pending
 * or failed refresh keeps it as it is. Closing reuses the same element, so a
 * focused summary keeps focus.
 */
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { ArrowLeft } from 'lucide-vue-next'

import { methodologyPolicy } from '../hikingevaluation/methodology-policy'
import { messages, type Locale } from '../i18n/messages'
import ObservationContext from '../observationhistory/ObservationContext.vue'
import RouteEvaluationSummary from './RouteEvaluationSummary.vue'
import RouteDetailMap from './RouteDetailMap.vue'
import RouteFacts from './RouteFacts.vue'
import RouteForecastContext, { type RefreshState } from './RouteForecastContext.vue'
import RouteMethodology from './RouteMethodology.vue'
import { forecastContext } from './forecast-context'
import { cataloguePath, type DateRecognition } from './navigation-query'
import { appliedPolicyVersion } from './route-evaluation'
import { displayText } from './route-facts'
import type { RoutePublication } from './route-publication'
import { followsInPlace, type CatalogueReturnNavigation } from './useCatalogueNavigation'
import { useRouteDetailConsultation, type ConsultationOutcome } from './useRouteDetailConsultation'

const props = defineProps<{
  locale: Locale
  routeId: string
  /** Guarded static publication; used only when it belongs to routeId. */
  initial?: RoutePublication
  /** Day requested by a shared link of this route. */
  linkedDate?: DateRecognition
  /** Same-tab navigation back to the catalogue; without it the link is ordinary. */
  navigation?: CatalogueReturnNavigation
  /** Deployment-configured map style; without it no map is offered. */
  mapStyleUrl?: string
}>()

const emit = defineEmits<{
  shown: [publication: RoutePublication | undefined]
  /** The accepted day the summary shows, or undefined when there is none to share. */
  day: [date: string | undefined]
}>()

const {
  state, evaluationView, replaced, requesting, refreshState, shownPublication, shownEvaluation, show,
  retry: consultAgain, refresh: refreshForecast,
} = useRouteDetailConsultation({ routeId: () => props.routeId, initial: () => props.initial })
const heading = ref<HTMLHeadingElement>()
const statusLine = ref<HTMLParagraphElement>()
const retryButton = ref<HTMLButtonElement>()
const summary = ref<InstanceType<typeof RouteEvaluationSummary>>()
const contextPanel = ref<InstanceType<typeof RouteForecastContext>>()
const routeFacts = ref<InstanceType<typeof RouteFacts>>()
const routeMap = ref<InstanceType<typeof RouteDetailMap>>()
const observationContext = ref<InstanceType<typeof ObservationContext>>()

const text = computed(() => messages[props.locale].detail)
const shownRoute = computed(() => shownPublication.value?.route)
const name = computed(() => shownRoute.value && displayText(shownRoute.value.name, props.locale))
const context = computed(() => shownEvaluation.value && forecastContext(shownEvaluation.value))
const policy = computed(() => methodologyPolicy(shownEvaluation.value && appliedPolicyVersion(shownEvaluation.value)))
const methodologyOpen = ref(false)
const returnPath = ref<string>()
const catalogueHref = computed(() => returnPath.value ?? cataloguePath(props.locale))
const refresh = computed<RefreshState>(() => (shownEvaluation.value?.outcome.status === 'temporary_failure' ? 'withheld' : refreshState.value))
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
  if (!settled?.owns()) {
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
  if (!settled?.owns()) {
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

async function refreshEvaluation(): Promise<void> {
  const settled = await refreshForecast(() => contextPanel.value?.controlHasFocus() === true)
  if (settled?.result !== 'unavailable' || !settled.heldFocus) {
    return
  }
  await nextTick()
  if (settled.owns()) {
    statusLine.value?.focus()
  }
}

function toCatalogue(event: MouseEvent): void {
  const navigation = props.navigation
  if (navigation === undefined || !followsInPlace(event)) {
    return
  }
  event.preventDefault()
  if (navigation.returnPath() === undefined) {
    navigation.open(cataloguePath(props.locale))
  } else {
    navigation.back()
  }
}

onMounted(() => { returnPath.value = props.navigation?.returnPath() })

watch(shownPublication, (current) => emit('shown', current))
// Check focus before the render removes the route controls.
watch(shownPublication, async (current) => {
  const heldFocus = routeFacts.value?.containsFocus() || routeMap.value?.containsFocus() || observationContext.value?.containsFocus()
  if (current !== undefined || !heldFocus) {
    return
  }
  await nextTick()
  const active = document.activeElement
  if (state.value === 'unavailable' && (active === null || active === document.body)) {
    statusLine.value?.focus()
  }
})
watch([shownEvaluation, () => shownRoute.value?.id], ([evaluation, id], [, previousId]) => {
  if (evaluation !== undefined || id !== previousId) {
    methodologyOpen.value = false
  }
})
</script>

<template>
  <article class="route-detail space-y-6">
    <h1
      ref="heading"
      tabindex="-1"
      :lang="name?.lang"
      class="m-0 font-heading text-3xl font-bold tracking-tight text-ink sm:text-4xl"
    >
      {{ name?.text ?? text.title }}
    </h1>
    <p
      ref="statusLine"
      role="status"
      aria-live="polite"
      :tabindex="state === 'unavailable' ? -1 : undefined"
      class="m-0 text-sm text-ink-muted"
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="state === 'error'"
      ref="retryButton"
      type="button"
      class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
      @click="retry"
    >
      {{ text.retry }}
    </button>
    <template v-if="shownRoute">
      <div
        data-route-overview
        class="grid grid-cols-1 items-start gap-6"
        :class="{ 'lg:grid-cols-12': mapStyleUrl && shownPublication }"
      >
        <div
          data-route-facts
          class="space-y-6"
          :class="{ 'lg:col-span-5': mapStyleUrl && shownPublication }"
        >
          <RouteFacts
            ref="routeFacts"
            :locale="locale"
            :route="shownRoute"
          />
        </div>
        <RouteDetailMap
          v-if="mapStyleUrl && shownPublication"
          ref="routeMap"
          class="lg:col-span-7"
          :locale="locale"
          :route-id="shownRoute.id"
          :publication-token="shownPublication.publicationToken"
          :track="shownRoute.track"
          :style-url="mapStyleUrl"
        />
      </div>
      <RouteEvaluationSummary
        :key="routeId"
        ref="summary"
        :locale="locale"
        :intended-duration-minutes="shownRoute.intendedDurationMinutes"
        :view="evaluationView"
        :linked-date="linkedDate"
        @retry="retryEvaluation"
        @day="emit('day', $event)"
      />
      <RouteForecastContext
        v-if="context"
        ref="contextPanel"
        :locale="locale"
        :context="context"
        :refresh="refresh"
        @refresh="refreshEvaluation"
      />
      <ObservationContext
        v-if="shownRoute.evaluationPoints?.length"
        :key="shownRoute.id"
        ref="observationContext"
        :locale="locale"
        :points="shownRoute.evaluationPoints"
      />
      <RouteMethodology
        :key="routeId"
        v-model:open="methodologyOpen"
        :locale="locale"
        :policy="policy"
        :run="context?.run"
        :origin="shownRoute.origin"
      />
    </template>
    <a
      class="route-detail-return inline-flex min-h-11 items-center gap-2 rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-secondary no-underline transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
      :href="catalogueHref"
      @click="toCatalogue"
    >
      <ArrowLeft
        class="size-4 shrink-0"
        aria-hidden="true"
      />{{ text.catalogueLink }}
    </a>
  </article>
</template>

