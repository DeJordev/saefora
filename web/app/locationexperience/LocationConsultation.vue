<script setup lang="ts">
/**
 * Coordinate consultation of a location: two WGS 84 fields, a 2/4/6-hour
 * duration, an explicit confirmation and a candidate summary of the confirmed
 * point. Nothing is requested on mount, while typing, for invalid fields or
 * for a duration chosen before the first confirmation; the confirmed point
 * stays visible apart from later edits, and retry consults it again.
 *
 * Request ownership belongs to useLocationConsultation. A valid confirmation,
 * even during loading, replaces the confirmed point, clears the previous
 * weather and supersedes the earlier consultation; an invalid one changes
 * nothing but the field errors. A changed duration consults the confirmed
 * point again in the same way, whatever the fields hold; their errors stay
 * marked. Retry stays mounted and focusable while it loads but does nothing.
 * Settlement only updates the status line and the summary, so it never moves
 * focus.
 *
 * The summary presents the server's outcome as supplied: every candidate in
 * start order, in Europe/Madrid time with its UTC offset, a textual category
 * and the principal limiting condition only when the server supplies one.
 * Every word follows the locale (Galician when omitted), with category,
 * condition and weekday words from the shared resources; it evaluates nothing.
 */
import { computed, ref } from 'vue'

import type { CandidateWindow, LocationDurationHours, LocationEvaluationOutcome } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { parseCoordinate, type CoordinateAxis, type CoordinateFieldError } from './coordinate-input'
import { locationMessages } from './messages'
import { useLocationConsultation, type SettledOutcome } from './useLocationConsultation'

const props = withDefaults(defineProps<{ locale?: Locale }>(), { locale: 'gl' })
const AXES: readonly CoordinateAxis[] = ['latitude', 'longitude']
const text = computed(() => locationMessages[props.locale].consultation)
const evaluationText = computed(() => messages[props.locale].evaluation)
const weekdays = computed(() => messages[props.locale].calendar.weekdays)
const DURATIONS: readonly LocationDurationHours[] = [2, 4, 6]

const durationHours = ref<LocationDurationHours>(2)
const drafts = ref<Record<CoordinateAxis, string>>({ latitude: '', longitude: '' })
const fieldErrors = ref<Partial<Record<CoordinateAxis, CoordinateFieldError>>>({})
const invalidSubmit = ref(false)
// An activated retry stays mounted through settlement to preserve keyboard focus.
const retryStarted = ref(false)
const inputs: Partial<Record<CoordinateAxis, HTMLInputElement | null>> = {}
const { selection, view, loading, retryable, consult, retry: retryConsultation } = useLocationConsultation()

const confirmed = computed(() => selection.value?.coordinate)
const response = computed(() => (
  view.value.kind === 'settled' && view.value.outcome.kind === 'evaluated' ? view.value.outcome.response : undefined
))
const evaluation = computed(() => response.value?.evaluation)
const run = computed(() => (evaluation.value !== undefined && 'forecast' in evaluation.value ? evaluation.value.forecast : undefined))
const rows = computed(() => (evaluation.value?.status === 'ready' ? evaluation.value.candidates.map(candidateRow) : []))

const statusMessage = computed(() => {
  if (invalidSubmit.value) {
    return text.value.status.invalidFields
  }
  switch (view.value.kind) {
    case 'idle':
      return ''
    case 'loading':
      return text.value.status.loading
    default:
      return outcomeMessage(view.value.outcome)
  }
})

function outcomeMessage(outcome: SettledOutcome): string {
  switch (outcome.kind) {
    case 'evaluated':
      return evaluationMessage(outcome.response.evaluation)
    case 'refused':
      return text.value.status[outcome.code]
    default:
      return text.value.status[outcome.cause]
  }
}

function evaluationMessage(outcome: LocationEvaluationOutcome): string {
  switch (outcome.status) {
    case 'ready': {
      const count = outcome.candidates.length
      if (!outcome.candidates.some((window) => window.category === 'favorable')) {
        return text.value.status.noFavorable
      }
      return count === 1 ? text.value.status.loadedOne : fill(text.value.status.loaded, { count: String(count) })
    }
    case 'no_forecast':
      return outcome.reason === 'no_usable_run' ? text.value.status.noUsableRun : text.value.status.noHorizon
    case 'insufficient_horizon':
      return fill(text.value.status.insufficientHorizon, { hours: String(durationHours.value) })
    case 'temporary_failure':
      return text.value.status.temporaryFailure
    default:
      return outcome satisfies never
  }
}

// A function replacement keeps response text literal, whatever `$` patterns it holds.
function fill(template: string, values: Record<string, string>): string {
  return template.replace(/\{(\w+)\}/g, (placeholder, key: string) => values[key] ?? placeholder)
}

const LOCAL_CLOCK = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Europe/Madrid',
  hourCycle: 'h23',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  timeZoneName: 'longOffset',
})

/**
 * Reads a UTC instant as Europe/Madrid wall time. The offset always shows,
 * because around the autumn change one wall time names two instants. The
 * weekday comes from interface resources and the date is numeric, so a
 * browser without Galician ICU data never falls back to another language.
 */
function localTime(instant: string) {
  const parts = Object.fromEntries(LOCAL_CLOCK.formatToParts(Date.parse(instant)).map((part) => [part.type, part.value]))
  const weekday = weekdays.value[new Date(Date.UTC(Number(parts.year), Number(parts.month) - 1, Number(parts.day))).getUTCDay()]
  const date = `${parts.day}/${parts.month}/${parts.year}`
  const clock = `${parts.hour}:${parts.minute} (${parts.timeZoneName!.replace('GMT', 'UTC')})`
  return { date, clock, dated: `${weekday}, ${date}, ${clock}` }
}

