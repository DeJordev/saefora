<script setup lang="ts">
/**
 * Responsive SVG observation chart pairing measured original series with an
 * optional ±15-day seasonal reference band and distinct visual marks for
 * interpolated values. Leaves missing slots unconnected and renders no buttons
 * or lists so parent sections keep strict semantics.
 */
import { computed } from 'vue'

import type { Locale } from '../i18n/messages'
import { numberLocales } from '../i18n/numeric-format'
import { uiMessages } from './messages'
import {
  buildObservationChartLayout,
  type ChartPointPosition,
  type ObservationChartPoint,
  type ObservationSeasonalBand,
} from './observation-chart'

const props = defineProps<{
  locale: Locale
  title: string
  unit: string
  points: readonly ObservationChartPoint[]
  seasonalBand?: ObservationSeasonalBand
  subtitle?: string
}>()

const text = computed(() => uiMessages[props.locale].chart)
const layout = computed(() => buildObservationChartLayout(props.points, props.seasonalBand))
const formatNumber = computed(() => new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 1 }))

const summaryLabel = computed(() => {
  if (!layout.value) return props.title
  return text.value.summary
    .replace('{title}', props.title)
    .replace('{unit}', props.unit)
    .replace('{count}', String(layout.value.points.length))
})

function kindLabel(kind: ChartPointPosition['kind']): string {
  return text.value[kind]
}

const pointStyles: Record<ChartPointPosition['kind'], { radius: number, fill: string, stroke: string, strokeWidth: number, dasharray?: string }> = {
  original: { radius: 4.5, fill: 'var(--color-primary)', stroke: 'var(--color-surface)', strokeWidth: 1.5 },
  interpolated: { radius: 4.5, fill: 'var(--color-surface)', stroke: 'var(--color-eval-mixed-fg)', strokeWidth: 2.25 },
  other: { radius: 4, fill: 'var(--color-eval-incomplete-bg)', stroke: 'var(--color-eval-incomplete-fg)', strokeWidth: 1.75, dasharray: '2.5 1.5' },
}

function pointTitle(point: ChartPointPosition): string {
  return `${point.label}: ${formatNumber.value.format(point.value)} ${props.unit} (${kindLabel(point.kind)})`
}
</script>

