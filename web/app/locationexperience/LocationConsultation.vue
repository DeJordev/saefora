<script setup lang="ts">
/**
 * Coordinate consultation of a location: two WGS 84 fields, a 2/4/6-hour
 * duration, an explicit confirmation and a candidate summary of the confirmed
 * point. Nothing is requested while typing, for invalid fields or for a
 * duration chosen before the first confirmation. On mount, an opened link
 * (useLocationLink) fills the fields and duration and consults a recognized
 * point as if confirmed, with its corrections in their own status line.
 *
 * Request ownership belongs to useLocationConsultation. A valid confirmation,
 * even during loading, replaces the confirmed point, clears the previous
 * weather, supersedes the earlier consultation and the opened link; an invalid
 * one changes nothing but the field errors. A changed duration consults the
 * confirmed point again, whatever the fields hold. Retry stays mounted and
 * focusable while it loads. Only an invalid confirmation moves focus.
 *
 * LocationCandidateDays.vue stays mounted, presenting one local day at a time,
 * keeping the same point's day and resolving a linked day. Provenance and
 * policy follow in LocationProvenance.vue and LocationMethodology.vue. Every
 * word follows the locale (Galician when omitted); it evaluates nothing.
 */
import { computed, ref } from 'vue'

import type { LocationDurationHours, LocationEvaluationOutcome } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { localDateLabel, localInstant } from '../hikingevaluation/candidate-time'
import { parseCoordinate, type CoordinateAxis, type CoordinateFieldError } from './coordinate-input'
import LocationCandidateDays, { type CandidateAvailability } from './LocationCandidateDays.vue'
import LocationMethodology from './LocationMethodology.vue'
import LocationProvenance from './LocationProvenance.vue'
import { locationMessages } from './messages'
import type { LocationLinkRecognition } from './navigation-query'
import { useLocationConsultation, type SettledOutcome } from './useLocationConsultation'
import { useLocationLink } from './useLocationLink'

const props = withDefaults(defineProps<{ locale?: Locale }>(), { locale: 'gl' })
const AXES: readonly CoordinateAxis[] = ['latitude', 'longitude']
const text = computed(() => locationMessages[props.locale].consultation)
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
const point = computed(() => (evaluation.value !== undefined && 'point' in evaluation.value ? evaluation.value.point : undefined))
const policyVersion = computed(() => (
  evaluation.value !== undefined && 'policyVersion' in evaluation.value ? evaluation.value.policyVersion : undefined
))
const candidates = computed(() => (evaluation.value?.status === 'ready' ? evaluation.value.candidates : []))
// Every evaluated outcome but a temporary failure establishes which days exist.
const availability = computed<CandidateAvailability>(() => (
  evaluation.value === undefined || evaluation.value.status === 'temporary_failure' ? 'unresolved' : 'accepted'
))

const { notices, linkedDate, resolveLinkedDay, supersede } = useLocationLink(openLink)
const linkMessage = computed(() => notices.value.map((notice) => text.value.link[notice]).join(' '))

function openLink({ coordinate, durationHours: linkedHours }: LocationLinkRecognition) {
  durationHours.value = linkedHours
  if (coordinate === undefined) {
    return
  }
  drafts.value = { latitude: String(coordinate.latitude), longitude: String(coordinate.longitude) }
  consult({ coordinate, durationHours: linkedHours })
}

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

function localTime(instant: string): string {
  const local = localInstant(instant)
  return `${localDateLabel(instant, props.locale)}, ${local.time} (UTC${local.utcOffset})`
}

const confirmedText = computed(() => (confirmed.value === undefined
  ? ''
  : fill(text.value.confirmedPoint, { latitude: String(confirmed.value.latitude), longitude: String(confirmed.value.longitude) })))
const consultedText = computed(() => (response.value === undefined ? '' : fill(text.value.consultedAt, { time: localTime(response.value.consultedAt) })))
const runText = computed(() => (run.value === undefined
  ? ''
  : fill(text.value.run, {
      model: run.value.model,
      grid: run.value.grid,
      reference: localTime(run.value.referenceTime),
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
  supersede()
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
    <p
      role="status"
      data-link-status
    >
      {{ linkMessage }}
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
      <LocationProvenance
        v-if="point !== undefined"
        :locale="locale"
        :selected="response.selected"
        :point="point"
      />
      <LocationMethodology
        v-if="policyVersion !== undefined"
        :locale="locale"
        :policy-version="policyVersion"
      />
    </div>
    <LocationCandidateDays
      :locale="locale"
      :point="confirmed"
      :candidates="candidates"
      :duration-hours="durationHours"
      :availability="availability"
      :linked-date="linkedDate"
      @linked="resolveLinkedDay"
    />
  </section>
</template>