function candidateRow(window: CandidateWindow) {
  const start = localTime(window.start)
  const end = localTime(window.end)
  const indicator = window.limitingCondition?.indicator
  const limit = indicator === undefined ? '' : ` ${evaluationText.value.limitingCondition}: ${evaluationText.value.conditions[indicator]}.`
  return {
    window,
    start: start.dated,
    end: end.date === start.date ? end.clock : end.dated,
    summary: `: ${evaluationText.value.categories[window.category]}.${limit}`,
  }
}

const confirmedText = computed(() => (confirmed.value === undefined
  ? ''
  : fill(text.value.confirmedPoint, { latitude: String(confirmed.value.latitude), longitude: String(confirmed.value.longitude) })))
const consultedText = computed(() => (response.value === undefined ? '' : fill(text.value.consultedAt, { time: localTime(response.value.consultedAt).dated })))
const runText = computed(() => (run.value === undefined
  ? ''
  : fill(text.value.run, {
      model: run.value.model,
      grid: run.value.grid,
      reference: localTime(run.value.referenceTime).dated,
      hours: String(Math.floor(run.value.runAgeSeconds / 3600)),
    })))

function describedBy(axis: CoordinateAxis): string {
  const hint = `location-${axis}-hint`
  return fieldErrors.value[axis] === undefined ? hint : `${hint} location-${axis}-error`
}

function submit() {
  const parsed = parseCoordinate(drafts.value.latitude, drafts.value.longitude)
  if (!parsed.ok) {
    fieldErrors.value = parsed.errors
    invalidSubmit.value = true
    inputs[AXES.find((axis) => parsed.errors[axis] !== undefined)!]?.focus()
    return
  }
  fieldErrors.value = {}
  invalidSubmit.value = false
  retryStarted.value = false
  consult({ coordinate: parsed.coordinate, durationHours: durationHours.value })
}

function changeDuration(event: Event) {
  const chosen = DURATIONS.find((offered) => String(offered) === (event.target as HTMLSelectElement).value)
  if (chosen === undefined || chosen === durationHours.value) {
    return
  }
  durationHours.value = chosen
  const coordinate = selection.value?.coordinate
  if (coordinate === undefined) {
    return
  }
  invalidSubmit.value = false
  retryStarted.value = false
  consult({ coordinate, durationHours: chosen })
}

function retry() {
  if (!retryConsultation()) {
    return
  }
  invalidSubmit.value = false
  retryStarted.value = true
}
</script>

<template>
  <section aria-labelledby="consultation-heading">
    <h2 id="consultation-heading">
      {{ text.heading }}
    </h2>
    <form
      novalidate
      @submit.prevent="submit"
    >
      <div
        v-for="axis in AXES"
        :key="axis"
      >
        <label :for="`location-${axis}`">{{ text[axis].label }}</label>
        <input
          :id="`location-${axis}`"
          :ref="(element) => { inputs[axis] = element as HTMLInputElement | null }"
          v-model="drafts[axis]"
          type="text"
          inputmode="decimal"
          autocomplete="off"
          spellcheck="false"
          :aria-invalid="fieldErrors[axis] === undefined ? undefined : 'true'"
          :aria-describedby="describedBy(axis)"
        >
        <p :id="`location-${axis}-hint`">
          {{ text[axis].hint }}
        </p>
        <p
          v-if="fieldErrors[axis] !== undefined"
          :id="`location-${axis}-error`"
        >
          {{ text.fieldErrors[axis][fieldErrors[axis]!] }}
        </p>
      </div>
      <label for="location-duration">{{ text.duration.label }}</label>
      <select
        id="location-duration"
        :value="durationHours"
        @change="changeDuration"
      >
        <option
          v-for="offered in DURATIONS"
          :key="offered"
          :value="offered"
        >
          {{ fill(text.duration.option, { hours: String(offered) }) }}
        </option>
      </select>
      <button type="submit">
        {{ text.confirm }}
      </button>
    </form>
    <p
      v-if="confirmed !== undefined"
      data-confirmed-point
    >
      {{ confirmedText }}
    </p>
    <p role="status">
      {{ statusMessage }}
    </p>
    <button
      v-if="retryable || retryStarted"
      type="button"
      data-retry
      :aria-disabled="loading || !retryable ? 'true' : undefined"
      @click="retry"
    >
      {{ text.retry }}
    </button>
    <div
      v-if="response !== undefined"
      data-consultation-context
    >
      <p>{{ consultedText }}</p>
      <p v-if="run !== undefined">
        {{ runText }}
      </p>
      <p v-if="run !== undefined && run.warnings.length > 0">
        {{ text.staleRun }}
      </p>
    </div>
    <section
      v-if="rows.length > 0"
      aria-labelledby="candidates-heading"
    >
      <h3 id="candidates-heading">
        {{ fill(text.candidates, { hours: String(durationHours) }) }}
      </h3>
      <ol>
        <li
          v-for="row in rows"
          :key="row.window.start"
        >
          <time :datetime="row.window.start">{{ row.start }}</time> – <time :datetime="row.window.end">{{ row.end }}</time>{{ row.summary }}
        </li>
      </ol>
    </section>
  </section>
</template>
