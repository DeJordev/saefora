<script setup lang="ts">
/**
 * Composes coordinate entry, a chosen name's prepared point, duration, linked opening, the
 * confirmed point's accepted result, its explicit update and sharing. While an update or retry is
 * pending or has failed temporarily, the accepted result is presented as previous; updating writes
 * no address. Drafts, field errors and invalid-submit focus belong to useLocationCoordinateEntry;
 * name resolution and the drafts it prepares to useLocationNamedPoint; requests and
 * stale-settlement authority to useLocationConsultation; opened entries, repairs and address writes
 * to useLocationLink; result presentation to LocationConsultationResult. An opened entry replaces
 * drafts, errors, the consultation and day presentation; one without a point resets the
 * consultation. Drafts and names request and write nothing: only a valid confirmation consults,
 * superseding the opened link even for the same point, and only an invalid one moves focus. Sharing
 * receives only the confirmed selection and visible day, never drafts, names or remembered days.
 * The map shows the confirmed point and the valid draft; a point prepared on it replaces the drafts
 * through the named point's restore, withdrawing any name, and consults nothing.
 */
import { computed, ref } from 'vue'

import type { LocationDurationHours, LocationEvaluationOutcome } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import ObservationContext from '../observationhistory/ObservationContext.vue'
import type { DayReport } from './LocationCandidateDays.vue'
import LocationConsultationResult from './LocationConsultationResult.vue'
import LocationMap from './LocationMap.vue'
import LocationNameSelection from './LocationNameSelection.vue'
import LocationSearch from './LocationSearch.vue'
import LocationShare from './LocationShare.vue'
import { locationMessages } from './messages'
import { plainDecimal, type LocationLinkRecognition } from './navigation-query'
import { COORDINATE_AXES, useLocationCoordinateEntry } from './useLocationCoordinateEntry'
import { useLocationConsultation, type SettledOutcome } from './useLocationConsultation'
import { useLocationLink } from './useLocationLink'
import { useLocationNamedPoint } from './useLocationNamedPoint'

const props = withDefaults(defineProps<{ locale?: Locale, styleUrl?: string }>(), { locale: 'gl', styleUrl: undefined })
const text = computed(() => locationMessages[props.locale].consultation)
const DURATIONS: readonly LocationDurationHours[] = [2, 4, 6]

const durationHours = ref<LocationDurationHours>(2)
const entry = useLocationCoordinateEntry()
const { drafts, fieldErrors, invalidSubmit, bindInput, describedBy, dismissInvalidSubmit } = entry
const named = useLocationNamedPoint(entry, () => props.locale)
const displayedDate = ref<string>()
// Each opened entry gets fresh day presentation, so no remembered day or open disclosure survives it.
const openedEntry = ref(0)
// An activated retry or update stays mounted through settlement to preserve keyboard focus.
const retryStarted = ref(false)
const refreshStarted = ref(false)
const {
  selection, view, accepted, loading, retryable, refreshable, consult, retry: retryConsultation, refresh: refreshConsultation, reset,
} = useLocationConsultation()

const confirmed = computed(() => selection.value?.coordinate)
const settledResponse = computed(() => (
  view.value.kind === 'settled' && view.value.outcome.kind === 'evaluated' ? view.value.outcome.response : undefined
))
// Without an accepted result, a temporary evaluation still presents its consultation time.
const response = computed(() => accepted.value ?? settledResponse.value)
// The accepted result is previous while a refresh or retry is pending or has failed temporarily.
const retained = computed(() => accepted.value !== undefined && accepted.value !== settledResponse.value)

const { notices, linkedDate, resolveLinkedDay, pushConfirmation, replaceDuration, reportDay } = useLocationLink(openLink)
const linkMessage = computed(() => notices.value.map((notice) => text.value.link[notice]).join(' '))

function openLink({ coordinate, durationHours: linkedHours }: LocationLinkRecognition) {
  durationHours.value = linkedHours
  displayedDate.value = undefined
  forgetActivations()
  openedEntry.value += 1
  named.restore(coordinate)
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
      return accepted.value === undefined ? text.value.status.loading : text.value.status.updating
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

const confirmedText = computed(() => (confirmed.value === undefined
  ? ''
  : fill(text.value.confirmedPoint, { latitude: plainDecimal(confirmed.value.latitude), longitude: plainDecimal(confirmed.value.longitude) })))

function submit() {
  const coordinate = named.submit()
  if (coordinate === undefined) {
    return
  }
  forgetActivations()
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
  forgetActivations()
  replaceDuration({ coordinate, durationHours: chosen })
  consult({ coordinate, durationHours: chosen })
}

function showDay(report: DayReport) {
  displayedDate.value = 'date' in report ? report.date : undefined
  reportDay(report, selection.value)
}

function forgetActivations() {
  retryStarted.value = false
  refreshStarted.value = false
}

function retry() {
  if (!retryConsultation()) {
    return
  }
  dismissInvalidSubmit()
  retryStarted.value = true
}

function refresh() {
  if (!refreshConsultation()) {
    return
  }
  dismissInvalidSubmit()
  refreshStarted.value = true
}
</script>

<template>
  <section aria-labelledby="consultation-heading">
    <h2 id="consultation-heading">
      {{ text.heading }}
    </h2>
    <LocationSearch
      :locale="locale"
      :entry="openedEntry"
      v-on="named.searchEvents"
    />
    <LocationNameSelection
      :locale="locale"
      v-bind="named.review.value"
    />
    <form
      novalidate
      data-coordinate-form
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
          @input="named.withdraw"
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
    <p
      role="status"
      data-consultation-status
    >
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
    <button
      v-if="refreshable || refreshStarted"
      type="button"
      data-refresh
      :aria-disabled="loading || !refreshable ? 'true' : undefined"
      @click="refresh"
    >
      {{ text.refresh }}
    </button>
    <LocationConsultationResult
      :locale="locale"
      :entry="openedEntry"
      :point="confirmed"
      :response="response"
      :retained="retained"
      :duration-hours="durationHours"
      :linked-date="linkedDate"
      @linked="resolveLinkedDay"
      @day="showDay"
    >
      <LocationShare
        :locale="locale"
        :selection="selection"
        :date="displayedDate"
      />
    </LocationConsultationResult>
    <ObservationContext
      v-if="confirmed"
      :locale="locale"
      :location="confirmed"
    />
    <LocationMap
      :locale="locale"
      :point="confirmed"
      :draft="entry.draftCoordinate.value"
      :style-url="styleUrl"
      @prepare="named.restore"
    />
  </section>
</template>
