<script setup lang="ts">
/**
 * Master-Detail view of the candidate windows of one shown day, shared by
 * route and location evaluations. The interactive WindowTimeline and a
 * compact list with one line per window (local times without date or offset,
 * category mark and principal limit when supplied; offsets only on a day
 * with two) select the single window detailed by CandidateConditions.
 *
 * Contiguous runs of two or more dark windows (`daylight = unfavorable`) start
 * collapsed into a toggleable group in both the timeline and the list, unless
 * they contain the active selection or cover the entire shown day.
 *
 * Rows come prepared by the owner in start order. A new set of rows keeps a
 * selection still shown and otherwise selects the first favourable window, or
 * the first window of the day; rendered on the server, the initial window's
 * evidence and the list stay readable without JavaScript. Selecting performs
 * no request.
 */
import { computed, ref, watch } from 'vue'
import { ChevronDown, ChevronUp } from 'lucide-vue-next'

import type { WindowCategory } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import WindowTimeline from '../ui/WindowTimeline.vue'
import type { WindowTimelineItem } from '../ui/window-timeline'
import CandidateConditions from './CandidateConditions.vue'
import CategoryMark from './CategoryMark.vue'
import { compactTime, reconcileSelection, type CandidateRow } from './candidate-row'
import {
  groupNightRows,
  initialExpandedNightGroups,
  nightGroupForSelection,
  type NightGroupEntry,
} from './night-groups'

const props = defineProps<{
  locale: Locale
  rows: readonly CandidateRow[]
  /** Formatted evaluated duration for one window (e.g. "5 h"). */
  durationLabel?: string
}>()

const text = computed(() => messages[props.locale].evaluation)
const entries = computed(() => groupNightRows(props.rows))
const selectedKey = ref<string>()
const expandedGroups = ref<Set<string>>(new Set())
const selectedRow = computed(() => props.rows.find((row) => row.key === selectedKey.value))

// Pre-flush, so a replaced day never renders the detail of a stale selection.
watch(() => props.rows, (rows) => {
  const nextSelection = reconcileSelection(rows, selectedKey.value)
  selectedKey.value = nextSelection
  expandedGroups.value = initialExpandedNightGroups(groupNightRows(rows), nextSelection)
}, { immediate: true })

watch(selectedKey, (key) => {
  const groupId = nightGroupForSelection(entries.value, key)
  if (groupId !== undefined && !expandedGroups.value.has(groupId)) {
    const next = new Set(expandedGroups.value)
    next.add(groupId)
    expandedGroups.value = next
  }
})

function toggleGroup(id: string): void {
  const next = new Set(expandedGroups.value)
  if (next.has(id)) {
    next.delete(id)
  }
  else {
    next.add(id)
  }
  expandedGroups.value = next
}

// The incomplete label explains itself after a colon; one line keeps the name.
const shortCategoryLabel = (category: WindowCategory) => text.value.categories[category].split(':')[0]!
const shortCategory = (row: CandidateRow) => shortCategoryLabel(row.window.category)
const groupLabel = (group: NightGroupEntry) => text.value.nightGroup.label.replace('{count}', String(group.rows.length))

function toTimelineItem(row: CandidateRow): WindowTimelineItem {
  return {
    key: row.key,
    startInstant: row.window.start,
    endInstant: row.window.end,
    category: row.window.category,
    categoryLabel: shortCategory(row),
  }
}

const timelineItems = computed<WindowTimelineItem[]>(() => entries.value.flatMap((entry) => {
  if (entry.kind === 'row') {
    return [toTimelineItem(entry.row)]
  }
  if (expandedGroups.value.has(entry.id)) {
    return entry.rows.map(toTimelineItem)
  }
  return [{
    key: entry.id,
    startInstant: entry.start.instant,
    endInstant: entry.end.instant,
    category: 'unfavorable' as const,
    categoryLabel: shortCategoryLabel('unfavorable'),
    group: {
      id: entry.id,
      count: entry.rows.length,
      label: groupLabel(entry),
      actionLabel: text.value.nightGroup.show,
    },
  }]
}))

