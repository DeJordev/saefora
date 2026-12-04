<script setup lang="ts">
/**
 * Visual SVG timeline strip of candidate hiking windows for one day, pairing
 * proportional horizontal spans with semantic colour tokens, geometric category
 * shapes and tabular Europe/Madrid wall-clock hours. Uses `<figure>` + `<svg>`
 * rather than list or button elements so owners preserve strict list semantics.
 */
import { computed } from 'vue'

import type { Locale } from '../i18n/messages'
import { uiMessages } from './messages'
import { buildTimelineLayout, type TimelineBar, type WindowTimelineItem } from './window-timeline'

const props = defineProps<{
  locale: Locale
  items: readonly WindowTimelineItem[]
  /** Localized duration string for one window (e.g. "5 h"). */
  durationLabel?: string
}>()

const VIEW_WIDTH = 800
const ROW_HEIGHT = 34
const ROW_GAP = 8
const AXIS_HEIGHT = 24
const LABEL_FIT_MIN_WIDTH = 290
const OUTSIDE_LABEL_RESERVE = 290

const text = computed(() => uiMessages[props.locale].timeline)
const layout = computed(() => buildTimelineLayout(props.items))

const svgHeight = computed(() => {
  const count = layout.value?.bars.length ?? 0
  return Math.max(1, count) * ROW_HEIGHT + Math.max(0, count - 1) * ROW_GAP + AXIS_HEIGHT
})

const captionRange = computed(() => {
  if (layout.value === undefined) {
    return text.value.title
  }
  return text.value.range
    .replace('{start}', layout.value.startTime)
    .replace('{end}', layout.value.endTime)
})

const perWindowText = computed(() => (
  props.durationLabel ? text.value.perWindow.replace('{duration}', props.durationLabel) : undefined
))

const summaryLabel = computed(() => {
  if (layout.value === undefined) {
    return text.value.title
  }
  const template = layout.value.bars.length === 1 ? text.value.summaryOne : text.value.summaryOther
  return template
    .replace('{count}', String(layout.value.bars.length))
    .replace('{start}', layout.value.startTime)
    .replace('{end}', layout.value.endTime)
})

function barMetrics(bar: TimelineBar, index: number) {
  const y = index * (ROW_HEIGHT + ROW_GAP)
  const x = (bar.xPercent / 100) * VIEW_WIDTH
  const width = (bar.widthPercent / 100) * VIEW_WIDTH
  const inside = width >= LABEL_FIT_MIN_WIDTH
  const after = !inside && x + width + OUTSIDE_LABEL_RESERVE <= VIEW_WIDTH
  const before = !inside && !after && x >= OUTSIDE_LABEL_RESERVE
  if (inside || (!after && !before && VIEW_WIDTH - x >= x)) {
    return { y, x, width, labelAnchor: 'start' as const, iconX: x + 10, textX: x + 28 }
  }
  if (after) {
    return { y, x, width, labelAnchor: 'start' as const, iconX: x + width + 10, textX: x + width + 28 }
  }
  return { y, x, width, labelAnchor: 'end' as const, iconX: Math.max(4, x - 20), textX: Math.max(2, x - 26) }
}

function tickAnchor(xPercent: number): 'start' | 'middle' | 'end' {
  if (xPercent <= 1) {
    return 'start'
  }
  if (xPercent >= 99) {
    return 'end'
  }
  return 'middle'
}

const BAR_COLORS: Record<TimelineBar['category'], { fill: string, stroke: string, fg: string }> = {
  favorable: { fill: 'var(--color-eval-favorable-bg)', stroke: 'var(--color-eval-favorable-border)', fg: 'var(--color-eval-favorable-fg)' },
  mixed: { fill: 'var(--color-eval-mixed-bg)', stroke: 'var(--color-eval-mixed-border)', fg: 'var(--color-eval-mixed-fg)' },
  unfavorable: { fill: 'var(--color-eval-unfavorable-bg)', stroke: 'var(--color-eval-unfavorable-border)', fg: 'var(--color-eval-unfavorable-fg)' },
  incomplete: { fill: 'var(--color-eval-incomplete-bg)', stroke: 'var(--color-eval-incomplete-border)', fg: 'var(--color-eval-incomplete-fg)' },
}

