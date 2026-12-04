<script setup lang="ts">
/**
 * Condition evidence of one candidate window behind an independent native
 * disclosure, initially closed. It presents the supplied evidence as is: the
 * four indicators in contract order with textual categories, worst known
 * category and observation, every absence with its cause, the principal
 * limit only when the server supplies one, and a separate informational snow
 * block that never changes a category. It never evaluates, ranks evidence,
 * rounds or converts values, or turns missing data into weather.
 *
 * Opening performs no request. The owner decides when a disclosure starts
 * over by remounting it; native details semantics expose its state.
 */
import { computed, h, type FunctionalComponent } from 'vue'
import { ChevronDown, Info } from 'lucide-vue-next'

import type {
  AbsenceCause, CandidateWindow, ConditionAbsence, ConditionObservation, PointOrder,
} from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { formatCalendarDay, numberLocales } from '../i18n/numeric-format'
import CategoryMark from './CategoryMark.vue'
import { localDateLabel, localInstant } from './candidate-time'

const props = defineProps<{
  locale: Locale
  candidate: CandidateWindow
  /** Local start and end of the candidate, naming the control among its siblings. */
  windowLabel: string
}>()

/** Inline text, or a date or instant rendered as a machine-readable time element. */
type Segment = { text: string } | { datetime: string, label: string }

const text = computed(() => messages[props.locale].evaluation)
const evidence = computed(() => text.value.evidence)
// Seventeen significant digits preserve a double without truncating small values.
const numbers = computed(() => new Intl.NumberFormat(numberLocales[props.locale], {
  maximumSignificantDigits: 17, useGrouping: 'min2',
}))
const principal = computed(() => props.candidate.limitingCondition)
const hasSnowInformation = computed(() => (
  props.candidate.snowReadings.length + props.candidate.snowAbsences.length + props.candidate.warnings.length > 0
))

const fill = (template: string, value: number) => template.replace('{value}', numbers.value.format(value))
const point = (order: PointOrder) => evidence.value.point.replace('{order}', String(order))
const causeText = (cause: AbsenceCause) => evidence.value.causes[cause]

function instant(value: string): Segment {
  const local = localInstant(value)
  return { datetime: value, label: `${localDateLabel(value, props.locale)}, ${local.time} (UTC${local.utcOffset})` }
}

function measurement(observation: Exclude<ConditionObservation, { indicator: 'daylight' }>): string {
  switch (observation.indicator) {
    case 'precipitation':
      return fill(evidence.value.precipitation, observation.value)
    case 'temperature':
      return fill(evidence.value.temperature, observation.value)
    case 'wind': {
      const speed = fill(evidence.value.wind, observation.value)
      const direction = observation.windDirectionDegrees
      return direction === undefined ? speed : `${speed}, ${fill(evidence.value.windDirection, direction)}`
    }
    default:
      return observation satisfies never
  }
}

function observationSegments(observation: ConditionObservation): Segment[] {
  if (observation.indicator === 'daylight') {
    const evaluated = [{ text: `${point(observation.pointOrder)}, ${evidence.value.evaluatedInstant} ` }, instant(observation.instant)]
    if (observation.sunrise === undefined || observation.sunset === undefined) {
      return [...evaluated, { text: `; ${evidence.value.nextUtcDateWithoutSolar}` }]
    }
    return [
      ...evaluated,
      { text: `; ${evidence.value.sunrise} ` }, instant(observation.sunrise),
      { text: `; ${evidence.value.sunset} ` }, instant(observation.sunset),
    ]
  }
  return [{ text: `${measurement(observation)}, ${point(observation.pointOrder)}, ` }, instant(observation.instant)]
}

function findingSegments(finding: { pointOrder: PointOrder, instant: string }, description: string): Segment[] {
  return [{ text: `${point(finding.pointOrder)}, ` }, instant(finding.instant), { text: `: ${description}` }]
}

// A daylight absence names a UTC solar date as supplied, never a local day or instant.
function absenceSegments(absence: ConditionAbsence): Segment[] {
  if (absence.indicator !== 'daylight') {
    return findingSegments(absence, causeText(absence.cause))
  }
  const date = { datetime: absence.solarDate, label: formatCalendarDay(absence.solarDate, props.locale) }
  return [{ text: `${point(absence.pointOrder)}, ${evidence.value.solarDate} ` }, date, { text: `: ${causeText(absence.cause)}` }]
}

const Segments: FunctionalComponent<{ segments: Segment[] }> = ({ segments }) => segments.map((segment) => (
  'datetime' in segment ? h('time', { datetime: segment.datetime }, segment.label) : segment.text
))
</script>

