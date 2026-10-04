<script setup lang="ts">
/**
 * Candidate window summary of one route evaluation. It presents the server's
 * outcome as supplied: every candidate separately in start order, in
 * Europe/Madrid time with its UTC offset, with a textual category and the
 * principal limiting condition only when the server supplies one. It never
 * evaluates, shortens a window or chooses a limit. Expanded evidence,
 * day selection and run details belong to other views.
 *
 * Its own status line announces evaluation loading and outcomes separately
 * from the route facts. The owner performs consultations: `retry` is emitted
 * only for a retryable outcome and not while a retry is pending, when the
 * control stays mounted and focusable. The owner decides focus after a retry
 * with `retryHasFocus` and `focusHeading`.
 */
import { computed, ref } from 'vue'

import type { CandidateWindow } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { candidateTime, chronologicalCandidates, localDateLabel } from './candidate-time'
import type { EvaluationView } from './route-evaluation'
import { routeFactFormat } from './route-facts'

const props = defineProps<{
  locale: Locale
  /** Exact editorial duration of the route the evaluation belongs to. */
  intendedDurationMinutes: number
  view: EvaluationView
}>()

const emit = defineEmits<{ retry: [] }>()

const heading = ref<HTMLHeadingElement>()
const retryButton = ref<HTMLButtonElement>()

const text = computed(() => messages[props.locale].evaluation)
const facts = computed(() => routeFactFormat(props.locale))
const evaluation = computed(() => (props.view.kind === 'evaluated' ? props.view.evaluation : undefined))
const outcome = computed(() => evaluation.value?.outcome)
const rows = computed(() => (
  outcome.value?.status === 'ready' ? chronologicalCandidates(outcome.value.candidates).map(candidateRow) : []
))
const retrying = computed(() => props.view.kind === 'loading' && props.view.retrying)
const retryable = computed(() => (
  retrying.value || props.view.kind === 'invalid' || outcome.value?.status === 'temporary_failure'
))

const statusMessage = computed(() => {
  const current = outcome.value
  if (props.view.kind === 'invalid') {
    return text.value.invalid
  }
  if (current === undefined) {
    return text.value.loading
  }
  switch (current.status) {
    case 'ready':
      return current.candidates.some((window) => window.category === 'favorable') ? text.value.loaded : text.value.noFavorable
    case 'no_forecast':
      return current.reason === 'no_promoted_run' ? text.value.noPromotedRun : text.value.noHorizon
    case 'insufficient_horizon':
      return text.value.insufficientHorizon
    case 'unsupported_duration':
      return text.value.unsupportedDuration.replace('{hours}', String(current.maximumDurationHours))
    case 'temporary_failure':
      return text.value.temporaryFailure
    default:
      return current satisfies never
  }
})

function localLabel(instant: string, time: string, offset: string, withDate: boolean): string {
  const clock = `${time} (UTC${offset})`
  return withDate ? `${localDateLabel(instant, props.locale)}, ${clock}` : clock
}

// The principal limit is named only when the server supplies one.
function limitText(window: CandidateWindow): string {
  const indicator = window.limitingCondition?.indicator
  return indicator === undefined ? '' : `. ${text.value.limitingCondition}: ${text.value.conditions[indicator]}`
}

function candidateRow(window: CandidateWindow, index: number) {
  const { start, end, endsOnLaterDate } = candidateTime(window)
  return {
    // Starts are distinct in a valid evaluation; the index keeps any duplicate separate.
    key: `${index}-${window.start}`,
    category: window.category,
    limit: limitText(window),
    start: { instant: start.instant, label: localLabel(start.instant, start.time, start.utcOffset, true) },
    end: { instant: end.instant, label: localLabel(end.instant, end.time, end.utcOffset, endsOnLaterDate) },
  }
}

function onRetry(): void {
  if (!retrying.value) {
    emit('retry')
  }
}

defineExpose({
  /** Reports whether the retry control currently owns focus. */
  retryHasFocus: () => retryButton.value !== undefined && document.activeElement === retryButton.value,
  /** Moves focus to the summary heading. */
  focusHeading: () => heading.value?.focus(),
})
</script>

<template>
  <section aria-labelledby="route-evaluation-title">
    <h2
      id="route-evaluation-title"
      ref="heading"
      tabindex="-1"
    >
      {{ text.title }}
    </h2>
    <p
      role="status"
      aria-live="polite"
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="retryable"
      ref="retryButton"
      type="button"
      :aria-disabled="retrying ? 'true' : undefined"
      @click="onRetry"
    >
      {{ text.retry }}
    </button>
    <dl v-if="evaluation">
      <dt>{{ text.editorialDuration }}</dt>
      <dd>{{ facts.duration(intendedDurationMinutes) }}</dd>
      <dt>{{ text.evaluatedDuration }}</dt>
      <dd>{{ facts.duration(evaluation.durationHours * 60) }}</dd>
    </dl>
    <ol
      v-if="rows.length > 0"
      :aria-label="text.candidates"
    >
      <li
        v-for="row in rows"
        :key="row.key"
        :data-category="row.category"
      >
        <time :datetime="row.start.instant">{{ row.start.label }}</time>
        –
        <time :datetime="row.end.instant">{{ row.end.label }}</time>{{ ' ' }}<strong>{{ text.categories[row.category] }}</strong>{{ row.limit }}
      </li>
    </ol>
  </section>
</template>
