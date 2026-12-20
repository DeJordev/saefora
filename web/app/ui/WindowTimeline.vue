<script setup lang="ts">
/**
 * SVG timeline strip of the candidate hiking windows of one day, pairing
 * proportional horizontal spans with semantic colour tokens, geometric category
 * shapes and tabular Europe/Madrid wall-clock hours. It is also a single-choice
 * selector: each individual bar is a radio of one radiogroup with a roving tab
 * stop, so a pointer or the arrow, Home and End keys emit `select` with the
 * bar's key. Collapsed night-group bars render as expandable buttons that emit
 * `toggleGroup` without participating in radio arrow navigation.
 * The owner holds the selection and passes it back as `selectedKey`; without
 * JavaScript the strip is only a picture and the owner's list stays readable.
 */
import { computed, nextTick, ref, watch } from 'vue'

import type { Locale } from '../i18n/messages'
import { uiMessages } from './messages'
import {
  buildTimelineLayout,
  buildTimelineRows,
  stepRadioIndex,
  tickAnchor,
  TIMELINE_ROW_GAP as ROW_GAP,
  TIMELINE_ROW_HEIGHT as ROW_HEIGHT,
  type WindowTimelineItem,
} from './window-timeline'

const props = defineProps<{
  locale: Locale
  items: readonly WindowTimelineItem[]
  /** Localized duration string for one window (e.g. "5 h"). */
  durationLabel?: string
  /** Key of the selected window; none selected leaves the first bar as tab stop. */
  selectedKey?: string
}>()

const emit = defineEmits<{ select: [key: string], toggleGroup: [id: string] }>()

const AXIS_HEIGHT = 24

// The strip draws in its rendered width once measured, so its type and rows
// keep their nominal size at any width; 800 is the server-rendered width.
const viewWidth = ref(800)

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
  const totalWindows = layout.value.bars.reduce((sum, bar) => sum + (bar.group?.count ?? 1), 0)
  const template = totalWindows === 1 ? text.value.summaryOne : text.value.summaryOther
  return template
    .replace('{count}', String(totalWindows))
    .replace('{start}', layout.value.startTime)
    .replace('{end}', layout.value.endTime)
})

const rows = computed(() => (
  buildTimelineRows(layout.value?.bars ?? [], viewWidth.value, props.selectedKey)
))
const radioRows = computed(() => rows.value.filter((row) => row.bar.group === undefined))
const tabStop = computed(() => Math.max(0, radioRows.value.findIndex((row) => row.selected)))
const svg = ref<SVGSVGElement>()

watch(svg, (element, _previous, onCleanup) => {
  if (typeof ResizeObserver === 'undefined' || element === undefined) return
  const observer = new ResizeObserver(([entry]) => {
    const width = Math.round(entry?.contentRect.width ?? 0)
    if (width > 0) viewWidth.value = width
  })
  observer.observe(element)
  onCleanup(() => observer.disconnect())
}, { flush: 'sync' })

async function onKeydown(event: KeyboardEvent): Promise<void> {
  const target = stepRadioIndex(event.key, tabStop.value, radioRows.value.length)
  if (target === undefined) {
    return
  }
  event.preventDefault()
  emit('select', radioRows.value[target]!.bar.key)
  await nextTick()
  svg.value?.querySelectorAll<SVGGElement>('[role="radio"]')[target]?.focus()
}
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
      ref="svg"
      role="radiogroup"
      :aria-label="summaryLabel"
      :viewBox="`0 0 ${viewWidth} ${svgHeight}`"
      class="block h-auto w-full select-none"
      @keydown="onKeydown"
    >
      <g
        v-for="row in rows"
        :key="row.bar.key"
        :data-timeline-bar="row.bar.group ? undefined : ''"
        :data-timeline-group="row.bar.group ? '' : undefined"
        :role="row.bar.group ? 'button' : 'radio'"
        class="timeline-bar cursor-pointer"
        :aria-checked="row.bar.group ? undefined : row.selected"
        :aria-expanded="row.bar.group ? 'false' : undefined"
        :aria-label="row.bar.group ? `${row.bar.group.label}, ${row.bar.timeRange}, ${row.bar.categoryLabel}. ${row.bar.group.actionLabel}` : `${row.bar.timeRange}, ${row.bar.categoryLabel}`"
        :tabindex="row.bar.group || row.radioIndex === tabStop ? 0 : -1"
        :data-category="row.bar.category"
        @click="row.bar.group ? emit('toggleGroup', row.bar.group.id) : emit('select', row.bar.key)"
        @keydown.enter.prevent="row.bar.group && emit('toggleGroup', row.bar.group.id)"
        @keydown.space.prevent="row.bar.group && emit('toggleGroup', row.bar.group.id)"
      >
        <rect
          x="0"
          :y="row.metrics.y"
          :width="viewWidth"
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
          class="transition-[stroke,stroke-width] duration-150 motion-reduce:transition-none"
          :fill="row.bar.group ? 'var(--color-surface-subtle)' : row.colors.fill"
          :stroke="row.selected ? 'var(--color-ink)' : row.colors.stroke"
          :stroke-width="row.selected ? 3 : 1.5"
          :stroke-dasharray="row.bar.group || row.bar.category === 'incomplete' ? '5 3' : undefined"
        />
        <rect
          class="timeline-focus-ring"
          x="1"
          :y="row.metrics.y + 1"
          :width="viewWidth - 2"
          :height="ROW_HEIGHT - 2"
          rx="8"
          fill="none"
          stroke="var(--color-focus)"
          stroke-width="2"
        />
        <text
          :x="row.metrics.textX"
          :y="row.metrics.y + ROW_HEIGHT / 2 + 4.5"
          :text-anchor="row.metrics.anchor"
          :fill="row.colors.fg"
          font-size="13"
          font-weight="600"
          style="font-variant-numeric: tabular-nums"
        >{{ row.metrics.text }}</text>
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
        aria-hidden="true"
        fill="var(--color-ink-muted)"
        font-size="11.5"
        font-weight="500"
        style="font-variant-numeric: tabular-nums"
      >
        <text
          v-for="tick in layout.ticks"
          :key="`${tick.xPercent}-${tick.label}`"
          :x="(tick.xPercent / 100) * viewWidth"
          y="0"
          :text-anchor="tickAnchor(tick.xPercent)"
        >{{ tick.label }}</text>
      </g>
    </svg>
  </figure>
</template>

<style>
.timeline-bar {
  outline: none;
}

.timeline-focus-ring {
  opacity: 0;
}

.timeline-bar:focus-visible .timeline-focus-ring {
  opacity: 1;
}
</style>
