<script setup lang="ts">
import { Clock, CloudRain, Search as SearchIcon, Thermometer, Wind } from 'lucide-vue-next'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

import {
  getObservationDay,
  listObservationStations,
  type ObservationComparisonSeries,
  type ObservationDay,
  type ObservationStation,
} from '../../generated'
import type { Locale } from '../i18n/messages'
import UiButton from '../ui/UiButton.vue'
import UiCard from '../ui/UiCard.vue'
import UiDisclosure from '../ui/UiDisclosure.vue'
import UiStatusBadge, { type BadgeTone } from '../ui/UiStatusBadge.vue'
import { seasonalBandFromMedians, type ObservationSeasonalBand } from '../ui/observation-chart'
import { observationMessages } from './messages'
import ObservationComparisons from './ObservationComparisons.vue'
import ObservationHours from './ObservationHours.vue'

/** Reads the URL's station and date from the archive and renders the daily summary. */
const props = defineProps<{ locale: Locale, path: string }>()
const text = computed(() => observationMessages[props.locale])
const stations = ref<ObservationStation[]>([])
const station = ref('')
const date = ref('')
const day = ref<ObservationDay>()
const seasonalByParameter = ref<Partial<Record<string, ObservationSeasonalBand>>>({})
const status = ref<'loading' | 'unavailable' | 'noStations' | 'invalid' | 'empty' | undefined>('loading')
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
    await openSelectedDay()
  } catch {
    status.value = 'unavailable'
  }
})

async function openSelectedDay() {
  const query = new URLSearchParams(window.location.search)
  if (!query.has('station') && !query.has('date')) return
  station.value = query.get('station') ?? ''
  date.value = query.get('date') ?? ''
  if (!stations.value.some(item => String(item.id) === station.value) || !/^\d{4}-\d{2}-\d{2}$/.test(date.value)) {
    status.value = 'invalid'
    return
  }
  seasonalByParameter.value = {}
  status.value = 'loading'
  const result = await getObservationDay({
    path: { stationId: Number(station.value), date: date.value },
    signal: AbortSignal.any([controller.signal, AbortSignal.timeout(12_000)]),
  })
  if (!result.data) {
    status.value = result.response?.status === 400 ? 'invalid' : 'unavailable'
    return
  }
  day.value = result.data
  status.value = day.value.measurements.length === 0 ? 'empty' : undefined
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

function parameterIcon(parameter: string) {
  if (parameter.startsWith('PP')) return CloudRain
  if (parameter.startsWith('VV')) return Wind
  return Thermometer
}

const rows = computed(() => Object.entries(text.value.fields).map(([parameter, label]) => {
  const measure = day.value?.measurements.find(item => item.parameter === parameter)
  const isInterpolated = measure?.quality === 5
  const labelForQuality = isInterpolated ? text.value.interpolated : text.value.original
  const qualityTone: BadgeTone = isInterpolated ? 'warning' : 'favorable'
  const value = measure?.value
  return {
    parameter,
    label,
    value: value === undefined ? text.value.missing : `${new Intl.NumberFormat(props.locale).format(value)} ${measure?.unit}`,
    quality: value === undefined ? undefined : labelForQuality,
    qualityTone,
  }
}))
</script>

<template>
  <UiCard v-if="stations.length">
    <search>
      <form
        class="grid grid-cols-1 items-end gap-4 sm:grid-cols-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]"
        :action="path"
        method="get"
      >
        <div class="field m-0">
          <label
            for="observation-station"
            class="text-sm font-semibold text-ink"
          >{{ text.station }}</label>
          <select
            id="observation-station"
            v-model="station"
            name="station"
            required
            class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-base text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          >
            <option
              disabled
              value=""
            >
              {{ text.select }}
            </option>
            <option
              v-for="item in stations"
              :key="item.id"
              :value="String(item.id)"
            >
              {{ item.name }}
            </option>
          </select>
        </div>
        <div class="field m-0">
          <label
            for="observation-date"
            class="text-sm font-semibold text-ink"
          >{{ text.date }}</label>
          <input
            id="observation-date"
            v-model="date"
            name="date"
            type="date"
            required
            class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-base tabular-nums text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          >
        </div>
        <UiButton
          type="submit"
          variant="primary"
          class="w-full sm:col-span-2 lg:col-span-1 lg:w-auto"
        >
          <SearchIcon
            class="size-4 shrink-0"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <span>{{ text.submit }}</span>
        </UiButton>
      </form>
    </search>
  </UiCard>

  <p
    role="status"
    :class="status ? 'm-0 rounded-xl border border-border bg-surface-subtle px-4 py-3 text-sm font-medium text-ink' : 'visually-hidden'"
  >
    {{ status ? text[status] : '' }}
  </p>

  <section
    v-if="day"
    aria-labelledby="observation-result"
    class="space-y-6"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2
        id="observation-result"
        class="m-0 font-heading text-2xl font-bold tracking-tight text-ink"
      >
        {{ day.station.name }} · <time :datetime="day.date">{{ day.date }}</time>
      </h2>
      <span class="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs font-medium text-ink-muted">
        <Clock
          class="size-3.5 shrink-0"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <span>{{ text.utcNote }}</span>
      </span>
    </div>

    <dl
      v-if="day.measurements.length"
      class="m-0 grid max-w-none grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4"
    >
      <div
        v-for="row in rows"
        :key="row.parameter"
        class="flex flex-col justify-between gap-3 rounded-2xl border border-border bg-surface p-4 shadow-[var(--shadow-card)] sm:p-5"
      >
        <dt class="flex max-w-none items-center justify-between gap-2 text-sm font-medium text-ink-muted">
          <span>{{ row.label }}</span>
          <component
            :is="parameterIcon(row.parameter)"
            class="size-4 shrink-0 text-secondary"
            :stroke-width="1.75"
            aria-hidden="true"
          />
        </dt>
        <dd class="m-0 max-w-none space-y-2.5">
          <div class="text-2xl font-bold tracking-tight tabular-nums text-ink">
            {{ row.value }}
          </div>
          <div v-if="row.quality">
            <UiStatusBadge
              :tone="row.qualityTone"
              :label="row.quality"
            />
          </div>
        </dd>
      </div>
    </dl>

    <UiDisclosure
      v-if="day.coverage.length"
      :summary="text.coverage"
    >
      <ul class="m-0 space-y-1.5 pl-5 text-sm text-ink">
        <li
          v-for="range in day.coverage"
          :key="range.parameter"
          class="max-w-none tabular-nums"
        >
          {{ rows.find(row => row.parameter === range.parameter)?.label }} ·
          {{ range.firstDate }} – {{ range.lastDate }} · {{ text.days }} ({{ range.days }})
        </li>
      </ul>
    </UiDisclosure>

    <p class="m-0 max-w-none text-sm text-ink-muted">
      <a :href="day.sourceUrl">{{ text.source }}</a> · <a :href="day.licenseUrl">CC BY-SA 4.0</a>
    </p>

    <ObservationHours
      :key="day.station.id + ':' + day.date"
      :station-id="day.station.id"
      :date="day.date"
      :locale="locale"
      :seasonal-by-parameter="seasonalByParameter"
    />
    <ObservationComparisons
      :key="'comparisons:' + day.station.id + ':' + day.date"
      :station-id="day.station.id"
      :date="day.date"
      :locale="locale"
      @loaded="onComparisonsLoaded"
    />
  </section>
</template>
