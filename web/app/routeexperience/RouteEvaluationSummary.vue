<script setup lang="ts">
/**
 * Candidate window summary of one route evaluation. It presents the server's
 * outcome as supplied: every candidate separately in start order, in
 * Europe/Madrid time with its UTC offset, with a textual category and the
 * principal limiting condition only when the server supplies one. It never
 * evaluates, shortens a window or chooses a limit. RouteCandidateWindows
 * renders the shown day; each row expands into its condition evidence
 * (CandidateConditions.vue); run details belong elsewhere.
 *
 * Candidates are shown one Europe/Madrid start day at a time through a native
 * selector, initially the day requested by a shared link or else the first
 * available day. The selected day is presentation state: a later evaluation
 * keeps it while it still has candidates and otherwise falls back to the
 * first day with an announced explanation. Choosing a day filters the current
 * evaluation without a consultation and announces the day and its window
 * count.
 *
 * A linked day waits for the first evaluation that answers for the forecast
 * horizon; a temporary failure does not. That evaluation explains a malformed
 * or unavailable link, and without candidates keeps a valid linked day for a
 * later evaluation of the same route. From then on every change of the
 * accepted day, including that first one, is emitted as `day` so the owner can
 * share it; nothing is emitted before.
 *
 * Disclosures open independently and start closed for every shown day and
 * every new evaluation object, even one with the same starts; rendering the
 * same evaluation again keeps them. Starting over remounts them, so it never
 * moves focus.
 *
 * Its own status line announces evaluation loading and outcomes separately
 * from the route facts. The owner performs consultations: `retry` is emitted
 * only for a retryable outcome and not while a retry is pending, when the
 * control stays mounted and focusable. The owner decides focus after a retry
 * with `retryHasFocus` and `focusHeading`.
 */
import { computed, ref, watch } from 'vue'

import type { CandidateWindow } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { candidateDays, reconcileDay, type CandidateDay, type DaySelection } from '../hikingevaluation/candidate-day'
import { candidateTime, localDateLabel, type LocalInstant } from '../hikingevaluation/candidate-time'
import type { DateRecognition } from './navigation-query'
import RouteCandidateWindows, { type CandidateRow } from './RouteCandidateWindows.vue'
import type { EvaluationView } from './route-evaluation'
import { routeFactFormat } from './route-facts'

const props = defineProps<{
  locale: Locale
  /** Exact editorial duration of the route the evaluation belongs to. */
  intendedDurationMinutes: number
  view: EvaluationView
  /** Day requested by a shared link, read when the first evaluation settles it. */
  linkedDate?: DateRecognition
}>()

const emit = defineEmits<{
  retry: []
  /** The accepted day now shown, or undefined when there is none to share. */
  day: [date: string | undefined]
}>()

const heading = ref<HTMLHeadingElement>()
const retryButton = ref<HTMLButtonElement>()

const text = computed(() => messages[props.locale].evaluation)
const facts = computed(() => routeFactFormat(props.locale))
const evaluation = computed(() => (props.view.kind === 'evaluated' ? props.view.evaluation : undefined))
const outcome = computed(() => evaluation.value?.outcome)
const days = computed(() => (outcome.value?.status === 'ready' ? candidateDays(outcome.value.candidates) : []))
const selectedDate = ref<string>()
const dayMessage = ref('')
// True until an evaluation answers for the horizon and so settles the link.
let linkPending = true
let reported: { date: string | undefined } | undefined
const selectedDay = computed(() => days.value.find((day) => day.date === selectedDate.value))
const rows = computed(() => selectedDay.value?.candidates.map(candidateRow) ?? [])
// Counts evaluation objects so that a replacement remounts closed disclosures.
const evaluationGeneration = ref(0)
watch(evaluation, () => {
  evaluationGeneration.value += 1
})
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

const clock = (local: LocalInstant) => `${local.time} (UTC${local.utcOffset})`
const datedClock = (local: LocalInstant) => `${localDateLabel(local.instant, props.locale)}, ${clock(local)}`

// The principal limit is named only when the server supplies one.
function limitText(window: CandidateWindow): string {
  const indicator = window.limitingCondition?.indicator
  return indicator === undefined ? '' : `. ${text.value.limitingCondition}: ${text.value.conditions[indicator]}`
}

function candidateRow(window: CandidateWindow, index: number): CandidateRow {
  const { start, end, endsOnLaterDate } = candidateTime(window)
  const startLabel = datedClock(start)
  const endLabel = endsOnLaterDate ? datedClock(end) : clock(end)
  return {
    // Starts are distinct in a valid evaluation; the index keeps any duplicate separate.
    key: `${evaluationGeneration.value}-${index}-${window.start}`,
    window,
    category: window.category,
    limit: limitText(window),
    start: { instant: start.instant, label: startLabel },
    end: { instant: end.instant, label: endLabel },
    label: `${startLabel} – ${endLabel}`,
  }
}