<template>
  <details class="candidate-conditions group rounded-xl border border-border bg-surface">
    <summary
      :aria-label="evidence.showFor.replace('{window}', windowLabel)"
      class="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 px-4 py-2.5 text-sm font-semibold text-secondary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus [&::-webkit-details-marker]:hidden"
    >
      <span>{{ evidence.show }}</span>
      <ChevronDown
        class="size-4 shrink-0 transition-transform duration-150 group-open:rotate-180"
        :stroke-width="1.75"
        aria-hidden="true"
      />
    </summary>
    <div class="space-y-4 border-t border-border p-4 text-sm text-ink">
      <p
        v-if="principal"
        data-principal
        class="m-0 rounded-xl border border-border bg-surface-subtle px-3.5 py-2.5 text-sm font-medium text-ink"
      >
        {{ text.limitingCondition }}: {{ text.conditions[principal.indicator] }}, <Segments :segments="observationSegments(principal)" />
      </p>
      <ul
        :aria-label="evidence.indicatorList"
        class="m-0 grid list-none gap-3 p-0 sm:grid-cols-2"
      >
        <li
          v-for="item in candidate.indicators"
          :key="item.indicator"
          :data-indicator="item.indicator"
          class="space-y-1.5 rounded-xl border border-border bg-surface-subtle p-3.5"
        >
          <p class="m-0 flex flex-wrap items-center justify-between gap-2 font-semibold text-ink">
            <span>{{ evidence.indicators[item.indicator] }}:{{ ' ' }}</span><CategoryMark
              :category="item.category"
              :label="text.categories[item.category]"
            />
          </p>
          <p
            v-if="item.worstKnown"
            class="m-0 text-xs font-medium text-ink-muted"
          >
            {{ evidence.worstKnown }}: {{ text.categories[item.worstKnown] }}
          </p>
          <p
            v-if="item.worstObservation"
            class="m-0 text-sm text-ink tabular-nums"
          >
            {{ evidence.worstObservation }}: <Segments :segments="observationSegments(item.worstObservation)" />
          </p>
          <p
            v-else
            class="m-0 text-xs text-ink-muted"
          >
            {{ evidence.noWorstObservation }}
          </p>
          <template v-if="item.absences.length > 0">
            <p class="m-0 pt-1 text-xs font-semibold text-ink-muted">
              {{ evidence.absences }}
            </p>
            <ul class="m-0 space-y-1 ps-4 text-xs text-ink-muted">
              <li
                v-for="(absence, index) in item.absences"
                :key="index"
              >
                <Segments :segments="absenceSegments(absence)" />
              </li>
            </ul>
          </template>
        </li>
      </ul>
      <div
        data-snow
        class="space-y-1.5 rounded-xl border border-border bg-surface-subtle p-3.5 text-sm text-ink"
      >
        <p class="m-0 flex items-center gap-2 font-semibold text-ink">
          <Info
            class="size-4 shrink-0 text-secondary"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <strong>{{ evidence.snow.title }}</strong>
        </p>
        <p class="m-0 text-xs text-ink-muted">
          {{ evidence.snow.note }}
        </p>
        <p
          v-if="!hasSnowInformation"
          class="m-0 text-xs text-ink-muted"
        >
          {{ evidence.snow.none }}
        </p>
        <template v-if="candidate.snowReadings.length > 0">
          <p class="m-0 pt-1 text-xs font-semibold text-ink-muted">
            {{ evidence.snow.readings }}
          </p>
          <ul class="m-0 space-y-1 ps-4 text-xs text-ink tabular-nums">
            <li
              v-for="(reading, index) in candidate.snowReadings"
              :key="index"
            >
              <Segments :segments="findingSegments(reading, fill(evidence.snow.reading, reading.levelMeters))" />
            </li>
          </ul>
        </template>
        <template v-if="candidate.snowAbsences.length > 0">
          <p class="m-0 pt-1 text-xs font-semibold text-ink-muted">
            {{ evidence.snow.absences }}
          </p>
          <ul class="m-0 space-y-1 ps-4 text-xs text-ink-muted">
            <li
              v-for="(absence, index) in candidate.snowAbsences"
              :key="index"
            >
              <Segments :segments="findingSegments(absence, causeText(absence.cause))" />
            </li>
          </ul>
        </template>
        <template v-if="candidate.warnings.length > 0">
          <p class="m-0 pt-1 text-xs font-semibold text-ink-muted">
            {{ evidence.snow.warnings }}
          </p>
          <ul class="m-0 space-y-1 ps-4 text-xs text-ink tabular-nums">
            <li
              v-for="(warning, index) in candidate.warnings"
              :key="index"
            >
              <Segments :segments="findingSegments(warning, fill(evidence.snow.nearPoint, warning.lowestLevelMeters))" />
            </li>
          </ul>
        </template>
      </div>
    </div>
  </details>
</template>