<template>
  <figure
    v-if="layout"
    data-observation-chart
    class="m-0 rounded-xl border border-border bg-surface-subtle p-3.5 sm:p-4"
  >
    <figcaption class="mb-3 flex max-w-none flex-wrap items-center justify-between gap-2 text-xs text-ink-muted">
      <div>
        <span class="font-semibold text-ink">{{ title }} ({{ unit }})</span>
        <span
          v-if="subtitle"
          class="ms-2"
        >{{ subtitle }}</span>
      </div>
      <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
        <span class="inline-flex items-center gap-1.5">
          <svg
            viewBox="0 0 12 12"
            class="size-3 shrink-0"
            aria-hidden="true"
          >
            <circle
              cx="6"
              cy="6"
              r="4.5"
              fill="var(--color-primary)"
            />
          </svg>
          <span>{{ text.original }}</span>
        </span>
        <span
          v-if="layout.hasInterpolated"
          class="inline-flex items-center gap-1.5"
        >
          <svg
            viewBox="0 0 12 12"
            class="size-3 shrink-0"
            aria-hidden="true"
          >
            <circle
              cx="6"
              cy="6"
              r="4"
              fill="var(--color-surface)"
              stroke="var(--color-eval-mixed-fg)"
              stroke-width="2"
            />
          </svg>
          <span>{{ text.interpolated }}</span>
        </span>
        <span
          v-if="layout.hasOther"
          class="inline-flex items-center gap-1.5"
        >
          <svg
            viewBox="0 0 12 12"
            class="size-3 shrink-0"
            aria-hidden="true"
          >
            <circle
              cx="6"
              cy="6"
              r="4"
              fill="var(--color-eval-incomplete-bg)"
              stroke="var(--color-eval-incomplete-fg)"
              stroke-width="1.5"
              stroke-dasharray="2.5 1.5"
            />
          </svg>
          <span>{{ text.other }}</span>
        </span>
        <span
          v-if="layout.band"
          class="inline-flex items-center gap-1.5"
        >
          <svg
            viewBox="0 0 14 10"
            class="h-2.5 w-3.5 shrink-0"
            aria-hidden="true"
          >
            <rect
              x="0.5"
              y="0.5"
              width="13"
              height="9"
              rx="1.5"
              fill="var(--color-secondary)"
              fill-opacity="0.16"
              stroke="var(--color-border-strong)"
              stroke-width="1"
            />
          </svg>
          <span>{{ text.seasonalBand }}</span>
        </span>
        <span
          v-if="layout.band?.medianY !== undefined"
          class="inline-flex items-center gap-1.5"
        >
          <svg
            viewBox="0 0 14 10"
            class="h-2.5 w-3.5 shrink-0"
            aria-hidden="true"
          >
            <line
              x1="0.5"
              x2="13.5"
              y1="5"
              y2="5"
              stroke="var(--color-secondary)"
              stroke-width="2"
              stroke-dasharray="4 3"
            />
          </svg>
          <span>{{ text.seasonalMedian }}</span>
        </span>
      </div>
    </figcaption>

    <svg
      role="img"
      :aria-label="summaryLabel"
      :viewBox="`0 0 ${layout.viewWidth} ${layout.viewHeight}`"
      class="block h-auto w-full select-none overflow-visible"
    >
      <g>
        <g
          v-for="tick in layout.yTicks"
          :key="`y-${tick.value}`"
        >
          <line
            :x1="layout.plotLeft"
            :x2="layout.plotRight"
            :y1="tick.y"
            :y2="tick.y"
            stroke="var(--color-border)"
            stroke-width="1"
            stroke-dasharray="3 3"
          />
          <text
            :x="layout.plotLeft - 8"
            :y="tick.y + 4"
            text-anchor="end"
            fill="var(--color-ink-muted)"
            font-size="11.5"
            font-weight="500"
            style="font-variant-numeric: tabular-nums"
          >{{ formatNumber.format(tick.value) }}</text>
        </g>
      </g>

      <rect
        v-if="layout.band"
        data-seasonal-band
        :x="layout.plotLeft"
        :y="layout.band.yTop"
        :width="layout.plotRight - layout.plotLeft"
        :height="layout.band.height"
        rx="4"
        fill="var(--color-secondary)"
        fill-opacity="0.12"
        stroke="var(--color-border-strong)"
        stroke-opacity="0.45"
        stroke-width="1"
        stroke-dasharray="4 3"
      />

      <line
        v-if="layout.band?.medianY !== undefined"
        data-seasonal-median
        :x1="layout.plotLeft"
        :x2="layout.plotRight"
        :y1="layout.band.medianY"
        :y2="layout.band.medianY"
        stroke="var(--color-secondary)"
        stroke-width="1.5"
        stroke-dasharray="5 4"
      >
        <title>{{ text.seasonalMedian }}</title>
      </line>

      <path
        v-for="(segment, index) in layout.segments"
        :key="`seg-${index}`"
        :d="segment"
        fill="none"
        stroke="var(--color-primary)"
        stroke-width="2.5"
        stroke-linecap="round"
        stroke-linejoin="round"
      />

      <g>
        <circle
          v-for="point in layout.points"
          :key="`pt-${point.index}`"
          :data-point-kind="point.kind"
          :cx="point.x"
          :cy="point.y"
          :r="pointStyles[point.kind].radius"
          :fill="pointStyles[point.kind].fill"
          :stroke="pointStyles[point.kind].stroke"
          :stroke-width="pointStyles[point.kind].strokeWidth"
          :stroke-dasharray="pointStyles[point.kind].dasharray"
        >
          <title>{{ pointTitle(point) }}</title>
        </circle>
      </g>

      <g
        fill="var(--color-ink-muted)"
        font-size="11.5"
        font-weight="500"
        style="font-variant-numeric: tabular-nums"
      >
        <text
          v-for="tick in layout.xTicks"
          :key="`x-${tick.x}-${tick.label}`"
          :x="tick.x"
          :y="layout.viewHeight - 10"
          :text-anchor="tick.anchor"
        >{{ tick.label }}</text>
      </g>
    </svg>

    <p
      v-if="layout.hasGaps"
      class="m-0 mt-2 max-w-none text-xs text-ink-muted"
    >
      {{ text.gapNote }}
    </p>
  </figure>
</template>
