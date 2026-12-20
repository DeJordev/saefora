<script setup lang="ts">
/**
 * Geographic provenance of an accepted location evaluation: the selected
 * coordinate, the normalized coordinate the forecast was queried at and each
 * variable's effective coordinate, as supplied and in supplied order. A
 * variable without an entry is not listed and no coordinate is derived,
 * compared or classified, so an adjusted point stays visible even outside
 * Galicia. Coordinates are key-value pairs; a secondary disclosure explains
 * the 500 m cell and that the forecast applies to these coordinates, not to
 * an area.
 *
 * The owner mounts it only for an accepted outcome that carries a point; it
 * performs no request and holds no state.
 */
import { computed } from 'vue'

import type { Coordinate, LocationForecastPoint } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import UiDisclosure from '../ui/UiDisclosure.vue'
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

function located(coordinate: Coordinate): string {
  return fill(text.value.coordinate, { latitude: String(coordinate.latitude), longitude: String(coordinate.longitude) })
}
</script>

<template>
  <section
    aria-labelledby="provenance-heading"
    data-provenance
    class="flex flex-col gap-3 rounded-xl border border-border bg-surface-subtle p-4 text-sm text-ink"
  >
    <h3
      id="provenance-heading"
      class="m-0 font-heading text-base font-semibold text-ink"
    >
      {{ text.heading }}
    </h3>
    <dl class="provenance-pairs m-0 grid gap-x-4 gap-y-1.5 sm:grid-cols-[minmax(0,auto)_minmax(0,1fr)]">
      <div
        data-provenance-selected
        class="contents"
      >
        <dt class="font-medium text-ink-muted">
          {{ text.selected }}
        </dt>
        <dd class="m-0 font-semibold tabular-nums">
          {{ located(selected) }}
        </dd>
      </div>
      <div
        data-provenance-queried
        class="contents"
      >
        <dt class="font-medium text-ink-muted">
          {{ text.queried }}
        </dt>
        <dd class="m-0 font-semibold tabular-nums">
          {{ located(point.forecastCoordinate) }}
        </dd>
      </div>
    </dl>
    <template v-if="point.effectivePoints.length > 0">
      <h4
        id="provenance-effective"
        class="m-0 border-t border-border pt-3 text-sm font-semibold text-ink"
      >
        {{ text.effectiveLabel }}
      </h4>
      <dl
        aria-labelledby="provenance-effective"
        class="provenance-pairs m-0 grid gap-x-4 gap-y-1.5 sm:grid-cols-[minmax(0,auto)_minmax(0,1fr)]"
      >
        <div
          v-for="effective in point.effectivePoints"
          :key="effective.variable"
          data-provenance-effective
          class="contents"
        >
          <dt class="text-ink-muted">
            {{ text.variables[effective.variable] }}
          </dt>
          <dd class="m-0 tabular-nums">
            {{ located(effective.coordinate) }}
          </dd>
        </div>
      </dl>
    </template>
    <p
      v-else
      class="m-0 text-ink-muted"
    >
      {{ text.noEffective }}
    </p>
    <UiDisclosure :summary="text.notes">
      <div class="flex flex-col gap-2 text-sm text-ink-muted">
        <p class="m-0">
          {{ text.grid }}
        </p>
        <p class="m-0">
          {{ text.adjustment }}
        </p>
        <p class="m-0">
          {{ text.interpretation }}
        </p>
      </div>
    </UiDisclosure>
  </section>
</template>
