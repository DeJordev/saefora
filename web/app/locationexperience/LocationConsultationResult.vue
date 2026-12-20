<script setup lang="ts">
/**
 * Presents the accepted evaluation of the confirmed point: consultation time,
 * forecast run, provenance, methodology and candidate days. It owns no request,
 * address or sharing state; the default slot renders between the result context
 * and the candidate days. Candidate days stay mounted across requests so day
 * reconciliation can compare points, and a new `entry` remounts them so no
 * remembered day or open disclosure survives an opened entry.
 */
import { computed } from 'vue'

import type { Coordinate, LocationEvaluationResponse } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { localDateLabel, localInstant } from '../hikingevaluation/candidate-time'
import UiDisclosure from '../ui/UiDisclosure.vue'
import { fill } from './consultation-status'
import LocationCandidateDays, { type CandidateAvailability, type DayReport, type LinkedDayResolution } from './LocationCandidateDays.vue'
import LocationMethodology from './LocationMethodology.vue'
import LocationProvenance from './LocationProvenance.vue'
import { locationMessages } from './messages'

const props = defineProps<{
  locale: Locale
  /** Identity of the opened entry; changing it resets day presentation. */
  entry: number
  /** The confirmed point the candidates belong to. */
  point: Coordinate | undefined
  /**
   * The owner's accepted evaluation of the confirmed selection or, while none
   * is accepted, its temporary-failure evaluation, which establishes no days.
   */
  response: LocationEvaluationResponse | undefined
  /** Whether `response` is a previous result kept while a refresh or retry is pending or has failed. */
  retained: boolean
  durationHours: number
  /** Local start day, YYYY-MM-DD, requested by an opened link for the current point. */
  linkedDate: string | undefined
}>()

defineEmits<{
  day: [report: DayReport]
  linked: [resolution: LinkedDayResolution]
}>()

const text = computed(() => locationMessages[props.locale].consultation)
const evaluation = computed(() => props.response?.evaluation)
const run = computed(() => (evaluation.value !== undefined && 'forecast' in evaluation.value ? evaluation.value.forecast : undefined))
const forecastPoint = computed(() => (evaluation.value !== undefined && 'point' in evaluation.value ? evaluation.value.point : undefined))
const policyVersion = computed(() => (
  evaluation.value !== undefined && 'policyVersion' in evaluation.value ? evaluation.value.policyVersion : undefined
))
const candidates = computed(() => (evaluation.value?.status === 'ready' ? evaluation.value.candidates : []))
// Every evaluated outcome but a temporary failure establishes which days exist.
const availability = computed<CandidateAvailability>(() => (
  evaluation.value === undefined || evaluation.value.status === 'temporary_failure' ? 'unresolved' : 'accepted'
))

function localTime(instant: string): string {
  const local = localInstant(instant)
  return `${localDateLabel(instant, props.locale)}, ${local.time} (UTC${local.utcOffset})`
}

const consultedText = computed(() => (props.response === undefined ? '' : fill(text.value.consultedAt, { time: localTime(props.response.consultedAt) })))
const runText = computed(() => (run.value === undefined
  ? ''
  : fill(text.value.run, {
      model: run.value.model,
      grid: run.value.grid,
      reference: localTime(run.value.referenceTime),
      hours: String(Math.floor(run.value.runAgeSeconds / 3600)),
    })))
</script>

<template>
  <div
    v-if="response !== undefined"
    data-consultation-context
    class="flex flex-col gap-4 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
  >
    <p
      v-if="retained"
      data-previous-result
      class="m-0 max-w-none rounded-xl border border-eval-mixed-border bg-eval-mixed-bg px-3.5 py-2.5 text-sm font-medium text-eval-mixed-fg"
    >
      {{ text.previousResult }}
    </p>
    <p class="m-0 text-sm font-medium text-ink tabular-nums">
      {{ consultedText }}
    </p>
    <p
      v-if="run !== undefined && run.warnings.length > 0"
      class="m-0 max-w-none rounded-xl border border-eval-mixed-border bg-eval-mixed-bg px-3.5 py-2.5 text-sm font-medium text-eval-mixed-fg"
    >
      {{ text.staleRun }}
    </p>
    <UiDisclosure
      v-if="run || forecastPoint"
      :summary="text.forecastDetails"
    >
      <p
        v-if="run !== undefined"
        class="m-0 text-sm text-ink-muted tabular-nums"
      >
        {{ runText }}
      </p>
      <LocationProvenance
        v-if="forecastPoint !== undefined"
        :locale="locale"
        :selected="response.selected"
        :point="forecastPoint"
      />
    </UiDisclosure>
    <LocationMethodology
      v-if="policyVersion !== undefined"
      :locale="locale"
      :policy-version="policyVersion"
    />
  </div>
  <slot />
  <LocationCandidateDays
    :key="entry"
    :locale="locale"
    :point="point"
    :candidates="candidates"
    :duration-hours="durationHours"
    :availability="availability"
    :linked-date="linkedDate"
    @linked="$emit('linked', $event)"
    @day="$emit('day', $event)"
  />
</template>
