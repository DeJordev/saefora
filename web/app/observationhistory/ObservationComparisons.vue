<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, type ComponentPublicInstance } from 'vue'

import { getObservationComparisons, type ObservationComparisonSeries } from '../../generated'
import type { Locale } from '../i18n/messages'
import ObservationChart from '../ui/ObservationChart.vue'
import UiButton from '../ui/UiButton.vue'
import UiDataTable, { type UiDataTableColumn } from '../ui/UiDataTable.vue'
import UiTabs from '../ui/UiTabs.vue'
import { seasonalBandFromMedians, type ObservationChartPoint, type ObservationSeasonalBand } from '../ui/observation-chart'
import { observationMessages } from './messages'

/** Loads the daily archive's comparisons independently from the hourly detail. */
const props = defineProps<{ stationId: number, date: string, locale: Locale }>()
const selectedParameter = defineModel<string>('parameter', { default: '' })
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
const chartSeries = computed(() => series.value.map(item => ({
  item,
  chart: comparisonChart(item),
  value: JSON.stringify([item.parameter, item.unit]),
})))
const tabs = computed(() => chartSeries.value.map(({ item, chart, value }) => ({
  value,
  label: series.value.some(other => other.parameter === item.parameter && other.unit !== item.unit)
    ? `${chart.title} (${item.unit})`
    : chart.title,
})))
const selectedSeries = ref('')
const activeSeries = computed({
  get: () => {
    const matches = chartSeries.value.filter(({ item }) => item.parameter === selectedParameter.value)
    return matches.find(({ value }) => value === selectedSeries.value)?.value
      ?? matches[0]?.value ?? chartSeries.value[0]?.value ?? ''
  },
  set: (value: string) => {
    const next = chartSeries.value.find(entry => entry.value === value)
    if (!next) return
    selectedSeries.value = value
    selectedParameter.value = next.item.parameter
  },
})

const tableColumns = computed<UiDataTableColumn<ReturnType<typeof yearRows>[number]>[]>(() => [
  { key: 'year', label: text.value.comparisons.year, rowHeader: true, sortable: true },
  { key: 'exact', label: text.value.comparisons.exact, numeric: true, sortable: true, sortValue: row => row.exactValue },
  { key: 'validDays', label: text.value.comparisons.validDays, numeric: true, sortable: true },
  { key: 'median', label: text.value.comparisons.annualMedian, numeric: true, sortable: true, sortValue: row => row.seasonalMedian },
])

function yearRows(item: ObservationComparisonSeries) {
  return item.years.map(year => ({
    year: year.year,
    exact: year.exactDate ? measure(year.exactValue, item.unit) : text.value.comparisons.noEquivalent,
    validDays: year.validDays,
    median: measure(year.seasonalMedian, item.unit),
    exactValue: year.exactDate ? year.exactValue : undefined,
    seasonalMedian: year.seasonalMedian,
  }))
}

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
    class="flex flex-col gap-5 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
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

    <UiTabs
      v-if="tabs.length"
      v-model="activeSeries"
      :items="tabs"
      :aria-label="text.parameterSelector"
    >
      <template
        v-for="{ item, chart, value } in chartSeries"
        :key="value"
        #[value]
      >
        <div class="flex min-w-0 flex-col gap-4">
          <ObservationChart
            :locale="locale"
            :title="chart.title"
            :unit="item.unit"
            :points="chart.points"
            :seasonal-band="chart.seasonalBand"
            :subtitle="text.comparisonChart"
          />
          <UiDataTable
            :caption="`${chart.title} (${item.unit})`"
            :columns="tableColumns"
            :rows="yearRows(item)"
            row-key="year"
            :locale="locale"
            :row-search-text="row => String(row.year)"
            searchable
            paginated
          />
          <p class="m-0 max-w-none text-sm text-ink-muted">
            {{ text.comparisons.contributingYears }}: <strong class="font-semibold text-ink tabular-nums">{{ item.contributingYears }}</strong>
            <template v-if="item.seasonalMedian !== undefined">
              · {{ text.comparisons.reference }}: <strong class="font-semibold text-ink tabular-nums">{{ measure(item.seasonalMedian, item.unit) }}</strong>
            </template>
          </p>
        </div>
      </template>
    </UiTabs>
  </section>
</template>
