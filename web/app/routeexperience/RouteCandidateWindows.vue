<script setup lang="ts">
/**
 * The shown day of a route evaluation: a heading with its local date and UTC
 * offset, stated once, then the Master-Detail view of its candidate windows
 * (CandidateMasterDetail.vue). It only renders the rows its owner prepared; a
 * row key that changes starts a new selection.
 */
import { computed } from 'vue'

import CandidateMasterDetail from '../hikingevaluation/CandidateMasterDetail.vue'
import { dayZone, type CandidateRow } from '../hikingevaluation/candidate-row'
import type { Locale } from '../i18n/messages'

const props = defineProps<{
  locale: Locale
  /** Local date of the shown day; without it no heading is shown. */
  day?: string
  /** Formatted evaluated duration for one window (e.g. "5 h"). */
  durationLabel?: string
  rows: CandidateRow[]
}>()

const zone = computed(() => dayZone(props.rows))
</script>

<template>
  <h3
    v-if="day"
    class="candidate-day-heading m-0 hidden border-t border-border pt-4 font-heading text-xl font-semibold text-ink print:block"
  >
    {{ day }}<span
      v-if="zone"
      class="font-body text-base font-medium text-ink-muted tabular-nums"
    > ({{ zone }})</span>
  </h3>
  <CandidateMasterDetail
    :locale="locale"
    :rows="rows"
    :duration-label="durationLabel"
  />
</template>
