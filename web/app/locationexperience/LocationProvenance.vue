<script setup lang="ts">
/**
 * Geographic provenance of an accepted location evaluation: the selected
 * coordinate, the normalized coordinate the forecast was queried at and each
 * variable's effective coordinate, as supplied and in supplied order. A
 * variable without an entry is not listed and no coordinate is derived,
 * compared or classified, so an adjusted point stays visible even outside
 * Galicia. The text explains the 500 m cell and that the forecast applies to
 * these coordinates, not to an area.
 *
 * The owner mounts it only for an accepted outcome that carries a point; it
 * performs no request and holds no state.
 */
import { computed } from 'vue'

import type { Coordinate, LocationForecastPoint } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { locationMessages } from './messages'

const props = defineProps<{
  locale: Locale
  selected: Coordinate
  point: LocationForecastPoint
}>()

const text = computed(() => locationMessages[props.locale].consultation.provenance)

// A function replacement keeps supplied text literal, whatever `$` patterns it holds.
function fill(template: string, values: Record<string, string>): string {
  return template.replace(/\{(\w+)\}/g, (placeholder, key: string) => values[key] ?? placeholder)
}

function located(template: string, coordinate: Coordinate, variable = ''): string {
  return fill(template, { variable, latitude: String(coordinate.latitude), longitude: String(coordinate.longitude) })
}
</script>

<template>
  <section
    aria-labelledby="provenance-heading"
    data-provenance
    class="space-y-2 rounded-xl border border-border bg-surface-subtle p-4 text-sm text-ink"
  >
    <h3
      id="provenance-heading"
      class="m-0 font-heading text-base font-semibold text-ink"
    >
      {{ text.heading }}
    </h3>
    <p
      data-provenance-selected
      class="m-0 tabular-nums"
    >
      {{ located(text.selected, selected) }}
    </p>
    <p
      data-provenance-queried
      class="m-0 tabular-nums"
    >
      {{ located(text.queried, point.forecastCoordinate) }}
    </p>
    <template v-if="point.effectivePoints.length > 0">
      <p
        id="provenance-effective"
        class="m-0 font-medium text-ink"
      >
        {{ text.effectiveLabel }}
      </p>
      <ul
        aria-labelledby="provenance-effective"
        class="m-0 list-disc space-y-1 pl-5 text-ink-muted tabular-nums"
      >
        <li
          v-for="effective in point.effectivePoints"
          :key="effective.variable"
        >
          {{ located(text.effective, effective.coordinate, text.variables[effective.variable]) }}
        </li>
      </ul>
    </template>
    <p
      v-else
      class="m-0 text-ink-muted"
    >
      {{ text.noEffective }}
    </p>
    <p class="m-0 text-xs text-ink-muted">
      {{ text.grid }}
    </p>
    <p class="m-0 text-xs text-ink-muted">
      {{ text.adjustment }}
    </p>
    <p class="m-0 text-xs text-ink-muted">
      {{ text.interpretation }}
    </p>
  </section>
</template>