function limit(row: CandidateRow): string | undefined {
  const indicator = row.window.limitingCondition?.indicator
  return indicator === undefined ? undefined : `${text.value.limitingCondition}: ${text.value.conditions[indicator]}`
}
</script>

<template>
  <div
    v-if="rows.length > 0"
    data-candidate-master-detail
    class="flex flex-col gap-4"
  >
    <WindowTimeline
      :locale="locale"
      :items="timelineItems"
      :duration-label="durationLabel"
      :selected-key="selectedKey"
      @select="selectedKey = $event"
      @toggle-group="toggleGroup"
    />
    <div class="grid grid-cols-[minmax(0,1fr)] gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] lg:items-start">
      <ol
        class="candidate-windows m-0 flex list-none flex-col gap-2 p-0"
        :aria-label="text.candidates"
      >
        <template
          v-for="entry in entries"
          :key="entry.kind === 'row' ? entry.row.key : entry.id"
        >
          <li
            v-if="entry.kind === 'row'"
            class="candidate-window max-w-none"
            :data-category="entry.row.window.category"
          >
            <button
              type="button"
              data-candidate-row
              :aria-pressed="entry.row.key === selectedKey"
              class="flex min-h-11 w-full flex-wrap items-center gap-x-2 gap-y-1 rounded-xl border border-border bg-surface px-3.5 py-2 text-start text-sm font-semibold text-ink tabular-nums transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-pressed:border-ink aria-pressed:bg-surface-subtle motion-reduce:transition-none"
              @click="selectedKey = entry.row.key"
            >
              <span><time :datetime="entry.row.window.start">{{ compactTime(entry.row.start, rows) }}</time>–<time :datetime="entry.row.window.end">{{ compactTime(entry.row.end, rows) }}</time><template v-if="entry.row.endsOnLaterDate">
                {{ ' ' }}<span class="font-medium text-ink-muted">{{ text.nextDay }}</span>
              </template></span>{{ ' ' }}<CategoryMark
                :category="entry.row.window.category"
                :label="shortCategory(entry.row)"
              /><template v-if="limit(entry.row)">
                {{ ' ' }}<span
                  data-row-limit
                  class="font-medium text-ink-muted"
                >{{ limit(entry.row) }}</span>
              </template>
            </button>
          </li>
          <template v-else>
            <li
              :data-night-group="expandedGroups.has(entry.id) ? undefined : ''"
              :data-night-group-header="expandedGroups.has(entry.id) ? '' : undefined"
              class="candidate-window max-w-none"
            >
              <button
                type="button"
                data-night-group-toggle
                :aria-expanded="expandedGroups.has(entry.id)"
                class="flex min-h-11 w-full flex-wrap items-center justify-between gap-2 rounded-xl border border-dashed border-border-strong bg-surface-subtle px-3.5 py-2 text-start text-sm font-semibold text-ink tabular-nums transition-colors hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus motion-reduce:transition-none"
                @click="toggleGroup(entry.id)"
              >
                <span class="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span>{{ groupLabel(entry) }}</span>
                  <span class="font-medium text-ink-muted"><time :datetime="entry.start.instant">{{ compactTime(entry.start, rows) }}</time>–<time :datetime="entry.end.instant">{{ compactTime(entry.end, rows) }}</time><template v-if="entry.endsOnLaterDate">
                    {{ ' ' }}{{ text.nextDay }}
                  </template></span>
                  <CategoryMark
                    category="unfavorable"
                    :label="shortCategoryLabel('unfavorable')"
                  />
                </span>
                <span class="inline-flex items-center gap-1 text-xs font-semibold text-secondary">
                  {{ expandedGroups.has(entry.id) ? text.nightGroup.hide : text.nightGroup.show }}
                  <ChevronUp
                    v-if="expandedGroups.has(entry.id)"
                    class="size-4 shrink-0"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                  <ChevronDown
                    v-else
                    class="size-4 shrink-0"
                    :stroke-width="1.75"
                    aria-hidden="true"
                  />
                </span>
              </button>
            </li>
            <template v-if="expandedGroups.has(entry.id)">
              <li
                v-for="row in entry.rows"
                :key="row.key"
                class="candidate-window max-w-none ps-3"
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
            </template>
          </template>
        </template>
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
