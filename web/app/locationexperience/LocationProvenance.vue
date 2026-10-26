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
  >
    <h3 id="provenance-heading">
      {{ text.heading }}
    </h3>
    <p data-provenance-selected>
      {{ located(text.selected, selected) }}
    </p>
    <p data-provenance-queried>
      {{ located(text.queried, point.forecastCoordinate) }}
    </p>
    <template v-if="point.effectivePoints.length > 0">
      <p id="provenance-effective">
        {{ text.effectiveLabel }}
      </p>
      <ul aria-labelledby="provenance-effective">
        <li
          v-for="effective in point.effectivePoints"
          :key="effective.variable"
        >
          {{ located(text.effective, effective.coordinate, text.variables[effective.variable]) }}
        </li>
      </ul>
    </template>
    <p v-else>
      {{ text.noEffective }}
    </p>
    <p>{{ text.grid }}</p>
    <p>{{ text.adjustment }}</p>
    <p>{{ text.interpretation }}</p>
  </section>
</template>
