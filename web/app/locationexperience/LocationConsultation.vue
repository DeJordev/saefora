<script setup lang="ts">
/**
 * First coordinate consultation of a location: two WGS 84 fields, an explicit
 * confirmation and a 2-hour candidate summary of the confirmed point. Nothing
 * is requested on mount, while typing or for invalid fields; the confirmed
 * point stays visible apart from later edits, and retry consults it again.
 *
 * It owns at most one consultation. While one is loading, confirmation and
 * retry stay mounted and focusable but do nothing, so consultations never
 * overlap. A confirmation clears the previous weather before loading.
 * Unmounting aborts the consultation and discards its outcome. Settlement only
 * updates the status line and the summary, so it never moves focus.
 *
 * The summary presents the server's outcome as supplied: every candidate in
 * start order, in Europe/Madrid time with its UTC offset, a textual category
 * and the principal limiting condition only when the server supplies one.
 * Category, condition and weekday words come from the shared interface
 * resources; this component evaluates nothing.
 */
import { computed, onBeforeUnmount, ref } from 'vue'

import type { CandidateWindow, Coordinate, LocationEvaluationOutcome } from '../../generated/types.gen'
import { messages } from '../i18n/messages'
import { parseCoordinate, type CoordinateAxis, type CoordinateFieldError } from './coordinate-input'
import { requestLocationEvaluation, type LocationRequestOutcome } from './location-request'
import { locationMessages } from './messages'

// What started a consultation; only a retry keeps the retry control while loading.
type Trigger = 'confirmation' | 'retry'
type Settled = Exclude<LocationRequestOutcome, { kind: 'aborted' }>
type View =
  | { kind: 'idle' }
  | { kind: 'loading', trigger: Trigger }
  | { kind: 'settled', outcome: Settled }

const AXES: readonly CoordinateAxis[] = ['latitude', 'longitude']
const text = locationMessages.gl.consultation
const evaluationText = messages.gl.evaluation
const weekdays = messages.gl.calendar.weekdays

const drafts = ref<Record<CoordinateAxis, string>>({ latitude: '', longitude: '' })
const fieldErrors = ref<Partial<Record<CoordinateAxis, CoordinateFieldError>>>({})
const invalidSubmit = ref(false)
const confirmed = ref<Coordinate>()
// An activated retry stays mounted through settlement to preserve keyboard focus.
const retryStarted = ref(false)
const view = ref<View>({ kind: 'idle' })
const inputs: Partial<Record<CoordinateAxis, HTMLInputElement | null>> = {}
// The latest consultation; aborting it once settled is a no-op.
let current: AbortController | undefined

const loading = computed(() => view.value.kind === 'loading')
const response = computed(() => (
  view.value.kind === 'settled' && view.value.outcome.kind === 'evaluated' ? view.value.outcome.response : undefined
))
const evaluation = computed(() => response.value?.evaluation)
const run = computed(() => (evaluation.value !== undefined && 'forecast' in evaluation.value ? evaluation.value.forecast : undefined))
const rows = computed(() => (evaluation.value?.status === 'ready' ? evaluation.value.candidates.map(candidateRow) : []))

const retryable = computed(() => {
  if (view.value.kind === 'loading') {
    return view.value.trigger === 'retry'
  }
  if (view.value.kind === 'idle') {
    return false
  }
  const outcome = view.value.outcome
  switch (outcome.kind) {
    case 'evaluated':
      return outcome.response.evaluation.status === 'temporary_failure'
    case 'refused':
      return outcome.code === 'eligibility_unavailable' || outcome.code === 'busy'
    default:
      return true
  }
})

const statusMessage = computed(() => {
  if (invalidSubmit.value) {
    return text.status.invalidFields
  }
  switch (view.value.kind) {
    case 'idle':
      return ''
    case 'loading':
      return text.status.loading
    default:
      return outcomeMessage(view.value.outcome)
  }
})

function outcomeMessage(outcome: Settled): string {
  switch (outcome.kind) {
    case 'evaluated':
      return evaluationMessage(outcome.response.evaluation)
    case 'refused':
      return text.status[outcome.code]
    default:
      return text.status[outcome.cause]
  }
}

function evaluationMessage(outcome: LocationEvaluationOutcome): string {
  switch (outcome.status) {
    case 'ready': {
      const count = outcome.candidates.length
      if (!outcome.candidates.some((window) => window.category === 'favorable')) {
        return text.status.noFavorable
      }
      return count === 1 ? text.status.loadedOne : fill(text.status.loaded, { count: String(count) })
    }
    case 'no_forecast':
      return outcome.reason === 'no_usable_run' ? text.status.noUsableRun : text.status.noHorizon
    case 'insufficient_horizon':
      return text.status.insufficientHorizon
    case 'temporary_failure':
      return text.status.temporaryFailure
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
  const weekday = weekdays[new Date(Date.UTC(Number(parts.year), Number(parts.month) - 1, Number(parts.day))).getUTCDay()]
  const date = `${parts.day}/${parts.month}/${parts.year}`
  const clock = `${parts.hour}:${parts.minute} (${parts.timeZoneName!.replace('GMT', 'UTC')})`
  return { date, clock, dated: `${weekday}, ${date}, ${clock}` }
}

function candidateRow(window: CandidateWindow) {
  const start = localTime(window.start)
  const end = localTime(window.end)
  const indicator = window.limitingCondition?.indicator
  const limit = indicator === undefined ? '' : ` ${evaluationText.limitingCondition}: ${evaluationText.conditions[indicator]}.`
  return {
    window,
    start: start.dated,
    end: end.date === start.date ? end.clock : end.dated,
    summary: `: ${evaluationText.categories[window.category]}.${limit}`,
  }
}

const confirmedText = computed(() => (confirmed.value === undefined
  ? ''
  : fill(text.confirmedPoint, { latitude: String(confirmed.value.latitude), longitude: String(confirmed.value.longitude) })))
const consultedText = computed(() => (response.value === undefined ? '' : fill(text.consultedAt, { time: localTime(response.value.consultedAt).dated })))
const runText = computed(() => (run.value === undefined
  ? ''
  : fill(text.run, {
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
  if (loading.value) {
    return
  }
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
  confirmed.value = parsed.coordinate
  void consult(parsed.coordinate, 'confirmation')
}

function retry() {
  if (loading.value || !retryable.value || confirmed.value === undefined) {
    return
  }
  invalidSubmit.value = false
  retryStarted.value = true
  void consult(confirmed.value, 'retry')
}

async function consult(point: Coordinate, trigger: Trigger) {
  current = new AbortController()
  view.value = { kind: 'loading', trigger }
  const outcome = await requestLocationEvaluation(point, current.signal)
  // Only unmounting aborts, and it leaves nothing to update.
  if (outcome.kind === 'aborted') {
    return
  }
  view.value = { kind: 'settled', outcome }
}

onBeforeUnmount(() => current?.abort())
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
      <p>{{ text.duration }}</p>
      <button
        type="submit"
        :aria-disabled="loading ? 'true' : undefined"
      >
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
        {{ text.candidates }}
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