const dayLabel = (day: CandidateDay<CandidateWindow>) => localDateLabel(day.candidates[0]!.start, props.locale)

function shownMessage(day: CandidateDay<CandidateWindow>): string {
  const count = day.candidates.length
  const template = count === 1 ? text.value.dayShownOne : text.value.dayShownOther
  return template.replace('{day}', dayLabel(day)).replace('{count}', String(count))
}

function linkedDayMessage(selection: DaySelection): string {
  const linked = props.linkedDate
  const shown = selectedDay.value
  if (linked?.rejected === true) {
    return shown === undefined ? text.value.linkedDay.invalidNoDays : `${text.value.linkedDay.invalidFirstDay} ${shownMessage(shown)}`
  }
  if (linked?.date === undefined) {
    return ''
  }
  if (shown === undefined) {
    return text.value.linkedDay.unavailableNoDays
  }
  return selection.previousDateUnavailable ? `${text.value.linkedDay.unavailableFirstDay} ${shownMessage(shown)}` : ''
}

function report(date: string | undefined): void {
  if (reported === undefined || reported.date !== date) {
    reported = { date }
    emit('day', date)
  }
}

function fallbackMessage(selection: DaySelection): string {
  const shown = selectedDay.value
  if (shown === undefined && selection.date !== undefined && props.linkedDate?.date !== undefined
    && outcome.value !== undefined && outcome.value.status !== 'temporary_failure') {
    return text.value.linkedDay.unavailableNoDays
  }
  return selection.previousDateUnavailable && shown !== undefined ? `${text.value.previousDayUnavailable} ${shownMessage(shown)}` : ''
}

// Pre-flush, so a replaced evaluation never renders rows of a stale selection.
// The evaluation that settles the link reconciles the linked day; later ones
// reconcile the selected day.
watch(days, (current) => {
  const settling = linkPending
  const status = outcome.value?.status
  if (settling && (status === undefined || status === 'temporary_failure')) {
    return
  }
  linkPending = false
  const selection = reconcileDay(current, settling ? props.linkedDate?.date : selectedDate.value)
  selectedDate.value = selection.date
  dayMessage.value = settling ? linkedDayMessage(selection) : fallbackMessage(selection)
  report(selection.date)
}, { immediate: true })

function onDayChange(event: Event): void {
  selectedDate.value = (event.target as HTMLSelectElement).value
  dayMessage.value = selectedDay.value === undefined ? '' : shownMessage(selectedDay.value)
  report(selectedDate.value)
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
  <section
    class="route-evaluation space-y-5 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
    aria-labelledby="route-evaluation-title"
  >
    <h2
      id="route-evaluation-title"
      ref="heading"
      tabindex="-1"
      class="m-0 font-heading text-2xl font-bold text-ink"
    >
      {{ text.title }}
    </h2>
    <p
      role="status"
      aria-live="polite"
      class="m-0 text-sm text-ink-muted"
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="retryable"
      ref="retryButton"
      type="button"
      :aria-disabled="retrying ? 'true' : undefined"
      class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
      @click="onRetry"
    >
      {{ text.retry }}
    </button>
    <dl
      v-if="evaluation"
      class="fact-list m-0 max-w-none rounded-xl border border-border bg-surface-subtle px-4 py-3 tabular-nums"
    >
      <dt>{{ text.editorialDuration }}</dt>
      <dd>{{ facts.duration(intendedDurationMinutes) }}</dd>
      <dt>{{ text.evaluatedDuration }}</dt>
      <dd>{{ facts.duration(evaluation.durationHours * 60) }}</dd>
    </dl>
    <p
      v-if="days.length > 0"
      class="field m-0 flex-row flex-wrap items-center gap-3"
    >
      <label
        for="route-evaluation-day"
        class="text-sm font-semibold text-ink-muted"
      >{{ text.day }}</label>
      <select
        id="route-evaluation-day"
        :value="selectedDate"
        class="min-h-11 rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-sm font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
        @change="onDayChange"
      >
        <option
          v-for="day in days"
          :key="day.date"
          :value="day.date"
        >
          {{ dayLabel(day) }}
        </option>
      </select>
    </p>
    <p
      role="status"
      aria-live="polite"
      data-day-status
      class="m-0 text-sm text-ink-muted"
    >
      {{ dayMessage }}
    </p>
    <RouteCandidateWindows
      :locale="locale"
      :day="selectedDay && dayLabel(selectedDay)"
      :duration-label="evaluation && facts.duration(evaluation.durationHours * 60)"
      :rows="rows"
    />
  </section>
</template>

