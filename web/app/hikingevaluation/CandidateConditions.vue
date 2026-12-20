<script setup lang="ts">
/**
 * Detail panel with the condition evidence of the selected candidate window,
 * named by that window. It presents the supplied evidence cleanly: a compact
 * time range and category, the principal limiting reason in plain language
 * when the server supplies one, the four indicators in contract order as a
 * scannable 2×2 grid with headline values, and a separate informational snow
 * note (one discrete line when no snow data or warning exists). Missing-data
 * caveats (`worstKnown` and `absences`) appear only when data is actually
 * missing. It never evaluates, ranks evidence, rounds or converts values, or
 * turns missing data into weather. It performs no request.
 */
import { computed, h, type FunctionalComponent } from 'vue'
import { CloudRain, Info, Sun, Thermometer, Wind } from 'lucide-vue-next'

import type { AbsenceCause, CandidateWindow, ConditionIndicator } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import CategoryMark from './CategoryMark.vue'
import {
  absenceSegments,
  compactWindowRange,
  createEvidenceNumberFormatter,
  findingSegments,
  hasMultipleOffsets,
  indicatorHeadline,
  principalSegments,
  type EvidenceSegment,
} from './candidate-evidence-format'
import { localInstant } from './candidate-time'

const props = defineProps<{
  locale: Locale
  candidate: CandidateWindow
  /** Local start and end of the candidate, naming the panel among its siblings. */
  windowLabel: string
}>()

const INDICATOR_ICONS = { precipitation: CloudRain, wind: Wind, temperature: Thermometer, daylight: Sun } as const

const text = computed(() => messages[props.locale].evaluation)
const evidence = computed(() => text.value.evidence)
const numbers = computed(() => createEvidenceNumberFormatter(props.locale))
const windowStartDate = computed(() => localInstant(props.candidate.start).date)
const includeOffset = computed(() => hasMultipleOffsets(props.candidate))
const rangeLabel = computed(() => compactWindowRange(props.candidate, props.locale, includeOffset.value))
const principal = computed(() => props.candidate.limitingCondition)
const hasSnowInformation = computed(() => (
  props.candidate.snowReadings.length + props.candidate.snowAbsences.length + props.candidate.warnings.length > 0
))

const causeText = (cause: AbsenceCause) => evidence.value.causes[cause]
const shortCategory = (category: ConditionIndicator['category']) => text.value.categories[category].split(':')[0]!
const showWorstKnown = (item: ConditionIndicator) => (
  item.worstKnown !== undefined && (item.absences.length > 0 || item.category === 'incomplete')
)

const indicatorRows = computed(() => props.candidate.indicators.map((item) => ({
  item,
  headline: item.worstObservation === undefined
    ? undefined
    : indicatorHeadline(item.worstObservation, props.locale, numbers.value, windowStartDate.value, includeOffset.value),
  showWorstKnown: showWorstKnown(item),
})))

const Segments: FunctionalComponent<{ segments: EvidenceSegment[] }> = ({ segments }) => segments.map((segment) => (
  'datetime' in segment ? h('time', { datetime: segment.datetime }, segment.label) : segment.text
))
</script>

