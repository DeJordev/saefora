<script setup lang="ts">
/**
 * Informational snow block for `CandidateConditions.vue`. Renders a single
 * discreet line when no snow reading, absence or warning exists; otherwise
 * shows a compact range summary, prominent warnings and a collapsed-by-default
 * `UiDisclosure` containing the hour × point matrix (or single-point table)
 * and any missing readings. Never rounds values or alters the category.
 */
import { computed, h, type FunctionalComponent } from 'vue'
import { Info } from 'lucide-vue-next'

import type { AbsenceCause, CandidateWindow } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import UiDisclosure from '../ui/UiDisclosure.vue'
import { findingSegments, type EvidenceSegment } from './candidate-evidence-format'
import { buildSnowSummary } from './snow-summary'

const props = defineProps<{
  locale: Locale
  candidate: CandidateWindow
  numbers: Intl.NumberFormat
  windowStartDate: string
  includeOffset: boolean
}>()

const snowText = computed(() => messages[props.locale].evaluation.evidence.snow)
const causes = computed(() => messages[props.locale].evaluation.evidence.causes)
const hasSnowInformation = computed(() => (
  props.candidate.snowReadings.length + props.candidate.snowAbsences.length + props.candidate.warnings.length > 0
))
const summary = computed(() => buildSnowSummary(
  props.candidate.snowReadings,
  props.locale,
  props.numbers,
  props.windowStartDate,
  props.includeOffset,
))
const summaryLabel = computed(() => {
  if (!summary.value) return ''
  return summary.value.isRange
    ? snowText.value.range.replace('{min}', summary.value.minMeters).replace('{max}', summary.value.maxMeters)
    : snowText.value.single.replace('{value}', summary.value.minMeters)
})
const absencesLabel = computed(() => (
  props.candidate.snowAbsences.length === 1
    ? snowText.value.absenceSingle
    : snowText.value.absencesSummary.replace('{count}', String(props.candidate.snowAbsences.length))
))
const disclosureLabel = computed(() => {
  const count = props.candidate.snowReadings.length
  if (!summary.value) {
    return absencesLabel.value
  }
  const template = summary.value.points.length === 1
    ? snowText.value.detailSummarySinglePoint
    : snowText.value.detailSummary
  return template.replace('{count}', String(count))
})
const isSinglePoint = computed(() => summary.value?.points.length === 1)
const pointLabel = (order: number) => snowText.value.pointColumn.replace('{order}', String(order))
const causeText = (cause: AbsenceCause) => causes.value[cause]

const Segments: FunctionalComponent<{ segments: EvidenceSegment[] }> = ({ segments }) => segments.map((segment) => (
  'datetime' in segment ? h('time', { datetime: segment.datetime }, segment.label) : segment.text
))
</script>

<template>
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
    <span>{{ snowText.none }}</span>
  </p>
  <div
    v-else
    data-snow
    class="flex flex-col gap-2 rounded-xl border border-border bg-surface-subtle p-3.5 text-sm text-ink"
  >
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <p class="m-0 flex items-center gap-2 font-semibold text-ink">
        <Info
          class="size-4 shrink-0 text-secondary"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <strong>{{ snowText.title }}</strong>
      </p>
      <p
        v-if="summary"
        data-snow-summary
        class="m-0 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs font-medium text-ink tabular-nums"
      >
        <span class="rounded-full border border-border bg-surface px-2.5 py-0.5 font-semibold">
          {{ summaryLabel }}
        </span>
        <span
          v-if="summary.isRange"
          class="text-ink-muted"
        >
          {{ snowText.lowest.replace('{value}', summary.minMeters) }} · {{ pointLabel(summary.lowestPointOrder) }},
          <Segments :segments="[summary.lowestTime]" />
        </span>
      </p>
      <p
        v-else-if="candidate.snowAbsences.length > 0"
        class="m-0 text-xs text-ink-muted tabular-nums"
      >
        {{ absencesLabel }}
      </p>
    </div>

    <template v-if="candidate.warnings.length > 0">
      <p class="m-0 pt-0.5 text-xs font-semibold text-ink">
        {{ snowText.warnings }}
      </p>
      <ul class="m-0 flex flex-col gap-1 ps-4 text-xs font-medium text-ink tabular-nums">
        <li
          v-for="(warning, index) in candidate.warnings"
          :key="index"
        >
          <Segments :segments="findingSegments(warning, snowText.nearPoint.replace('{value}', numbers.format(warning.lowestLevelMeters)), locale, windowStartDate, includeOffset)" />
        </li>
      </ul>
    </template>

    <p class="m-0 text-xs text-ink-muted">
      {{ snowText.note }}
    </p>

    <UiDisclosure
      v-if="summary || candidate.snowAbsences.length > 0"
      :summary="disclosureLabel"
    >
      <div
        v-if="summary"
        class="overflow-x-auto focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
        role="group"
        :aria-label="snowText.title"
        tabindex="0"
      >
        <table class="w-full border-collapse text-left text-xs tabular-nums">
          <thead>
            <tr class="border-b border-border text-ink-muted">
              <th
                scope="col"
                class="py-1.5 pe-3 font-semibold"
              >
                {{ snowText.hourColumn }}
              </th>
              <th
                v-if="isSinglePoint"
                scope="col"
                class="py-1.5 text-right font-semibold"
              >
                {{ snowText.levelColumn }}
              </th>
              <template v-else>
                <th
                  v-for="point in summary.points"
                  :key="point"
                  scope="col"
                  class="px-2 py-1.5 text-right font-semibold last:pe-0"
                >
                  {{ pointLabel(point) }}
                </th>
              </template>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in summary.rows"
              :key="row.instant"
              class="border-b border-border/60 last:border-b-0"
            >
              <th
                scope="row"
                class="whitespace-nowrap py-1.5 pe-3 font-medium text-ink-muted"
              >
                <Segments :segments="[row.time]" />
              </th>
              <td
                v-for="(cell, index) in row.cells"
                :key="summary.points[index]"
                class="whitespace-nowrap px-2 py-1.5 text-right text-ink last:pe-0"
              >
                {{ cell ?? '—' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <template v-if="candidate.snowAbsences.length > 0">
        <p class="m-0 text-xs font-semibold text-ink-muted">
          {{ snowText.absences }}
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
    </UiDisclosure>
  </div>
</template>
