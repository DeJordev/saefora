<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, type ComponentPublicInstance } from 'vue'

import { getObservationHours, type ObservationHourlyMeasurement, type ObservationHours } from '../../generated'
import type { Locale } from '../i18n/messages'
import ObservationChart from '../ui/ObservationChart.vue'
import UiButton from '../ui/UiButton.vue'
import UiDataTable, { type UiDataTableColumn } from '../ui/UiDataTable.vue'
import UiTabs from '../ui/UiTabs.vue'
import type { ObservationChartPoint, ObservationSeasonalBand } from '../ui/observation-chart'
import { observationMessages } from './messages'

/** Loads hourly detail independently so that failures leave the daily summary readable. */
const props = defineProps<{
  stationId: number
  date: string
  locale: Locale
  seasonalByParameter?: Partial<Record<string, ObservationSeasonalBand>>
}>()

const titleId = useId()
const title = useTemplateRef<HTMLHeadingElement>('title')
const retryButton = useTemplateRef<ComponentPublicInstance | HTMLButtonElement>('retryButton')
const controller = new AbortController()
const status = ref<'loading' | 'unavailable' | 'empty' | 'ready'>()
const retrying = ref(false)
const detail = ref<ObservationHours>()
const selectedParameter = defineModel<string>('parameter', { default: '' })

const text = computed(() => observationMessages[props.locale])
const columns = computed(() => text.value.fields)
const formatTime = computed(() => new Intl.DateTimeFormat(props.locale, {
  timeZone: 'Europe/Madrid',
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZoneName: 'shortOffset',
}))
const formatShortTime = computed(() => new Intl.DateTimeFormat(props.locale, {
  timeZone: 'Europe/Madrid',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
}))
const formatValue = computed(() => new Intl.NumberFormat(props.locale))

const measurementsBySlot = computed(() => new Map(
  (detail.value?.measurements ?? []).map((item) => {
    // The hourly gust uses a distinct archive code from the daily maximum gust.
    const parameter = item.parameter === 'VV_RACHA_10m' ? 'VV_MAX_10m' : item.parameter
    return [`${Date.parse(item.instant)}:${parameter}`, item]
  }),
))

const rows = computed(() => {
  if (!detail.value?.measurements.length) return []
  const midnight = Date.parse(props.date)
  return Array.from({ length: 24 }, (_, index) => {
    const instantMs = midnight + (index + 1) * 3_600_000
    return {
      instantMs,
      instant: new Date(instantMs).toISOString().replace('.000Z', 'Z'),
      label: formatTime.value.format(instantMs),
      shortTime: formatShortTime.value.format(instantMs),
      cells: Object.keys(columns.value).map(parameter => formatMeasure(measurementsBySlot.value.get(`${instantMs}:${parameter}`))),
    }
  })
})

type HourlyColumn = UiDataTableColumn<(typeof rows.value)[number]>
const tableColumns = computed<HourlyColumn[]>(() => [
  { key: 'label', label: text.value.hours.localTime, rowHeader: true, sortable: true, sortValue: row => row.instantMs },
  ...Object.entries(columns.value).map<HourlyColumn>(([key, label], index) => ({
    key, label, numeric: true, sortable: true,
    sortValue: row => row.cells[index]?.numericValue,
    searchValue: row => row.cells[index]?.value ?? '',
  })),
])

const chartParameters = computed(() => {
  if (rows.value.length === 0) return []
  return Object.entries(columns.value).flatMap(([parameter, label]) => {
    let unit = ''
    const points: ObservationChartPoint[] = rows.value.map((row) => {
      const measure = measurementsBySlot.value.get(`${row.instantMs}:${parameter}`)
      if (measure?.unit && !unit) unit = measure.unit
      const kind = measure?.quality === 1 ? 'original' : measure?.quality === 5 ? 'interpolated' : 'other'
      return { label: row.shortTime, value: measure?.value, kind }
    })
    const hasNumeric = points.some(point => point.value !== undefined && Number.isFinite(point.value))
    if (!hasNumeric) return []
    return [{ parameter, label, unit, points }]
  })
})

const activeParameter = computed({
  get: () => {
    if (chartParameters.value.some(entry => entry.parameter === selectedParameter.value)) {
      return selectedParameter.value
    }
    return chartParameters.value[0]?.parameter ?? ''
  },
  set: (value: string) => {
    selectedParameter.value = value
  },
})

