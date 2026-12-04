<script setup lang="ts">
/**
 * Candidate windows of the accepted location evaluation, one Europe/Madrid
 * start day at a time through a native selector. Rows present the server's
 * outcome as supplied: every candidate of the day separately in start order,
 * with its UTC offset, a textual category and the principal limiting condition
 * only when the server supplies one; it evaluates and merges nothing.
 *
 * The selected day is presentation state of the confirmed point, compared by
 * its numeric latitude and longitude. A different point starts at its first
 * day, also when it returns to an earlier point. For the same point, a later
 * evaluation keeps the day while it still has candidates and otherwise falls
 * back to the first day with an announced explanation; without candidates the
 * day is kept for that later evaluation, but no day or row is shown. Choosing a
 * day only filters the current candidates and announces the day and its count.
 *
 * A heading names the shown day, so a printed page that drops the selector
 * still states it. Each row leads with its times, its category mark and the
 * principal limit. After that summary, each row expands into its condition
 * evidence through an
 * independent native disclosure (CandidateConditions.vue), named by its window.
 * Disclosures start closed whenever their rows are rendered again: choosing a
 * day, including one shown before, replaces every row, and a new duration or
 * point clears the candidates while it loads. Opening one requests nothing.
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
import CandidateConditions from '../hikingevaluation/CandidateConditions.vue'
import CategoryMark from '../hikingevaluation/CategoryMark.vue'
import { candidateDays, reconcileDay, type CandidateDay, type DaySelection } from '../hikingevaluation/candidate-day'
import { candidateTime, localDateLabel, type LocalInstant } from '../hikingevaluation/candidate-time'
import WindowTimeline from '../ui/WindowTimeline.vue'
import type { WindowTimelineItem } from '../ui/window-timeline'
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
const selectedDay = computed(() => days.value.find((day) => day.date === selectedDate.value))
const rows = computed(() => selectedDay.value?.candidates.map(candidateRow) ?? [])
const durationLabel = computed(() => `${props.durationHours} h`)
const timelineItems = computed<WindowTimelineItem[]>(() => (
  rows.value.map((row) => ({
    key: row.window.start,
    startInstant: row.window.start,
    endInstant: row.window.end,
    category: row.window.category,
    categoryLabel: row.category.split(':')[0] ?? row.category,
  }))
))

const clock = (local: LocalInstant) => `${local.time} (UTC${local.utcOffset})`
const datedClock = (local: LocalInstant) => `${localDateLabel(local.instant, props.locale)}, ${clock(local)}`
const dayLabel = (day: CandidateDay<CandidateWindow>) => localDateLabel(day.candidates[0]!.start, props.locale)

function candidateRow(window: CandidateWindow) {
  const { start, end, endsOnLaterDate } = candidateTime(window)
  const indicator = window.limitingCondition?.indicator
  const limit = indicator === undefined ? '' : ` ${evaluationText.value.limitingCondition}: ${evaluationText.value.conditions[indicator]}.`
  const startLabel = datedClock(start)
  const endLabel = endsOnLaterDate ? datedClock(end) : clock(end)
  return {
    window,
    start: startLabel,
    end: endLabel,
    label: `${startLabel} – ${endLabel}`,
    category: evaluationText.value.categories[window.category],
    limit,
  }
}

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
    emit('day', accepted ? { cause: 'reconciliation', date: selectedDay.value?.date } : { cause: 'unresolved' })
  },
  { immediate: true },
)

function onDayChange(event: Event): void {
  const date = (event.target as HTMLSelectElement).value
  selectedDate.value = date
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
    class="space-y-4 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
  >
    <h3
      id="candidates-heading"
      class="m-0 font-heading text-xl font-bold text-ink"
    >
      {{ text.candidates.replace('{hours}', String(durationHours)) }}
    </h3>
    <div class="field m-0 flex-row flex-wrap items-center gap-3">
      <label
        for="location-day"
        class="text-sm font-semibold text-ink-muted"
      >{{ evaluationText.day }}</label>
      <select
        id="location-day"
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
    </div>
    <h4
      v-if="selectedDay"
      class="candidate-day-heading m-0 border-t border-border pt-4 font-heading text-xl font-semibold text-ink"
    >
      {{ dayLabel(selectedDay) }}
    </h4>
    <WindowTimeline
      v-if="timelineItems.length > 0"
      :locale="locale"
      :items="timelineItems"
      :duration-label="durationLabel"
    />
    <ol class="candidate-windows m-0 list-none space-y-3 p-0">
      <li
        v-for="row in rows"
        :key="row.window.start"
        class="candidate-window candidate-window--inline max-w-none rounded-xl border border-border bg-surface p-4 text-base font-semibold leading-snug text-ink tabular-nums"
        :data-category="row.window.category"
      >
        <time :datetime="row.window.start">{{ row.start }}</time> – <time :datetime="row.window.end">{{ row.end }}</time>: <CategoryMark
          :category="row.window.category"
          :label="row.category"
        />.{{ row.limit }}
        <CandidateConditions
          :locale="locale"
          :candidate="row.window"
          :window-label="row.label"
        />
      </li>
    </ol>
  </section>
  <p
    role="status"
    data-day-status
    class="m-0 text-sm text-ink-muted"
  >
    {{ dayMessage }}
  </p>
</template>
