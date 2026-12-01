<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef } from 'vue'

import { getObservationHours, type ObservationHourlyMeasurement, type ObservationHours } from '../../generated'
import type { Locale } from '../i18n/messages'
import { observationMessages } from './messages'

/** Loads hourly detail independently so that failures leave the daily summary readable. */
const props = defineProps<{ stationId: number, date: string, locale: Locale }>()
const titleId = useId()
const title = useTemplateRef<HTMLHeadingElement>('title')
const retryButton = useTemplateRef<HTMLButtonElement>('retryButton')
const controller = new AbortController()
const status = ref<'loading' | 'unavailable' | 'empty' | 'ready'>()
const retrying = ref(false)
const detail = ref<ObservationHours>()
const text = computed(() => observationMessages[props.locale])
const columns = computed(() => ({
  'TA_MIN_1.5m': text.value.fields['TA_MIN_1.5m'],
  'TA_MAX_1.5m': text.value.fields['TA_MAX_1.5m'],
  'PP_SUM_1.5m': text.value.fields['PP_SUM_1.5m'],
  'VV_RACHA_10m': text.value.fields['VV_MAX_10m'],
}))
const formatTime = computed(() => new Intl.DateTimeFormat(props.locale, {
  timeZone: 'Europe/Madrid',
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZoneName: 'shortOffset',
}))
const formatValue = computed(() => new Intl.NumberFormat(props.locale))
const rows = computed(() => {
  if (!detail.value?.measurements.length) return []
  const measurements = new Map(detail.value.measurements.map(item => [
    `${Date.parse(item.instant)}:${item.parameter}`, item,
  ]))
  const midnight = Date.parse(props.date)
  return Array.from({ length: 24 }, (_, index) => {
    const instant = midnight + (index + 1) * 3_600_000
    return {
      instant: new Date(instant).toISOString().replace('.000Z', 'Z'),
      label: formatTime.value.format(instant),
      cells: Object.keys(columns.value).map(parameter => formatMeasure(measurements.get(`${instant}:${parameter}`))),
    }
  })
})

function formatMeasure(measure?: ObservationHourlyMeasurement) {
  if (!measure) return { value: text.value.missing, quality: undefined }
  const quality = measure.quality
  const qualityLabels: Partial<Record<number, string>> = text.value.hours.quality
  const label = quality === 1 ? text.value.original : quality === 5 ? text.value.interpolated : qualityLabels[quality]
  return {
    value: measure.value === undefined ? text.value.missing : `${formatValue.value.format(measure.value)} ${measure.unit}`,
    quality: label ?? `${text.value.hours.qualityCode} ${quality}`,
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
    if (retryButton.value && document.activeElement === retryButton.value) title.value?.focus()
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
  <section :aria-labelledby="titleId">
    <h3
      :id="titleId"
      ref="title"
      tabindex="-1"
    >
      {{ text.hours.title }}
    </h3>
    <p
      role="status"
      :class="{ 'visually-hidden': status === 'ready' }"
    >
      {{ status ? text.hours[status] : '' }}
    </p>
    <button
      v-if="status === 'unavailable' || retrying"
      ref="retryButton"
      type="button"
      :aria-disabled="retrying"
      @click="load"
    >
      {{ text.hours.retry }}
    </button>
    <div
      v-if="rows.length"
      class="hourly-table"
      role="region"
      :aria-labelledby="titleId"
      tabindex="0"
    >
      <table>
        <caption>{{ text.hours.interval }}</caption>
        <thead>
          <tr>
            <th scope="col">
              {{ text.hours.localTime }}
            </th>
            <th
              v-for="(label, parameter) in columns"
              :key="parameter"
              scope="col"
            >
              {{ label }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in rows"
            :key="row.instant"
          >
            <th scope="row">
              <time :datetime="row.instant">{{ row.label }}</time>
            </th>
            <td
              v-for="(cell, index) in row.cells"
              :key="index"
            >
              {{ cell.value }}<span v-if="cell.quality"> · {{ cell.quality }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="detail">
      <a :href="detail.sourceUrl">{{ text.source }}</a> · <a :href="detail.licenseUrl">CC BY-SA 4.0</a>
    </p>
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

.hourly-table {
  overflow-x: auto;
}

table {
  inline-size: 100%;
  border-collapse: collapse;
  text-align: start;
}

caption {
  text-align: start;
}

th, td {
  border-bottom: 1px solid currentColor;
  padding: 0.5rem;
  text-align: start;
}

:focus-visible {
  outline: 2px solid currentColor;
  outline-offset: 2px;
}

button {
  font: inherit;
  min-block-size: 3rem;
}
</style>
