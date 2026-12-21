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
 * through the named point's restore, withdrawing any name, and consults nothing. The status sentence
 * belongs to consultation-status.
 */
import { computed, ref } from 'vue'
import { RefreshCw } from 'lucide-vue-next'

import type { LocationDurationHours } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import ObservationContext from '../observationhistory/ObservationContext.vue'
import type { DayReport } from './LocationCandidateDays.vue'
import LocationConfirmedPoint from './LocationConfirmedPoint.vue'
import LocationConsultationResult from './LocationConsultationResult.vue'
import LocationCoordinateForm from './LocationCoordinateForm.vue'
import LocationMap from './LocationMap.vue'
import LocationNameSelection from './LocationNameSelection.vue'
import LocationSearch from './LocationSearch.vue'
import LocationShare from './LocationShare.vue'
import { consultationStatus } from './consultation-status'
import type { CoordinateAxis } from './coordinate-input'
import { mapMessages } from './map-messages'
import { locationMessages } from './messages'
import type { LocationLinkRecognition } from './navigation-query'
import { useLocationCoordinateEntry } from './useLocationCoordinateEntry'
import { useLocationConsultation } from './useLocationConsultation'
import { useLocationLink } from './useLocationLink'
import { useLocationNamedPoint } from './useLocationNamedPoint'

const props = withDefaults(defineProps<{ locale?: Locale, styleUrl?: string }>(), { locale: 'gl', styleUrl: undefined })
const text = computed(() => locationMessages[props.locale].consultation)
const mapVisible = ref(true)
const mapText = computed(() => mapMessages[props.locale])
const DURATIONS: readonly LocationDurationHours[] = [2, 4, 6]

const durationHours = ref<LocationDurationHours>(2)
const entry = useLocationCoordinateEntry()
const { drafts, fieldErrors, invalidSubmit, bindInput, describedBy, dismissInvalidSubmit } = entry
const named = useLocationNamedPoint(entry, () => props.locale)
const displayedDate = ref<string>()
// Snapshotted at confirmation: later edits withdraw the review, not what was consulted.
const confirmedName = ref<string>()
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
  confirmedName.value = undefined
  forgetActivations()
  openedEntry.value += 1
  named.restore(coordinate)
  if (coordinate === undefined) {
    reset()
    return
  }
  consult({ coordinate, durationHours: linkedHours })
}

const statusMessage = computed(() => consultationStatus(text.value.status, {
  view: view.value,
  hasAccepted: accepted.value !== undefined,
  invalidSubmit: invalidSubmit.value,
  durationHours: durationHours.value,
}))

const passiveStatus = computed(() => {
  const evaluation = settledResponse.value?.evaluation
  return !invalidSubmit.value && evaluation?.status === 'ready' && evaluation.candidates.some((window) => window.category === 'favorable')
})

function submit() {
  const coordinate = named.submit()
  if (coordinate === undefined) {
    return
  }
  confirmedName.value = named.preparedName()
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

function updateDraft(axis: CoordinateAxis, value: string): void {
  drafts.value[axis] = value
  named.withdraw()
}
</script>

<template>
  <section
    aria-labelledby="consultation-heading"
    class="flex flex-col gap-6"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2
        id="consultation-heading"
        class="m-0 font-heading text-2xl font-bold tracking-tight text-ink"
      >
        {{ text.heading }}
      </h2>
      <button
        type="button"
        aria-controls="location-map"
        :aria-expanded="mapVisible"
        class="min-h-11 cursor-pointer rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-ink hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
        @click="mapVisible = !mapVisible"
      >
        {{ mapVisible ? mapText.hide : mapText.show }}
      </button>
    </div>
    <div class="grid grid-cols-1 gap-6 print:hidden lg:grid-cols-12">
      <div
        class="flex min-w-0 flex-col gap-5 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
        :class="mapVisible ? 'lg:col-span-5' : 'lg:col-span-12'"
      >
        <LocationSearch
          :locale="locale"
          :entry="openedEntry"
          v-on="named.searchEvents"
        />
        <LocationNameSelection
          :locale="locale"
          v-bind="named.review.value"
        />
        <LocationCoordinateForm
          :locale="locale"
          :drafts="drafts"
          :field-errors="fieldErrors"
          :duration-hours="durationHours"
          :durations="DURATIONS"
          :bind-input="bindInput"
          :described-by="describedBy"
          @submit="submit"
          @update-draft="updateDraft"
          @change-duration="changeDuration"
        />
      </div>
      <div
        v-show="mapVisible"
        id="location-map"
        class="min-w-0 lg:col-span-7"
      >
        <LocationMap
          :locale="locale"
          :point="confirmed"
          :draft="entry.draftCoordinate.value"
          :style-url="styleUrl"
          @prepare="named.restore"
        />
      </div>
    </div>
    <LocationConfirmedPoint
      v-if="confirmed !== undefined"
      :locale="locale"
      :coordinate="confirmed"
      :name="confirmedName"
    />
    <p
      role="status"
      data-consultation-status
      :class="passiveStatus || !statusMessage ? 'visually-hidden' : 'm-0 text-sm text-ink-muted'"
    >
      {{ statusMessage }}
    </p>
    <p
      role="status"
      data-link-status
      :class="linkMessage ? 'm-0 text-sm text-ink-muted' : 'visually-hidden'"
    >
      {{ linkMessage }}
    </p>
    <div
      v-if="retryable || retryStarted || refreshable || refreshStarted"
      class="flex flex-wrap items-center gap-3"
    >
      <button
        v-if="retryable || retryStarted"
        type="button"
        data-retry
        :aria-disabled="loading || !retryable ? 'true' : undefined"
        class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
        @click="retry"
      >
        {{ text.retry }}
      </button>
      <button
        v-if="refreshable || refreshStarted"
        type="button"
        data-refresh
        :aria-disabled="loading || !refreshable ? 'true' : undefined"
        class="inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-ink transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
        @click="refresh"
      >
        <RefreshCw
          class="size-4 shrink-0"
          :stroke-width="1.75"
          aria-hidden="true"
        />{{ text.refresh }}
      </button>
    </div>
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
  </section>
</template>
