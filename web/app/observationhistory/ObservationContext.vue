<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, useId, watch } from 'vue'

import { listObservationStations, type Coordinate, type EvaluationPoint, type ObservationStationInventoryItem } from '../../generated'
import type { Locale } from '../i18n/messages'
import { observationMessages, observationPaths } from './messages'
import { eligibleStations } from './station-eligibility'

/** Prepares a station/date consultation from a route point or a confirmed location. */
const props = defineProps<{
  locale: Locale
  points?: readonly EvaluationPoint[]
  location?: Coordinate
}>()
const text = computed(() => observationMessages[props.locale])
const context = computed(() => text.value.context)
const path = computed(() => observationPaths[props.locale])
const id = useId()
const section = ref<HTMLElement>()
const order = ref('')
const stationId = ref('')
const date = ref('')
const inventory = shallowRef<ObservationStationInventoryItem[]>()
const load = ref<'idle' | 'loading' | 'failed'>('idle')
const controller = new AbortController()

const routePoint = computed(() => props.points?.find(point => String(point.order) === order.value))
const point = computed(() => routePoint.value ?? props.location)
const altitude = computed(() => routePoint.value?.altitudeMeters)
const matches = computed(() => {
  if (point.value === undefined || altitude.value === undefined || inventory.value === undefined) return []
  return eligibleStations({ ...point.value, altitudeMeters: altitude.value }, inventory.value)
})
const selected = computed(() => matches.value.find(item => String(item.station.id) === stationId.value))
const number = computed(() => new Intl.NumberFormat(props.locale, { maximumFractionDigits: 2 }))
const coordinates = computed(() => {
  if (point.value === undefined) return ''
  const format = new Intl.NumberFormat(props.locale, { maximumFractionDigits: 5 })
  return format.format(point.value.latitude) + ' / ' + format.format(point.value.longitude)
})
const status = computed(() => {
  if (point.value === undefined) return ''
  if (altitude.value === undefined) return context.value.noAltitude
  if (load.value === 'loading') return context.value.loading
  if (load.value === 'failed') return context.value.unavailable
  if (inventory.value !== undefined && matches.value.length === 0) return context.value.noEligible
  return ''
})

// A new point choice suggests the nearest station; re-delivering the same choice
// keeps the person's station while it stays eligible.
watch([matches, order], ([items, current], [, previous]) => {
  const kept = current === previous && items.some(item => String(item.station.id) === stationId.value)
  if (!kept) stationId.value = items[0] === undefined ? '' : String(items[0].station.id)
})
watch(altitude, value => {
  if (value !== undefined && inventory.value === undefined && load.value === 'idle') void loadInventory()
})
onBeforeUnmount(() => controller.abort())

defineExpose({ containsFocus: () => section.value?.contains(document.activeElement) === true })

async function loadInventory(): Promise<void> {
  load.value = 'loading'
  try {
    const result = await listObservationStations({ signal: AbortSignal.any([controller.signal, AbortSignal.timeout(12_000)]) })
    if (!Array.isArray(result.data)) {
      load.value = 'failed'
      return
    }
    inventory.value = result.data
    load.value = 'idle'
  } catch {
    load.value = 'failed'
  }
}
</script>

<template>
  <section
    ref="section"
    :aria-labelledby="id + '-title'"
  >
    <h2 :id="id + '-title'">
      {{ text.title }}
    </h2>
    <div v-if="points?.length">
      <label :for="id + '-point'">{{ context.routePoint }}</label>
      <select
        :id="id + '-point'"
        v-model="order"
      >
        <option value="">
          {{ context.choosePoint }}
        </option>
        <option
          v-for="item in points"
          :key="item.order"
          :value="String(item.order)"
        >
          {{ context.point }} {{ item.order }}
        </option>
      </select>
    </div>
    <p v-if="point">
      {{ routePoint ? context.point + ' ' + routePoint.order : context.location }} ({{ coordinates }})
    </p>
    <p role="status">
      {{ status }}
    </p>
    <form
      v-if="selected"
      :action="path"
      :aria-labelledby="id + '-title'"
      role="search"
      method="get"
    >
      <div>
        <label :for="id + '-station'">{{ text.station }}</label>
        <select
          :id="id + '-station'"
          v-model="stationId"
          :aria-describedby="id + '-separation'"
          name="station"
          required
        >
          <option
            v-for="{ station } in matches"
            :key="station.id"
            :value="String(station.id)"
          >
            {{ station.name }}
          </option>
        </select>
        <p
          :id="id + '-separation'"
          aria-live="polite"
        >
          {{ context.distance }} {{ number.format(selected.distanceKm) }} km ·
          {{ context.altitudeDifference }} {{ number.format(selected.differenceMeters) }} m
        </p>
      </div>
      <div>
        <label :for="id + '-date'">{{ text.date }}</label>
        <input
          :id="id + '-date'"
          v-model="date"
          name="date"
          type="date"
          required
        >
      </div>
      <button type="submit">
        {{ text.submit }}
      </button>
    </form>
    <p><a :href="path">{{ context.direct }}</a></p>
  </section>
</template>

<style scoped>
label {
  display: block;
}

form {
  display: grid;
  justify-items: start;
  gap: 0.75rem;
}

input,
select,
button {
  font: inherit;
  min-block-size: 3rem;
  max-inline-size: 100%;
}
</style>
