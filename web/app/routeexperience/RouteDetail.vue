<script setup lang="ts">
/**
 * One published route for one interface locale: name, facts and live summary.
 * Static publication renders before JavaScript; opening makes one live
 * consultation, announcing token replacement without naming what changed.
 *
 * useRouteDetailConsultation owns consultation and shown state; this component
 * owns focus. Retries are explicit: focus stays on the control while loading
 * and moves afterwards only if it still owns focus and the consultation is
 * current. Initial loading never moves focus. Shown-publication changes emit
 * `shown`; the summary is keyed by routeId so the selected day survives
 * same-route replacements. Linked days pass down; accepted days re-emit `day`.
 *
 * The catalogue link keeps a real href and resolves same-tab return after
 * mount. Forecast context follows any recognized evaluation, withholding
 * refresh on temporary failure. Refresh keeps focus unless withdrawal removes
 * the focused control (then focuses statusLine). With a style URL, the map
 * follows facts; withdrawal removing a focused control focuses statusLine.
 *
 * Methodology stays last while facts show, closing on each newly accepted
 * evaluation or route change (preserving the element and summary focus).
 */
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { ArrowLeft } from 'lucide-vue-next'

import { methodologyPolicy } from '../hikingevaluation/methodology-policy'
import { messages, type Locale } from '../i18n/messages'
import ObservationContext from '../observationhistory/ObservationContext.vue'
import RouteBreadcrumbs from './RouteBreadcrumbs.vue'
import RouteEvaluationSummary from './RouteEvaluationSummary.vue'
import RouteDetailMap from './RouteDetailMap.vue'
import RouteFacts from './RouteFacts.vue'
import RouteForecastContext, { type RefreshState } from './RouteForecastContext.vue'
import RouteMethodology from './RouteMethodology.vue'
import RouteTerritoryLinks from './RouteTerritoryLinks.vue'
import type { DetailTerritory } from './detail-territory'
import { forecastContext } from './forecast-context'
import { cataloguePath, type DateRecognition } from './navigation-query'
import { appliedPolicyVersion } from './route-evaluation'
import { displayRouteName } from './route-facts'
import type { RoutePublication } from './route-publication'
import { followsInPlace, type CatalogueReturnNavigation } from './useCatalogueNavigation'
import { useRouteDetailConsultation, type ConsultationOutcome } from './useRouteDetailConsultation'

const props = defineProps<{
  locale: Locale
  routeId: string
  /** Guarded static publication; used only when it belongs to routeId. */
  initial?: RoutePublication
  /** Territory pages and neighbours of routeId, only in generated pages. */
  territory?: DetailTerritory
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
const name = computed(() => shownRoute.value && displayRouteName(shownRoute.value, props.locale))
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
  <article class="route-detail flex flex-col gap-6">
    <RouteBreadcrumbs
      :locale="locale"
      :publication="shownPublication"
      :territory="territory"
    />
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
      :class="state === 'shown' && !replaced ? 'visually-hidden' : 'm-0 text-sm text-ink-muted'"
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="state === 'error'"
      ref="retryButton"
      type="button"
      class="inline-flex min-h-11 self-start cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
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
          class="flex flex-col gap-6"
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
      <RouteTerritoryLinks
        v-if="territory"
        :locale="locale"
        :territory="territory"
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
      class="route-detail-return inline-flex min-h-11 self-start items-center gap-2 rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-secondary no-underline transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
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

