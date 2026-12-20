<script setup lang="ts">
/**
 * Candidate windows of the accepted location evaluation, one Europe/Madrid
 * start day at a time through a group of day buttons. The shown day presents the
 * server's outcome as supplied in a Master-Detail view
 * (CandidateMasterDetail.vue): every candidate of the day separately in start
 * order, with a textual category and the principal limiting condition only
 * when the server supplies one; it evaluates and merges nothing.
 *
 * The selected day is presentation state of the confirmed point, compared by
 * its numeric latitude and longitude. A different point starts at its first
 * day, also when it returns to an earlier point. For the same point, a later
 * evaluation keeps the day while it still has candidates and otherwise falls
 * back to the first day with an announced explanation; without candidates the
 * day is kept for that later evaluation, but no day or row is shown. Choosing a
 * day only filters the current candidates and announces the day and its count.
 *
 * A heading names the shown day and its UTC offset once, so a printed page
 * that drops the selector still states it. Choosing a day, including one shown
 * before, replaces every row and selects that day's initial window; a new
 * duration or point clears the candidates while it loads. Selecting a window
 * requests nothing.
 *
 * The owner keeps this component mounted and passes only the candidates of the
 * accepted evaluation, empty while loading or after any other outcome; with
 * `availability` it tells an accepted evaluation without candidates apart from
 * none being accepted yet. It performs no request, timer, storage or history
 * operation.
 *
 * A day requested by an opened link belongs to the point given with it and
 * waits, through loading and failures, for an accepted evaluation of that
 * point. That evaluation shows the day if it has candidates and otherwise the
 * first day, or none; either outcome is emitted once as `linked`, without a
 * day status, and the linked day is then spent. Another point, or the owner
 * withdrawing it, drops a pending linked day; a user choice cannot be
 * overridden by it. Every settlement emits `day`: a choice, the day shown after
 * a reconciliation (none when the accepted evaluation has no candidates) or
 * that no evaluation is accepted, so a remembered day is never reported shown.
 */
import { computed, ref, watch } from 'vue'

import type { CandidateWindow, Coordinate } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import CandidateMasterDetail from '../hikingevaluation/CandidateMasterDetail.vue'
import { candidateDays, reconcileDay, type CandidateDay, type DaySelection } from '../hikingevaluation/candidate-day'
import { candidateRow, dayZone } from '../hikingevaluation/candidate-row'
import { localDateLabel } from '../hikingevaluation/candidate-time'
import { locationMessages } from './messages'

const props = withDefaults(defineProps<{
  locale: Locale
  /** The confirmed point the candidates belong to. */
  point: Coordinate | undefined
  /** Candidates of the accepted evaluation; empty when none is current. */
  candidates: readonly CandidateWindow[]
  /** Window duration named by the heading. */
  durationHours: number
  /** Whether empty candidates come from an accepted evaluation; candidates always do. */
  availability?: CandidateAvailability
  /** Local start day, YYYY-MM-DD, requested by an opened link for the current point. */
  linkedDate?: string
}>(), { availability: 'unresolved', linkedDate: undefined })

const emit = defineEmits<{
  day: [report: DayReport]
  linked: [resolution: LinkedDayResolution]
}>()

const text = computed(() => locationMessages[props.locale].consultation)
const evaluationText = computed(() => messages[props.locale].evaluation)
const days = computed(() => candidateDays(props.candidates))
const pointKey = computed(() => (props.point === undefined ? undefined : `${props.point.latitude} ${props.point.longitude}`))
const selectedDate = ref<string>()
const dayMessage = ref('')
const showNotice = ref(false)
const selectedDay = computed(() => days.value.find((day) => day.date === selectedDate.value))
// Starts are distinct within a day of a valid evaluation.
const rows = computed(() => selectedDay.value?.candidates.map((window) => candidateRow(window, props.locale, window.start)) ?? [])
const durationLabel = computed(() => `${props.durationHours} h`)
const dayLabel = (day: CandidateDay<CandidateWindow>) => localDateLabel(day.candidates[0]!.start, props.locale)

function shownMessage(day: CandidateDay<CandidateWindow>): string {
  const count = day.candidates.length
  const template = count === 1 ? evaluationText.value.dayShownOne : evaluationText.value.dayShownOther
  const shown = template.replace('{day}', () => dayLabel(day)).replace('{count}', String(count))
  return day.candidates.some((window) => window.category === 'favorable') ? shown : `${shown} ${text.value.dayNoFavorable}`
}

function fallbackMessage(selection: DaySelection): string {
  const shown = selectedDay.value
  return selection.previousDateUnavailable && shown !== undefined ? `${evaluationText.value.previousDayUnavailable} ${shownMessage(shown)}` : ''
}

// The linked day still pending for the current point; spent once resolved.
let pendingLinkedDate: string | undefined

