<script setup lang="ts">
/**
 * The shown day of a route evaluation: a heading with its local date and its
 * candidate windows, each led by its times, category mark and principal limit
 * before the condition evidence. It only renders the rows its owner prepared;
 * a row key that changes remounts that row's closed disclosure.
 */
import { computed } from 'vue'

import type { CandidateWindow } from '../../generated/types.gen'
import CandidateConditions from '../hikingevaluation/CandidateConditions.vue'
import CategoryMark from '../hikingevaluation/CategoryMark.vue'
import { messages, type Locale } from '../i18n/messages'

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
  rows: CandidateRow[]
}>()

const text = computed(() => messages[props.locale].evaluation)
</script>

<template>
  <h3
    v-if="day"
    class="candidate-day-heading"
  >
    {{ day }}
  </h3>
  <ol
    v-if="rows.length > 0"
    class="candidate-windows"
    :aria-label="text.candidates"
  >
    <li
      v-for="row in rows"
      :key="row.key"
      class="candidate-window"
      :data-category="row.category"
    >
      <p class="candidate-window-summary">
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

<style>
@layer components {
  .candidate-day-heading {
    padding-block-start: var(--space-s);
    border-block-start: var(--border-thin) solid var(--color-rule);
  }

  .candidate-windows {
    padding: 0;
    list-style: none;
  }

  .candidate-window {
    padding-block: var(--space-s);
    border-block-end: var(--border-thin) solid var(--color-rule);
  }

  .candidate-window-summary {
    margin-block-end: var(--space-2xs);
    font-size: var(--font-size-h3);
    line-height: var(--line-height-heading);
  }

  .candidate-window .candidate-conditions {
    margin-block-end: 0;
  }
}
</style>
