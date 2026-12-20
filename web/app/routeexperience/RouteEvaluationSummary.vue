<script setup lang="ts">
/**
 * Candidate window summary of one route evaluation. Presents the server's
 * outcome as supplied in start order (Europe/Madrid with UTC offset), with a
 * textual category and principal limiting condition when supplied; never
 * evaluates or chooses a limit. RouteCandidateWindows renders the shown day
 * via CandidateMasterDetail (CandidateConditions.vue).
 *
 * One Europe/Madrid start day is shown at a time through day pills, initially
 * the linked day or first available day. Choosing a day filters locally and
 * announces the count in a polite status region; later evaluations keep the
 * day if present or fall back with an explanation. A linked day waits for the
 * first non-temporary evaluation answering for the horizon and then emits
 * `day` on every accepted change. Master-Detail selection resets on each day
 * or new evaluation object without moving focus. `retry` is emitted only for
 * retryable, non-pending outcomes; `retryHasFocus`/`focusHeading` let the
 * owner manage focus after retry.
 */
import { computed, ref, watch } from 'vue'

import type { CandidateWindow } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { candidateDays, reconcileDay, type CandidateDay, type DaySelection } from '../hikingevaluation/candidate-day'
import { candidateRow as presentCandidate, dayZone, type CandidateRow } from '../hikingevaluation/candidate-row'
import { localDateLabel } from '../hikingevaluation/candidate-time'
import type { DateRecognition } from './navigation-query'
import RouteCandidateWindows from './RouteCandidateWindows.vue'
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
const dayNoticeVisible = ref(false)
// True until an evaluation answers for the horizon and so settles the link.
let linkPending = true
let reported: { date: string | undefined } | undefined
const selectedDay = computed(() => days.value.find((day) => day.date === selectedDate.value))
const rows = computed(() => selectedDay.value?.candidates.map(candidateRow) ?? [])
const zone = computed(() => dayZone(rows.value))
const durationChip = computed(() => {
  const current = evaluation.value
  if (current === undefined) {
    return ''
  }
  const evaluatedMinutes = current.durationHours * 60
  const evaluatedLabel = facts.value.duration(evaluatedMinutes)
  if (evaluatedMinutes === props.intendedDurationMinutes) {
    return text.value.durationChip.replace('{evaluated}', evaluatedLabel)
  }
  return text.value.durationChipRounded
    .replace('{evaluated}', evaluatedLabel)
    .replace('{intended}', facts.value.duration(props.intendedDurationMinutes))
})
const passiveStatus = computed(() => (
  outcome.value?.status === 'ready' && outcome.value.candidates.some((window) => window.category === 'favorable')
))
// Counts evaluation objects so that a replacement starts a fresh selection.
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

// Starts are distinct in a valid evaluation; the index keeps any duplicate separate,
// and the generation starts a new selection for every replaced evaluation.
function candidateRow(window: CandidateWindow, index: number): CandidateRow {
  return presentCandidate(window, props.locale, `${evaluationGeneration.value}-${index}-${window.start}`)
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
  dayNoticeVisible.value = dayMessage.value !== ''
  report(selection.date)
}, { immediate: true })

function selectDay(date: string): void {
  selectedDate.value = date
  dayMessage.value = selectedDay.value === undefined ? '' : shownMessage(selectedDay.value)
  dayNoticeVisible.value = false
  report(date)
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
    class="route-evaluation flex flex-col gap-5 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
    aria-labelledby="route-evaluation-title"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2
        id="route-evaluation-title"
        ref="heading"
        tabindex="-1"
        class="m-0 font-heading text-2xl font-bold text-ink"
      >
        {{ text.title }}
      </h2>
      <p
        v-if="evaluation"
        data-duration-chip
        class="m-0 inline-flex flex-wrap items-center rounded-full border border-border bg-surface-subtle px-3.5 py-1.5 text-sm font-medium text-ink tabular-nums"
      >
        {{ durationChip }}
      </p>
    </div>
    <p
      role="status"
      aria-live="polite"
      :class="passiveStatus ? 'visually-hidden' : 'm-0 text-sm text-ink-muted'"
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="retryable"
      ref="retryButton"
      type="button"
      :aria-disabled="retrying ? 'true' : undefined"
      class="inline-flex min-h-11 self-start cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
      @click="onRetry"
    >
      {{ text.retry }}
    </button>
    <div
      v-if="days.length > 0"
      data-day-selector
      class="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-4 print:hidden"
    >
      <div
        role="group"
        :aria-label="text.day"
        class="flex flex-wrap items-center gap-2"
      >
        <button
          v-for="day in days"
          :key="day.date"
          type="button"
          data-day-pill
          :data-day-date="day.date"
          :aria-pressed="day.date === selectedDate ? 'true' : 'false'"
          class="inline-flex min-h-11 cursor-pointer items-center rounded-full border px-4 py-2 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          :class="day.date === selectedDate
            ? 'border-primary bg-primary text-on-primary shadow-[var(--shadow-card)]'
            : 'border-border-strong bg-surface text-ink hover:bg-surface-subtle'"
          @click="selectDay(day.date)"
        >
          {{ dayLabel(day) }}
        </button>
      </div>
      <span
        v-if="zone"
        data-day-zone
        class="text-sm font-medium text-ink-muted tabular-nums"
      >
        {{ zone }}
      </span>
    </div>
    <p
      role="status"
      aria-live="polite"
      data-day-status
      :class="dayNoticeVisible && dayMessage ? 'm-0 text-sm text-ink-muted' : 'visually-hidden'"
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

