<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef } from 'vue'

import { getObservationComparisons, type ObservationComparisonSeries } from '../../generated'
import type { Locale } from '../i18n/messages'
import { observationMessages } from './messages'

/** Loads the daily archive's comparisons independently from the hourly detail. */
const props = defineProps<{ stationId: number, date: string, locale: Locale }>()
const titleId = useId()
const title = useTemplateRef<HTMLHeadingElement>('title')
const retryButton = useTemplateRef<HTMLButtonElement>('retryButton')
const controller = new AbortController()
const status = ref<'loading' | 'unavailable' | 'empty' | 'ready'>()
const retrying = ref(false)
const series = ref<ObservationComparisonSeries[]>([])
const text = computed(() => observationMessages[props.locale])
const labels = computed<Partial<Record<string, string>>>(() => text.value.fields)
const numbers = computed(() => new Intl.NumberFormat(props.locale))

function measure(value: number | undefined, unit: string) {
  return value === undefined ? text.value.missing : `${numbers.value.format(value)} ${unit}`
}

async function load() {
  if (status.value === 'loading') return
  retrying.value = status.value === 'unavailable'
  status.value = 'loading'
  try {
    const result = await getObservationComparisons({
      path: { stationId: props.stationId, date: props.date },
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(12_000)]),
    })
    if (!Array.isArray(result.data?.series)) throw new Error('Observation comparisons unavailable')
    if (controller.signal.aborted) return
    if (retryButton.value && document.activeElement === retryButton.value) title.value?.focus()
    series.value = result.data.series
    status.value = series.value.length ? 'ready' : 'empty'
  } catch {
    if (!controller.signal.aborted) status.value = 'unavailable'
  } finally {
    retrying.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => controller.abort())
</script>

<template>
  <section :aria-labelledby="titleId">
    <h3
      :id="titleId"
      ref="title"
      tabindex="-1"
    >
      {{ text.comparisons.title }}
    </h3>
    <p
      role="status"
      :class="{ 'visually-hidden': status === 'ready' }"
    >
      {{ status ? text.comparisons[status] : '' }}
    </p>
    <button
      v-if="status === 'unavailable' || retrying"
      ref="retryButton"
      type="button"
      :aria-disabled="retrying"
      @click="load"
    >
      {{ text.comparisons.retry }}
    </button>
    <p v-if="series.length">
      {{ text.comparisons.window }}
      <template v-if="date.endsWith('-02-29')">
        {{ text.comparisons.leapWindow }}
      </template>
    </p>
    <div
      v-for="(item, index) in series"
      :key="JSON.stringify([item.parameter, item.unit])"
      class="comparison-series"
    >
      <div
        class="comparison-table"
        role="region"
        :aria-labelledby="`${titleId}-${index}`"
        tabindex="0"
      >
        <table>
          <caption :id="`${titleId}-${index}`">
            {{ labels[item.parameter] ?? item.parameter }} ({{ item.unit }})
          </caption>
          <thead>
            <tr>
              <th scope="col">
                {{ text.comparisons.year }}
              </th>
              <th scope="col">
                {{ text.comparisons.exact }}
              </th>
              <th scope="col">
                {{ text.comparisons.validDays }}
              </th>
              <th scope="col">
                {{ text.comparisons.annualMedian }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="year in item.years"
              :key="year.year"
            >
              <th scope="row">
                {{ year.year }}
              </th>
              <td>{{ year.exactDate ? measure(year.exactValue, item.unit) : text.comparisons.noEquivalent }}</td>
              <td>{{ year.validDays }}</td>
              <td>{{ measure(year.seasonalMedian, item.unit) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p>
        {{ text.comparisons.contributingYears }}: {{ item.contributingYears }}
        <template v-if="item.seasonalMedian !== undefined">
          · {{ text.comparisons.reference }}: {{ measure(item.seasonalMedian, item.unit) }}
        </template>
      </p>
    </div>
  </section>
</template>

<style scoped>
.visually-hidden {
  position: absolute;
  inline-size: 1px;
  block-size: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.comparison-series {
  margin-block: 1rem;
}

.comparison-table {
  overflow-x: auto;
}

table {
  inline-size: 100%;
  border-collapse: collapse;
}

caption, th, td {
  padding: 0.5rem;
  text-align: start;
}

caption {
  font-weight: 600;
}

th, td {
  border-bottom: 1px solid currentColor;
}

:focus-visible {
  outline: 2px solid currentColor;
  outline-offset: 2px;
}
</style>
