<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

import { getObservationDay, listObservationStations, type ObservationDay, type ObservationStation } from '../../generated'
import type { Locale } from '../i18n/messages'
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

const rows = computed(() => Object.entries(text.value.fields).map(([parameter, label]) => {
  const measure = day.value?.measurements.find(item => item.parameter === parameter)
  const labelForQuality = measure?.quality === 5 ? text.value.interpolated : text.value.original
  const value = measure?.value
  return {
    parameter,
    label,
    value: value === undefined ? text.value.missing : `${new Intl.NumberFormat(props.locale).format(value)} ${measure?.unit}`,
    quality: value === undefined ? undefined : labelForQuality,
  }
}))
</script>

<template>
  <search v-if="stations.length">
    <form
      :action="path"
      method="get"
    >
      <label for="observation-station">{{ text.station }}</label>
      <select
        id="observation-station"
        v-model="station"
        name="station"
        required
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
      <label for="observation-date">{{ text.date }}</label>
      <input
        id="observation-date"
        v-model="date"
        name="date"
        type="date"
        required
      >
      <button type="submit">
        {{ text.submit }}
      </button>
    </form>
  </search>
  <p role="status">
    {{ status ? text[status] : '' }}
  </p>
  <section
    v-if="day"
    aria-labelledby="observation-result"
  >
    <h2 id="observation-result">
      {{ day.station.name }} · <time :datetime="day.date">{{ day.date }}</time>
    </h2>
    <dl v-if="day.measurements.length">
      <template
        v-for="row in rows"
        :key="row.parameter"
      >
        <dt>{{ row.label }}</dt>
        <dd>{{ row.value }}<span v-if="row.quality"> · {{ row.quality }}</span></dd>
      </template>
    </dl>
    <details v-if="day.coverage.length">
      <summary>{{ text.coverage }}</summary>
      <ul>
        <li
          v-for="range in day.coverage"
          :key="range.parameter"
        >
          {{ rows.find(row => row.parameter === range.parameter)?.label }} ·
          {{ range.firstDate }} – {{ range.lastDate }} · {{ text.days }} ({{ range.days }})
        </li>
      </ul>
    </details>
    <p><a :href="day.sourceUrl">{{ text.source }}</a> · <a :href="day.licenseUrl">CC BY-SA 4.0</a></p>
    <ObservationHours
      :key="day.station.id + ':' + day.date"
      :station-id="day.station.id"
      :date="day.date"
      :locale="locale"
    />
    <ObservationComparisons
      :key="'comparisons:' + day.station.id + ':' + day.date"
      :station-id="day.station.id"
      :date="day.date"
      :locale="locale"
    />
  </section>
</template>

<style scoped>
form {
  display: grid;
  gap: 0.5rem;
  max-inline-size: 26rem;
}

select, input, button {
  font: inherit;
  min-block-size: 3rem;
}

:focus-visible {
  outline: 2px solid currentColor;
  outline-offset: 2px;
}
</style>
