<script setup lang="ts">
/**
 * Master-Detail view of the candidate windows of one shown day, shared by
 * route and location evaluations. The interactive WindowTimeline and a
 * compact list with one line per window (local times without date or offset,
 * category mark and principal limit when supplied; offsets only on a day
 * with two) select the single window
 * detailed by CandidateConditions.
 *
 * Rows come prepared by the owner in start order. A new set of rows keeps a
 * selection still shown and otherwise selects the first favourable window, or
 * the first window of the day; rendered on the server, the initial window's
 * evidence and the list stay readable without JavaScript. Selecting performs
 * no request.
 */
import { computed, ref, watch } from 'vue'

import { messages, type Locale } from '../i18n/messages'
import WindowTimeline from '../ui/WindowTimeline.vue'
import type { WindowTimelineItem } from '../ui/window-timeline'
import CandidateConditions from './CandidateConditions.vue'
import CategoryMark from './CategoryMark.vue'
import { compactTime, reconcileSelection, type CandidateRow } from './candidate-row'

const props = defineProps<{
  locale: Locale
  rows: readonly CandidateRow[]
  /** Formatted evaluated duration for one window (e.g. "5 h"). */
  durationLabel?: string
}>()

const text = computed(() => messages[props.locale].evaluation)
const selectedKey = ref<string>()
const selectedRow = computed(() => props.rows.find((row) => row.key === selectedKey.value))

// Pre-flush, so a replaced day never renders the detail of a stale selection.
watch(() => props.rows, (rows) => {
  selectedKey.value = reconcileSelection(rows, selectedKey.value)
}, { immediate: true })

// The incomplete label explains itself after a colon; one line keeps the name.
const shortCategory = (row: CandidateRow) => text.value.categories[row.window.category].split(':')[0]!

const timelineItems = computed<WindowTimelineItem[]>(() => props.rows.map((row) => ({
  key: row.key,
  startInstant: row.window.start,
  endInstant: row.window.end,
  category: row.window.category,
  categoryLabel: shortCategory(row),
})))

function limit(row: CandidateRow): string | undefined {
  const indicator = row.window.limitingCondition?.indicator
  return indicator === undefined ? undefined : `${text.value.limitingCondition}: ${text.value.conditions[indicator]}`
}
</script>

<template>
  <div
    v-if="rows.length > 0"
    data-candidate-master-detail
    class="space-y-4"
  >
    <WindowTimeline
      :locale="locale"
      :items="timelineItems"
      :duration-label="durationLabel"
      :selected-key="selectedKey"
      @select="selectedKey = $event"
    />
    <div class="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] lg:items-start">
      <ol
        class="candidate-windows m-0 list-none space-y-2 p-0"
        :aria-label="text.candidates"
      >
        <li
          v-for="row in rows"
          :key="row.key"
          class="candidate-window max-w-none"
          :data-category="row.window.category"
        >
          <button
            type="button"
            data-candidate-row
            :aria-pressed="row.key === selectedKey"
            class="flex min-h-11 w-full flex-wrap items-center gap-x-2 gap-y-1 rounded-xl border border-border bg-surface px-3.5 py-2 text-start text-sm font-semibold text-ink tabular-nums transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-pressed:border-ink aria-pressed:bg-surface-subtle motion-reduce:transition-none"
            @click="selectedKey = row.key"
          >
            <span><time :datetime="row.window.start">{{ compactTime(row.start, rows) }}</time>–<time :datetime="row.window.end">{{ compactTime(row.end, rows) }}</time><template v-if="row.endsOnLaterDate">
              {{ ' ' }}<span class="font-medium text-ink-muted">{{ text.nextDay }}</span>
            </template></span>{{ ' ' }}<CategoryMark
              :category="row.window.category"
              :label="shortCategory(row)"
            /><template v-if="limit(row)">
              {{ ' ' }}<span
                data-row-limit
                class="font-medium text-ink-muted"
              >{{ limit(row) }}</span>
            </template>
          </button>
        </li>
      </ol>
      <CandidateConditions
        v-if="selectedRow"
        :locale="locale"
        :candidate="selectedRow.window"
        :window-label="selectedRow.label"
      />
    </div>
  </div>
</template>
