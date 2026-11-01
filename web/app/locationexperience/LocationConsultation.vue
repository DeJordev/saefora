<script setup lang="ts">
/**
 * Composes coordinate entry, duration, linked opening and the confirmed point's
 * candidate days, provenance, methodology and explicit sharing. Drafts, field
 * errors and invalid-submit focus belong to useLocationCoordinateEntry; requests
 * and stale-settlement authority solely to useLocationConsultation; opened
 * entries, repairs and address writes to useLocationLink. Opening an entry
 * replaces drafts, errors, the consultation and day presentation; one without
 * a point resets the consultation. Draft edits request and
 * write nothing. A valid confirmation supersedes the opened link, even for the
 * same point. Only an invalid confirmation moves focus. Sharing receives only
 * the confirmed selection and the day reported visible, never drafts or
 * remembered days.
 */
import { computed, ref } from 'vue'

import type { LocationDurationHours, LocationEvaluationOutcome } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { localDateLabel, localInstant } from '../hikingevaluation/candidate-time'
import LocationCandidateDays, { type CandidateAvailability, type DayReport } from './LocationCandidateDays.vue'
import LocationMethodology from './LocationMethodology.vue'
import LocationProvenance from './LocationProvenance.vue'
import LocationShare from './LocationShare.vue'
import { locationMessages } from './messages'
import { plainDecimal, type LocationLinkRecognition } from './navigation-query'
import { COORDINATE_AXES, useLocationCoordinateEntry } from './useLocationCoordinateEntry'
import { useLocationConsultation, type SettledOutcome } from './useLocationConsultation'
import { useLocationLink } from './useLocationLink'

const props = withDefaults(defineProps<{ locale?: Locale }>(), { locale: 'gl' })
const text = computed(() => locationMessages[props.locale].consultation)
const DURATIONS: readonly LocationDurationHours[] = [2, 4, 6]

const durationHours = ref<LocationDurationHours>(2)
const { drafts, fieldErrors, invalidSubmit, bindInput, describedBy, submit: submitDrafts, restore, dismissInvalidSubmit } = useLocationCoordinateEntry()
const displayedDate = ref<string>()
// Each opened entry gets fresh day presentation, so no remembered day or open disclosure survives it.
const openedEntry = ref(0)
// An activated retry stays mounted through settlement to preserve keyboard focus.
const retryStarted = ref(false)
const { selection, view, loading, retryable, consult, retry: retryConsultation, reset } = useLocationConsultation()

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

const { notices, linkedDate, resolveLinkedDay, pushConfirmation, replaceDuration, reportDay } = useLocationLink(openLink)
const linkMessage = computed(() => notices.value.map((notice) => text.value.link[notice]).join(' '))

function openLink({ coordinate, durationHours: linkedHours }: LocationLinkRecognition) {
  durationHours.value = linkedHours
  displayedDate.value = undefined
  retryStarted.value = false
  openedEntry.value += 1
  restore(coordinate)
  if (coordinate === undefined) {
    reset()
    return
  }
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
  : fill(text.value.confirmedPoint, { latitude: plainDecimal(confirmed.value.latitude), longitude: plainDecimal(confirmed.value.longitude) })))
const consultedText = computed(() => (response.value === undefined ? '' : fill(text.value.consultedAt, { time: localTime(response.value.consultedAt) })))
const runText = computed(() => (run.value === undefined
  ? ''
  : fill(text.value.run, {
      model: run.value.model,
      grid: run.value.grid,
      reference: localTime(run.value.referenceTime),
      hours: String(Math.floor(run.value.runAgeSeconds / 3600)),
    })))

function submit() {
  const coordinate = submitDrafts()
  if (coordinate === undefined) {
    return
  }
  retryStarted.value = false
  pushConfirmation({ coordinate, durationHours: durationHours.value })
  consult({ coordinate, durationHours: durationHours.value })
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
  dismissInvalidSubmit()
  retryStarted.value = false
  replaceDuration({ coordinate, durationHours: chosen })
  consult({ coordinate, durationHours: chosen })
}

function showDay(report: DayReport) {
  displayedDate.value = 'date' in report ? report.date : undefined
  reportDay(report, selection.value)
}

function retry() {
  if (!retryConsultation()) {
    return
  }
  dismissInvalidSubmit()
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
        v-for="axis in COORDINATE_AXES"
        :key="axis"
      >
        <label :for="`location-${axis}`">{{ text[axis].label }}</label>
        <input
          :id="`location-${axis}`"
          :ref="bindInput(axis)"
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
    <LocationShare
      :locale="locale"
      :selection="selection"
      :date="displayedDate"
    />
    <LocationCandidateDays
      :key="openedEntry"
      :locale="locale"
      :point="confirmed"
      :candidates="candidates"
      :duration-hours="durationHours"
      :availability="availability"
      :linked-date="linkedDate"
      @linked="resolveLinkedDay"
      @day="showDay"
    />
  </section>
</template>
