<script setup lang="ts">
import { Clock, CloudRain, Thermometer, Wind } from 'lucide-vue-next'
import { computed } from 'vue'

import type { ObservationDay } from '../../generated'
import type { Locale } from '../i18n/messages'
import { formatCalendarDay, numberLocales } from '../i18n/numeric-format'
import UiDataTable, { type UiDataTableColumn } from '../ui/UiDataTable.vue'
import UiDisclosure from '../ui/UiDisclosure.vue'
import UiStatusBadge, { type BadgeTone } from '../ui/UiStatusBadge.vue'
import { observationMessages } from './messages'

/**
 * Daily summary of one station day: one card per published parameter, which
 * tells a measured zero, an interpolated value and a gap apart, followed by
 * the archive coverage and the source attribution.
 */
const props = defineProps<{ day: ObservationDay, locale: Locale }>()
const text = computed(() => observationMessages[props.locale])
const labels = computed<Partial<Record<string, string>>>(() => text.value.fields)

function parameterIcon(parameter: string) {
  if (parameter.startsWith('PP')) return CloudRain
  if (parameter.startsWith('VV')) return Wind
  return Thermometer
}

const rows = computed(() => Object.entries(text.value.fields).map(([parameter, label]) => {
  const measure = props.day.measurements.find(item => item.parameter === parameter)
  const isInterpolated = measure?.quality === 5
  const qualityTone: BadgeTone = isInterpolated ? 'warning' : 'favorable'
  const value = measure?.value
  return {
    parameter,
    label,
    value: value === undefined ? text.value.missing : `${new Intl.NumberFormat(props.locale).format(value)} ${measure?.unit}`,
    quality: value === undefined ? undefined : isInterpolated ? text.value.interpolated : text.value.original,
    qualityTone,
  }
}))

type CoverageRange = ObservationDay['coverage'][number]
const coverageRows = computed(() => {
  // Galician and Spanish only group from five digits unless told otherwise.
  const formatDays = new Intl.NumberFormat(numberLocales[props.locale], { useGrouping: 'always' })
  return props.day.coverage.map((range: CoverageRange) => ({
    range,
    parameter: range.parameter,
    label: labels.value[range.parameter] ?? range.parameter,
    firstDate: formatCalendarDay(range.firstDate, props.locale),
    lastDate: formatCalendarDay(range.lastDate, props.locale),
    days: formatDays.format(range.days),
  }))
})

type CoverageColumn = UiDataTableColumn<(typeof coverageRows.value)[number]>
const coverageColumns = computed<CoverageColumn[]>(() => [
  { key: 'label', label: text.value.variable, rowHeader: true, sortable: true },
  { key: 'firstDate', label: text.value.firstDate, numeric: true, sortable: true, sortValue: row => row.range.firstDate },
  { key: 'lastDate', label: text.value.lastDate, numeric: true, sortable: true, sortValue: row => row.range.lastDate },
  { key: 'days', label: text.value.days, numeric: true, sortable: true, sortValue: row => row.range.days },
])
</script>

<template>
  <section
    aria-labelledby="observation-result"
    class="flex flex-col gap-6"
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
      class="m-0 grid max-w-none grid-cols-1 gap-4 sm:grid-cols-2"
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
        <dd class="m-0 max-w-none flex flex-col gap-2.5">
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
      <UiDataTable
        :caption="text.coverage"
        hide-caption
        :columns="coverageColumns"
        :rows="coverageRows"
        row-key="parameter"
        :locale="locale"
      />
    </UiDisclosure>

    <p class="m-0 max-w-none text-sm text-ink-muted">
      <a :href="day.sourceUrl">{{ text.source }}</a> · <a :href="day.licenseUrl">CC BY-SA 4.0</a>
    </p>
  </section>
</template>