function syncLinkedDate(
  key: string | undefined,
  previousKey: string | undefined,
  linkedDate: string | undefined,
  previousLinkedDate: string | undefined,
): void {
  if (linkedDate !== previousLinkedDate) {
    pendingLinkedDate = linkedDate
  } else if (key !== previousKey) {
    pendingLinkedDate = undefined
  }
}

function resolveLinked(current: readonly CandidateDay<CandidateWindow>[], date: string): void {
  const shown = current.some((day) => day.date === date)
  selectedDate.value = shown ? date : current[0]?.date ?? selectedDate.value
  dayMessage.value = ''
  pendingLinkedDate = undefined
  emit('linked', { date, outcome: shown ? 'shown' : 'unavailable' })
}

// One pre-flush watcher, so a point change and its candidates settle together
// and no row of a stale selection is ever rendered.
watch(
  [pointKey, days, () => props.availability, () => props.linkedDate],
  ([key, current, availability, linkedDate], [previousKey, previousDays, previousAvailability, previousLinkedDate]) => {
    syncLinkedDate(key, previousKey, linkedDate, previousLinkedDate)
    if (linkedDate === undefined && key === previousKey && current === previousDays && availability === previousAvailability) {
      return
    }
    const accepted = current.length > 0 || availability === 'accepted'
    const selection = reconcileDay(current, key === previousKey ? selectedDate.value : undefined)
    selectedDate.value = selection.date
    dayMessage.value = fallbackMessage(selection)
    if (accepted && pendingLinkedDate !== undefined) {
      resolveLinked(current, pendingLinkedDate)
    }
    showNotice.value = dayMessage.value !== ''
    emit('day', accepted ? { cause: 'reconciliation', date: selectedDay.value?.date } : { cause: 'unresolved' })
  },
  { immediate: true },
)

function selectDay(date: string): void {
  if (date === selectedDate.value) return
  selectedDate.value = date
  showNotice.value = false
  dayMessage.value = selectedDay.value === undefined ? '' : shownMessage(selectedDay.value)
  pendingLinkedDate = undefined
  emit('day', { cause: 'choice', date })
}
</script>

<script lang="ts">
/** Whether the supplied candidates reflect an accepted evaluation, needed only when they are empty. */
export type CandidateAvailability = 'unresolved' | 'accepted'

/** Why the displayed day settled: a user choice, a reconciliation with an accepted evaluation, or none accepted. */
export type DayReport =
  | { cause: 'choice', date: string }
  /** The day shown; undefined when the accepted evaluation has no candidates. */
  | { cause: 'reconciliation', date: string | undefined }
  | { cause: 'unresolved' }

/** How an accepted evaluation answered a linked day. */
export type LinkedDayResolution = { date: string, outcome: 'shown' | 'unavailable' }
</script>

<template>
  <section
    v-if="days.length > 0"
    aria-labelledby="candidates-heading"
    class="flex flex-col gap-4 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
  >
    <h3
      id="candidates-heading"
      class="m-0 font-heading text-xl font-bold text-ink"
    >
      {{ text.candidates }}
      <span class="inline-flex rounded-full bg-surface-subtle px-3 py-1 text-sm font-semibold tabular-nums">
        {{ durationLabel }}
      </span>
    </h3>
    <div
      data-day-selector
      class="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-4 print:hidden"
    >
      <div
        id="location-day"
        role="group"
        :aria-label="evaluationText.day"
        class="flex flex-wrap items-center gap-2"
      >
        <button
          v-for="day in days"
          :key="day.date"
          type="button"
          data-day-pill
          :data-day-date="day.date"
          :aria-pressed="day.date === selectedDate ? 'true' : 'false'"
          class="inline-flex min-h-11 cursor-pointer items-center rounded-full border px-4 py-2 text-sm font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          :class="day.date === selectedDate
            ? 'border-primary bg-primary text-on-primary shadow-[var(--shadow-card)]'
            : 'border-border-strong bg-surface text-ink hover:bg-surface-subtle'"
          @click="selectDay(day.date)"
        >
          {{ dayLabel(day) }}
        </button>
      </div>
      <span
        v-if="selectedDay"
        data-day-zone
        class="text-sm font-medium text-ink-muted tabular-nums"
      >
        {{ dayZone(rows) }}
      </span>
    </div>
    <h4
      v-if="selectedDay"
      class="candidate-day-heading hidden print:block m-0 border-t border-border pt-4 font-heading text-xl font-semibold text-ink"
    >
      {{ dayLabel(selectedDay) }}<span
        class="font-body text-base font-medium text-ink-muted tabular-nums"
      > ({{ dayZone(rows) }})</span>
    </h4>
    <CandidateMasterDetail
      :locale="locale"
      :rows="rows"
      :duration-label="durationLabel"
    />
  </section>
  <p
    role="status"
    data-day-status
    :class="showNotice ? 'm-0 text-sm text-ink-muted' : 'visually-hidden'"
  >
    {{ dayMessage }}
  </p>
</template>
