<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, type ComponentPublicInstance } from 'vue'

import { getObservationComparisons, type ObservationComparisonSeries } from '../../generated'
import type { Locale } from '../i18n/messages'
import ObservationChart from '../ui/ObservationChart.vue'
import UiButton from '../ui/UiButton.vue'
import { seasonalBandFromMedians, type ObservationChartPoint, type ObservationSeasonalBand } from '../ui/observation-chart'
import { observationMessages } from './messages'

/** Loads the daily archive's comparisons independently from the hourly detail. */
const props = defineProps<{ stationId: number, date: string, locale: Locale }>()
const emit = defineEmits<{ loaded: [series: ObservationComparisonSeries[]] }>()

const titleId = useId()
const title = useTemplateRef<HTMLHeadingElement>('title')
const retryButton = useTemplateRef<ComponentPublicInstance | HTMLButtonElement>('retryButton')
const controller = new AbortController()
const status = ref<'loading' | 'unavailable' | 'empty' | 'ready'>()
const retrying = ref(false)
const series = ref<ObservationComparisonSeries[]>([])
const text = computed(() => observationMessages[props.locale])
const labels = computed<Partial<Record<string, string>>>(() => text.value.fields)
const numbers = computed(() => new Intl.NumberFormat(props.locale))
const chartSeries = computed(() => series.value.map(item => ({ item, chart: comparisonChart(item) })))

function measure(value: number | undefined, unit: string) {
  return value === undefined ? text.value.missing : `${numbers.value.format(value)} ${unit}`
}

function comparisonChart(item: ObservationComparisonSeries): {
  title: string
  points: ObservationChartPoint[]
  seasonalBand?: ObservationSeasonalBand
} {
  const points: ObservationChartPoint[] = item.years.map(year => ({
    label: String(year.year),
    value: year.exactValue,
    kind: 'original',
  }))
  const seasonalBand = seasonalBandFromMedians(
    item.years.map(year => year.seasonalMedian),
    item.seasonalMedian,
  )
  return {
    title: labels.value[item.parameter] ?? item.parameter,
    points,
    seasonalBand,
  }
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
    const retryElement = retryButton.value instanceof HTMLElement ? retryButton.value : retryButton.value?.$el
    if (retryElement && document.activeElement === retryElement) title.value?.focus()
    series.value = result.data.series
    emit('loaded', series.value)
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
  <section
    :aria-labelledby="titleId"
    class="space-y-5 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
  >
    <h3
      :id="titleId"
      ref="title"
      tabindex="-1"
      class="m-0 font-heading text-xl font-semibold text-ink"
    >
      {{ text.comparisons.title }}
    </h3>
    <p
      role="status"
      :class="status === 'ready' ? 'visually-hidden' : 'm-0 text-sm text-ink-muted'"
    >
      {{ status ? text.comparisons[status] : '' }}
    </p>
    <UiButton
      v-if="status === 'unavailable' || retrying"
      ref="retryButton"
      type="button"
      variant="secondary"
      :disabled="retrying"
      @click="load"
    >
      {{ text.comparisons.retry }}
    </UiButton>
    <p
      v-if="series.length"
      class="m-0 max-w-none text-sm text-ink-muted"
    >
      {{ text.comparisons.window }}
      <template v-if="date.endsWith('-02-29')">
        {{ text.comparisons.leapWindow }}
      </template>
    </p>

    <div
      v-for="({ item, chart }, index) in chartSeries"
      :key="JSON.stringify([item.parameter, item.unit])"
      class="space-y-4 border-t border-border pt-4 first:border-t-0 first:pt-0"
    >
      <ObservationChart
        :locale="locale"
        :title="chart.title"
        :unit="item.unit"
        :points="chart.points"
        :seasonal-band="chart.seasonalBand"
        :subtitle="text.comparisonChart"
      />
      <div
        class="data-table m-0"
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
      <p class="m-0 max-w-none text-sm text-ink-muted">
        {{ text.comparisons.contributingYears }}: <strong class="font-semibold text-ink tabular-nums">{{ item.contributingYears }}</strong>
        <template v-if="item.seasonalMedian !== undefined">
          · {{ text.comparisons.reference }}: <strong class="font-semibold text-ink tabular-nums">{{ measure(item.seasonalMedian, item.unit) }}</strong>
        </template>
      </p>
    </div>
  </section>
</template>
