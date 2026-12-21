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
import { CloudRain, Sun, Sunrise, Sunset, Thermometer, Wind } from 'lucide-vue-next'

import type { CandidateWindow, ConditionIndicator } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import CandidateSnowSection from './CandidateSnowSection.vue'
import CategoryMark from './CategoryMark.vue'
import {
  absenceSegments,
  compactWindowRange,
  createEvidenceNumberFormatter,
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
          <div
            v-if="row.headline.daylight"
            class="grid grid-cols-[repeat(auto-fit,minmax(7rem,1fr))] gap-2"
          >
            <div class="flex min-w-0 items-center gap-2 rounded-lg border border-border/70 bg-surface px-2.5 py-2">
              <Sunrise
                class="size-4 shrink-0 text-secondary"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <div class="flex min-w-0 flex-col">
                <span class="text-xs font-medium capitalize text-ink-muted">{{ evidence.sunrise }}</span>
                <time
                  class="text-base font-bold leading-tight whitespace-nowrap text-ink tabular-nums"
                  :datetime="row.headline.daylight.sunrise.datetime"
                >{{ row.headline.daylight.sunrise.label }}</time>
              </div>
            </div>
            <div class="flex min-w-0 items-center gap-2 rounded-lg border border-border/70 bg-surface px-2.5 py-2">
              <Sunset
                class="size-4 shrink-0 text-secondary"
                :stroke-width="1.75"
                aria-hidden="true"
              />
              <div class="flex min-w-0 flex-col">
                <span class="text-xs font-medium capitalize text-ink-muted">{{ evidence.sunset }}</span>
                <time
                  class="text-base font-bold leading-tight whitespace-nowrap text-ink tabular-nums"
                  :datetime="row.headline.daylight.sunset.datetime"
                >{{ row.headline.daylight.sunset.label }}</time>
              </div>
            </div>
          </div>
          <p
            v-else
            class="m-0 text-lg font-bold leading-tight tracking-tight text-ink tabular-nums"
          >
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
    <CandidateSnowSection
      :locale="locale"
      :candidate="candidate"
      :numbers="numbers"
      :window-start-date="windowStartDate"
      :include-offset="includeOffset"
    />
  </section>
</template>
