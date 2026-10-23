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
 * The owner keeps this component mounted and passes only the candidates of the
 * accepted evaluation, empty while loading or after any other outcome. It
 * performs no request, timer, storage or history operation.
 */
import { computed, ref, watch } from 'vue'

import type { CandidateWindow, Coordinate } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { candidateDays, reconcileDay, type CandidateDay, type DaySelection } from '../hikingevaluation/candidate-day'
import { candidateTime, localDateLabel, type LocalInstant } from '../hikingevaluation/candidate-time'
import { locationMessages } from './messages'

const props = defineProps<{
  locale: Locale
  /** The confirmed point the candidates belong to. */
  point: Coordinate | undefined
  /** Candidates of the accepted evaluation; empty when none is current. */
  candidates: readonly CandidateWindow[]
  /** Window duration named by the heading. */
  durationHours: number
}>()

const text = computed(() => locationMessages[props.locale].consultation)
const evaluationText = computed(() => messages[props.locale].evaluation)
const days = computed(() => candidateDays(props.candidates))
const pointKey = computed(() => (props.point === undefined ? undefined : `${props.point.latitude} ${props.point.longitude}`))
const selectedDate = ref<string>()
const dayMessage = ref('')
const selectedDay = computed(() => days.value.find((day) => day.date === selectedDate.value))
const rows = computed(() => selectedDay.value?.candidates.map(candidateRow) ?? [])

const clock = (local: LocalInstant) => `${local.time} (UTC${local.utcOffset})`
const datedClock = (local: LocalInstant) => `${localDateLabel(local.instant, props.locale)}, ${clock(local)}`
const dayLabel = (day: CandidateDay<CandidateWindow>) => localDateLabel(day.candidates[0]!.start, props.locale)

function candidateRow(window: CandidateWindow, index: number) {
  const { start, end, endsOnLaterDate } = candidateTime(window)
  const indicator = window.limitingCondition?.indicator
  const limit = indicator === undefined ? '' : ` ${evaluationText.value.limitingCondition}: ${evaluationText.value.conditions[indicator]}.`
  return {
    key: `${index}-${window.start}`,
    window,
    start: datedClock(start),
    end: endsOnLaterDate ? datedClock(end) : clock(end),
    summary: `: ${evaluationText.value.categories[window.category]}.${limit}`,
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

// One pre-flush watcher, so a point change and its candidates settle together
// and no row of a stale selection is ever rendered.
watch([pointKey, days], ([key, current], [previousKey]) => {
  const selection = reconcileDay(current, key === previousKey ? selectedDate.value : undefined)
  selectedDate.value = selection.date
  dayMessage.value = fallbackMessage(selection)
}, { immediate: true })

function onDayChange(event: Event): void {
  selectedDate.value = (event.target as HTMLSelectElement).value
  dayMessage.value = selectedDay.value === undefined ? '' : shownMessage(selectedDay.value)
}
</script>

<template>
  <section
    v-if="days.length > 0"
    aria-labelledby="candidates-heading"
  >
    <h3 id="candidates-heading">
      {{ text.candidates.replace('{hours}', String(durationHours)) }}
    </h3>
    <label for="location-day">{{ evaluationText.day }}</label>
    <select
      id="location-day"
      :value="selectedDate"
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
    <ol>
      <li
        v-for="row in rows"
        :key="row.key"
      >
        <time :datetime="row.window.start">{{ row.start }}</time> – <time :datetime="row.window.end">{{ row.end }}</time>{{ row.summary }}
      </li>
    </ol>
  </section>
  <p
    role="status"
    data-day-status
  >
    {{ dayMessage }}
  </p>
</template>
