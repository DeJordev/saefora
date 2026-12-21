<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

import {
  getObservationDay,
  listObservationStations,
  type ObservationComparisonSeries,
  type ObservationDay,
  type ObservationStationInventoryItem,
} from '../../generated'
import type { Locale } from '../i18n/messages'
import UiTabs from '../ui/UiTabs.vue'
import { seasonalBandFromMedians, type ObservationSeasonalBand } from '../ui/observation-chart'
import { observationMessages } from './messages'
import ObservationComparisons from './ObservationComparisons.vue'
import ObservationDaySummary from './ObservationDaySummary.vue'
import ObservationHours from './ObservationHours.vue'
import ObservationStationForm from './ObservationStationForm.vue'
import { defaultArchivedStation, hasArchive, type ArchivedStation } from './station-selection'

/**
 * Opens the archive day named by the URL's station and date; without them it
 * preloads a representative station on its last archived date, leaving the
 * address unchanged. Hourly detail and comparisons load beside the summary.
 */
const props = defineProps<{ locale: Locale, path: string }>()
const text = computed(() => observationMessages[props.locale])
const stations = ref<ObservationStationInventoryItem[]>([])
const station = ref('')
const date = ref('')
const day = ref<ObservationDay>()
const selectedParameter = ref('TA_MIN_1.5m')
const detailViews = computed(() => [
  { value: 'hours', label: text.value.hours.title },
  { value: 'comparisons', label: text.value.comparisons.title },
])
const seasonalByParameter = ref<Partial<Record<string, ObservationSeasonalBand>>>({})
type Status = 'loading' | 'unavailable' | 'noStations' | 'invalid' | 'empty' | 'positionUnavailable'
const status = ref<Status | undefined>('loading')
const controller = new AbortController()

onBeforeUnmount(() => controller.abort())
onMounted(async () => {
  try {
    const inventory = await listObservationStations({ signal: AbortSignal.any([controller.signal, AbortSignal.timeout(12_000)]) })
    if (!Array.isArray(inventory.data)) {
      status.value = 'unavailable'
      return
    }
    stations.value = inventory.data
    status.value = stations.value.length === 0 ? 'noStations' : undefined
    await openInitialDay()
  } catch {
    status.value = 'unavailable'
  }
})

async function openInitialDay() {
  const query = new URLSearchParams(window.location.search)
  if (!query.has('station') && !query.has('date')) {
    const preload = defaultArchivedStation(stations.value)
    if (preload) await openArchivedDay(preload)
    return
  }
  station.value = query.get('station') ?? ''
  date.value = query.get('date') ?? ''
  const selected = stations.value.find(item => String(item.id) === station.value)
  if (!selected || !/^\d{4}-\d{2}-\d{2}$/.test(date.value)) {
    status.value = 'invalid'
    return
  }
  // The form explains that this station has nothing archived to open.
  if (hasArchive(selected)) await loadDay()
}

async function openArchivedDay(selected: ArchivedStation) {
  station.value = String(selected.id)
  date.value = selected.lastDate
  await loadDay()
}

// Only the latest requested day may replace the summary: a slow preload must
// not overwrite the nearest station chosen meanwhile.
let latestDayRequest = 0

async function loadDay() {
  const request = ++latestDayRequest
  status.value = 'loading'
  try {
    const result = await getObservationDay({
      path: { stationId: Number(station.value), date: date.value },
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(12_000)]),
    })
    if (request !== latestDayRequest) return
    if (!result.data) {
      status.value = result.response?.status === 400 ? 'invalid' : 'unavailable'
      return
    }
    if (day.value?.station.id !== result.data.station.id || day.value?.date !== result.data.date) {
      selectedParameter.value = 'TA_MIN_1.5m'
      seasonalByParameter.value = {}
    }
    day.value = result.data
    status.value = day.value.measurements.length === 0 ? 'empty' : undefined
  } catch {
    if (!controller.signal.aborted && request === latestDayRequest) status.value = 'unavailable'
  }
}

// Daily 24 h precipitation totals are not scale-comparable to 1 h readings.
const hourlyComparableParameters = new Set(['TA_MIN_1.5m', 'TA_MAX_1.5m'])

function onComparisonsLoaded(series: ObservationComparisonSeries[]) {
  const bands: Partial<Record<string, ObservationSeasonalBand>> = {}
  for (const item of series) {
    if (!hourlyComparableParameters.has(item.parameter)) continue
    const band = seasonalBandFromMedians(
      item.years.map(year => year.seasonalMedian),
      item.seasonalMedian,
    )
    if (band) bands[item.parameter] = band
  }
  seasonalByParameter.value = bands
}
</script>

<template>
  <div
    :class="[
      'grid grid-cols-1 gap-6 lg:items-start',
      day ? 'lg:grid-cols-[minmax(0,26rem)_minmax(0,1fr)]' : '',
    ]"
  >
    <div class="flex min-w-0 flex-col gap-6">
      <ObservationStationForm
        v-if="stations.length"
        v-model:station="station"
        v-model:date="date"
        :stations="stations"
        :locale="locale"
        :path="path"
        @nearest="openArchivedDay"
        @position-unavailable="status = 'positionUnavailable'"
      />

      <p
        role="status"
        :class="status ? 'm-0 rounded-xl border border-border bg-surface-subtle px-4 py-3 text-sm font-medium text-ink' : 'visually-hidden'"
      >
        {{ status ? text[status] : '' }}
      </p>

      <ObservationDaySummary
        v-if="day"
        :day="day"
        :locale="locale"
      />
    </div>

    <UiTabs
      v-if="day"
      :key="day.station.id + ':' + day.date"
      class="min-w-0"
      :items="detailViews"
      :aria-label="text.detailViews"
      keep-panels-mounted
    >
      <template #hours>
        <ObservationHours
          v-model:parameter="selectedParameter"
          :station-id="day.station.id"
          :date="day.date"
          :locale="locale"
          :seasonal-by-parameter="seasonalByParameter"
        />
      </template>
      <template #comparisons>
        <ObservationComparisons
          v-model:parameter="selectedParameter"
          :station-id="day.station.id"
          :date="day.date"
          :locale="locale"
          @loaded="onComparisonsLoaded"
        />
      </template>
    </UiTabs>
  </div>
</template>