const rows = computed(() => (
  layout.value?.bars.map((bar, index) => ({
    bar,
    metrics: barMetrics(bar, index),
    colors: BAR_COLORS[bar.category],
  })) ?? []
))
</script>

<template>
  <figure
    v-if="layout"
    data-window-timeline
    class="m-0 rounded-xl border border-border bg-surface-subtle p-3.5 sm:p-4"
  >
    <figcaption class="mb-3 flex max-w-none flex-wrap items-center justify-between gap-2 text-xs font-medium text-ink-muted">
      <span>{{ captionRange }}</span>
      <span
        v-if="perWindowText"
        class="tabular-nums"
      >{{ perWindowText }}</span>
    </figcaption>
    <svg
      role="img"
      :aria-label="summaryLabel"
      :viewBox="`0 0 ${VIEW_WIDTH} ${svgHeight}`"
      class="block h-auto w-full select-none"
    >
      <g
        v-for="row in rows"
        :key="row.bar.key"
        data-timeline-bar
        :data-category="row.bar.category"
      >
        <rect
          x="0"
          :y="row.metrics.y"
          :width="VIEW_WIDTH"
          :height="ROW_HEIGHT"
          rx="8"
          fill="var(--color-surface)"
          stroke="var(--color-border)"
          stroke-width="1"
        />
        <rect
          :x="row.metrics.x"
          :y="row.metrics.y"
          :width="row.metrics.width"
          :height="ROW_HEIGHT"
          rx="8"
          :fill="row.colors.fill"
          :stroke="row.colors.stroke"
          stroke-width="1.5"
          :stroke-dasharray="row.bar.category === 'incomplete' ? '5 3' : undefined"
        />
        <text
          :x="row.metrics.textX"
          :y="row.metrics.y + ROW_HEIGHT / 2 + 4.5"
          :text-anchor="row.metrics.labelAnchor"
          :fill="row.colors.fg"
          font-size="13"
          font-weight="600"
          style="font-variant-numeric: tabular-nums"
        >{{ row.bar.timeRange }} · {{ row.bar.categoryLabel }}</text>
        <g
          :transform="`translate(${row.metrics.iconX}, ${row.metrics.y + (ROW_HEIGHT - 14) / 2})`"
          :color="row.colors.fg"
          aria-hidden="true"
          :data-shape="row.bar.shape"
        >
          <circle
            v-if="row.bar.shape === 'circle'"
            cx="7"
            cy="7"
            r="5.5"
            fill="currentColor"
          />
          <template v-else-if="row.bar.shape === 'diamond'">
            <path
              d="M7 1.25 12.75 7 7 12.75Z"
              fill="currentColor"
            />
            <path
              d="M7 1.25 12.75 7 7 12.75 1.25 7Z"
              fill="none"
              stroke="currentColor"
              stroke-width="1.35"
              stroke-linejoin="round"
            />
          </template>
          <template v-else-if="row.bar.shape === 'crossed-square'">
            <rect
              x="1.5"
              y="1.5"
              width="11"
              height="11"
              fill="none"
              stroke="currentColor"
              stroke-width="1.35"
            />
            <path
              d="M3.75 3.75 10.25 10.25M10.25 3.75 3.75 10.25"
              stroke="currentColor"
              stroke-width="1.5"
              stroke-linecap="round"
            />
          </template>
          <circle
            v-else
            cx="7"
            cy="7"
            r="5.25"
            fill="none"
            stroke="currentColor"
            stroke-width="1.35"
            stroke-dasharray="2.75 2"
          />
        </g>
      </g>
      <g
        :transform="`translate(0, ${svgHeight - 6})`"
        fill="var(--color-ink-muted)"
        font-size="11.5"
        font-weight="500"
        style="font-variant-numeric: tabular-nums"
      >
        <text
          v-for="tick in layout.ticks"
          :key="`${tick.xPercent}-${tick.label}`"
          :x="(tick.xPercent / 100) * VIEW_WIDTH"
          y="0"
          :text-anchor="tickAnchor(tick.xPercent)"
        >{{ tick.label }}</text>
      </g>
    </svg>
  </figure>
</template>