<template>
  <section
    data-candidate-panel
    :aria-label="evidence.panelFor.replace('{window}', windowLabel)"
    class="candidate-conditions flex flex-col gap-4 rounded-xl border border-border bg-surface p-4 text-sm text-ink"
  >
    <p
      data-panel-summary
      class="m-0 flex flex-wrap items-center gap-x-2.5 gap-y-1.5 text-base font-semibold leading-snug text-ink tabular-nums"
    >
      <span>{{ rangeLabel }}</span>{{ ' ' }}<CategoryMark
        :category="candidate.category"
        :label="text.categories[candidate.category]"
      />
    </p>
    <p
      v-if="principal"
      data-principal
      class="m-0 rounded-xl border border-s-4 border-border-strong bg-surface-subtle px-3.5 py-2.5 text-sm font-medium text-ink"
    >
      <Segments :segments="principalSegments(principal, locale, numbers, windowStartDate, includeOffset)" />
    </p>
    <ul
      :aria-label="evidence.indicatorList"
      class="m-0 grid list-none gap-3 p-0 sm:grid-cols-2"
    >
      <li
        v-for="row in indicatorRows"
        :key="row.item.indicator"
        :data-indicator="row.item.indicator"
        class="flex flex-col gap-2 rounded-xl border border-border bg-surface-subtle p-3.5"
      >
        <p class="m-0 flex flex-wrap items-center justify-between gap-2 text-xs font-semibold text-ink-muted">
          <span class="inline-flex items-center gap-1.5"><component
            :is="INDICATOR_ICONS[row.item.indicator]"
            class="size-4 shrink-0 text-secondary"
            :stroke-width="1.75"
            aria-hidden="true"
          />{{ evidence.indicators[row.item.indicator] }}</span><CategoryMark
            :category="row.item.category"
            :label="shortCategory(row.item.category)"
          />
        </p>
        <template v-if="row.headline">
          <p class="m-0 text-lg font-bold leading-tight tracking-tight text-ink tabular-nums">
            <Segments :segments="row.headline.primary" /><span
              v-if="row.headline.secondary"
              class="ms-1.5 text-xs font-medium text-ink-muted"
            >{{ row.headline.secondary }}</span>
          </p>
          <p class="m-0 text-xs text-ink-muted tabular-nums">
            <Segments :segments="row.headline.timeSegments" />
          </p>
        </template>
        <p
          v-else
          class="m-0 text-xs text-ink-muted"
        >
          {{ evidence.noWorstObservation }}
        </p>
        <p
          v-if="row.showWorstKnown"
          class="m-0 text-xs font-medium text-ink-muted"
        >
          {{ evidence.worstKnown }}: {{ text.categories[row.item.worstKnown!] }}
        </p>
        <template v-if="row.item.absences.length > 0">
          <p class="m-0 pt-0.5 text-xs font-semibold text-ink-muted">
            {{ evidence.absences }}
          </p>
          <ul class="m-0 flex flex-col gap-1 ps-4 text-xs text-ink-muted">
            <li
              v-for="(absence, index) in row.item.absences"
              :key="index"
            >
              <Segments :segments="absenceSegments(absence, locale, windowStartDate, includeOffset)" />
            </li>
          </ul>
        </template>
      </li>
    </ul>
    <p
      v-if="!hasSnowInformation"
      data-snow
      class="m-0 flex items-center gap-2 text-xs text-ink-muted"
    >
      <Info
        class="size-4 shrink-0 text-secondary"
        :stroke-width="1.75"
        aria-hidden="true"
      />
      <span>{{ evidence.snow.none }}</span>
    </p>
    <div
      v-else
      data-snow
      class="flex flex-col gap-1.5 rounded-xl border border-border bg-surface-subtle p-3.5 text-sm text-ink"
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
      <template v-if="candidate.snowReadings.length > 0">
        <p class="m-0 pt-1 text-xs font-semibold text-ink-muted">
          {{ evidence.snow.readings }}
        </p>
        <ul class="m-0 flex flex-col gap-1 ps-4 text-xs text-ink tabular-nums">
          <li
            v-for="(reading, index) in candidate.snowReadings"
            :key="index"
          >
            <Segments :segments="findingSegments(reading, evidence.snow.reading.replace('{value}', numbers.format(reading.levelMeters)), locale, windowStartDate, includeOffset)" />
          </li>
        </ul>
      </template>
      <template v-if="candidate.snowAbsences.length > 0">
        <p class="m-0 pt-1 text-xs font-semibold text-ink-muted">
          {{ evidence.snow.absences }}
        </p>
        <ul class="m-0 flex flex-col gap-1 ps-4 text-xs text-ink-muted">
          <li
            v-for="(absence, index) in candidate.snowAbsences"
            :key="index"
          >
            <Segments :segments="findingSegments(absence, causeText(absence.cause), locale, windowStartDate, includeOffset)" />
          </li>
        </ul>
      </template>
      <template v-if="candidate.warnings.length > 0">
        <p class="m-0 pt-1 text-xs font-semibold text-ink-muted">
          {{ evidence.snow.warnings }}
        </p>
        <ul class="m-0 flex flex-col gap-1 ps-4 text-xs text-ink tabular-nums">
          <li
            v-for="(warning, index) in candidate.warnings"
            :key="index"
          >
            <Segments :segments="findingSegments(warning, evidence.snow.nearPoint.replace('{value}', numbers.format(warning.lowestLevelMeters)), locale, windowStartDate, includeOffset)" />
          </li>
        </ul>
      </template>
    </div>
  </section>
</template>
