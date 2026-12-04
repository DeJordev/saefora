<script setup lang="ts">
/**
 * The shown day of a route evaluation: a heading with its local date, the
 * visual WindowTimeline strip and its candidate windows, each led by its times,
 * category mark and principal limit before the condition evidence. It only
 * renders the rows its owner prepared; a row key that changes remounts that
 * row's closed disclosure.
 */
import { computed } from 'vue'

import type { CandidateWindow } from '../../generated/types.gen'
import CandidateConditions from '../hikingevaluation/CandidateConditions.vue'
import CategoryMark from '../hikingevaluation/CategoryMark.vue'
import { messages, type Locale } from '../i18n/messages'
import WindowTimeline from '../ui/WindowTimeline.vue'
import type { WindowTimelineItem } from '../ui/window-timeline'

/** One prepared candidate row with its local labels. */
export type CandidateRow = {
  key: string
  window: CandidateWindow
  category: CandidateWindow['category']
  /** The principal limit sentence, or empty when none is supplied. */
  limit: string
  start: { instant: string, label: string }
  end: { instant: string, label: string }
  /** Start and end, naming the row's disclosure among its siblings. */
  label: string
}

const props = defineProps<{
  locale: Locale
  /** Local date of the shown day; without it no heading is shown. */
  day?: string
  /** Formatted evaluated duration for one window (e.g. "5 h"). */
  durationLabel?: string
  rows: CandidateRow[]
}>()

const text = computed(() => messages[props.locale].evaluation)
const timelineItems = computed<WindowTimelineItem[]>(() => (
  props.rows.map((row) => {
    const label = text.value.categories[row.category]
    return {
      key: row.key,
      startInstant: row.start.instant,
      endInstant: row.end.instant,
      category: row.category,
      categoryLabel: label.split(':')[0] ?? label,
    }
  })
))
</script>

<template>
  <h3
    v-if="day"
    class="candidate-day-heading m-0 border-t border-border pt-4 font-heading text-xl font-semibold text-ink"
  >
    {{ day }}
  </h3>
  <WindowTimeline
    v-if="timelineItems.length > 0"
    :locale="locale"
    :items="timelineItems"
    :duration-label="durationLabel"
  />
  <ol
    v-if="rows.length > 0"
    class="candidate-windows m-0 list-none space-y-3 p-0"
    :aria-label="text.candidates"
  >
    <li
      v-for="row in rows"
      :key="row.key"
      class="candidate-window max-w-none space-y-3 rounded-xl border border-border bg-surface p-4"
      :data-category="row.category"
    >
      <p class="candidate-window-summary m-0 flex flex-wrap items-center gap-x-2 gap-y-1.5 text-base font-semibold leading-snug text-ink tabular-nums">
        <time :datetime="row.start.instant">{{ row.start.label }}</time>
        –
        <time :datetime="row.end.instant">{{ row.end.label }}</time>{{ ' ' }}<CategoryMark
          :category="row.category"
          :label="text.categories[row.category]"
        />{{ row.limit }}
      </p>
      <CandidateConditions
        :locale="locale"
        :candidate="row.window"
        :window-label="row.label"
      />
    </li>
  </ol>
</template>