const activeChart = computed(() => chartParameters.value.find(entry => entry.parameter === activeParameter.value))
const chartTabs = computed(() => chartParameters.value.map(entry => ({
  value: entry.parameter,
  label: entry.label,
})))

function formatMeasure(measure?: ObservationHourlyMeasurement) {
  if (!measure) return { value: text.value.missing, quality: undefined, numericValue: undefined }
  const quality = measure.quality
  const qualityLabels: Partial<Record<number, string>> = text.value.hours.quality
  const label = quality === 5 ? text.value.interpolated : qualityLabels[quality]
  return {
    value: measure.value === undefined ? text.value.missing : `${formatValue.value.format(measure.value)} ${measure.unit}`,
    numericValue: measure.value,
    // Valid originals (quality 1) are stated once above the table, not in every cell.
    quality: quality === 1 ? undefined : label ?? `${text.value.hours.qualityCode} ${quality}`,
  }
}

async function load() {
  if (status.value === 'loading') return
  retrying.value = status.value === 'unavailable'
  status.value = 'loading'
  try {
    const result = await getObservationHours({
      path: { stationId: props.stationId, date: props.date },
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(12_000)]),
    })
    // The parent has already opened a valid station day. A 400 here means the
    // archive has no daily measurements or existing hourly window to serve.
    if (result.response?.status !== 400 && !Array.isArray(result.data?.measurements)) {
      throw new Error('Hourly observations unavailable')
    }
    if (controller.signal.aborted) return
    const retryElement = retryButton.value instanceof HTMLElement ? retryButton.value : retryButton.value?.$el
    if (retryElement && document.activeElement === retryElement) title.value?.focus()
    detail.value = result.data
    status.value = result.data?.measurements.length ? 'ready' : 'empty'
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
    class="flex flex-col gap-4 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
  >
    <h3
      :id="titleId"
      ref="title"
      tabindex="-1"
      class="m-0 font-heading text-xl font-semibold text-ink"
    >
      {{ text.hours.title }}
    </h3>
    <p
      role="status"
      :class="status === 'ready' ? 'visually-hidden' : 'm-0 text-sm text-ink-muted'"
    >
      {{ status ? text.hours[status] : '' }}
    </p>
    <UiButton
      v-if="status === 'unavailable' || retrying"
      ref="retryButton"
      type="button"
      variant="secondary"
      :disabled="retrying"
      @click="load"
    >
      {{ text.hours.retry }}
    </UiButton>

    <div
      v-if="activeChart"
      class="min-w-0"
    >
      <UiTabs
        v-if="chartTabs.length >= 2"
        v-model="activeParameter"
        :items="chartTabs"
        :aria-label="text.parameterSelector"
      >
        <template
          v-for="entry in chartParameters"
          :key="entry.parameter"
          #[entry.parameter]
        >
          <ObservationChart
            :locale="locale"
            :title="entry.label"
            :unit="entry.unit"
            :points="entry.points"
            :seasonal-band="seasonalByParameter?.[entry.parameter]"
            :subtitle="text.hours.interval"
          />
        </template>
      </UiTabs>
      <ObservationChart
        v-else
        :locale="locale"
        :title="activeChart.label"
        :unit="activeChart.unit"
        :points="activeChart.points"
        :seasonal-band="seasonalByParameter?.[activeChart.parameter]"
        :subtitle="text.hours.interval"
      />
    </div>

    <p
      v-if="rows.length"
      class="m-0 max-w-none text-sm text-ink-muted"
    >
      {{ text.hours.originalUnlessStated }}
    </p>
    <UiDataTable
      v-if="rows.length"
      :caption="text.hours.interval"
      :columns="tableColumns"
      :rows="rows"
      row-key="instant"
      :locale="locale"
      searchable
      paginated
      sticky-header
    >
      <template #cell-label="{ row }">
        <time :datetime="row.instant">{{ row.label }}</time>
      </template>
      <template
        v-for="(parameter, index) in Object.keys(columns)"
        :key="parameter"
        #[`cell-${parameter}`]="{ row }"
      >
        {{ row.cells[index]?.value }}<span
          v-if="row.cells[index]?.quality"
          class="measure-quality"
        ><span class="visually-hidden"> · </span>{{ row.cells[index]?.quality }}</span>
      </template>
    </UiDataTable>
    <p
      v-if="detail"
      class="m-0 max-w-none text-sm text-ink-muted"
    >
      <a :href="detail.sourceUrl">{{ text.source }}</a> · <a :href="detail.licenseUrl">CC BY-SA 4.0</a>
    </p>
  </section>
</template>
