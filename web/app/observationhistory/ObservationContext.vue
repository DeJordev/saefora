<script setup lang="ts">
import { Search as SearchIcon } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, shallowRef, useId, watch } from 'vue'

import { listObservationStations, type Coordinate, type EvaluationPoint, type ObservationStationInventoryItem } from '../../generated'
import type { Locale } from '../i18n/messages'
import UiButton from '../ui/UiButton.vue'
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
    class="flex flex-col gap-4 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6"
  >
    <h2
      :id="id + '-title'"
      class="m-0 font-heading text-xl font-semibold text-ink"
    >
      {{ text.title }}
    </h2>
    <div
      v-if="points?.length"
      class="field m-0"
    >
      <label
        :for="id + '-point'"
        class="text-sm font-semibold text-ink"
      >{{ context.routePoint }}</label>
      <select
        :id="id + '-point'"
        v-model="order"
        class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-base text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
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
    <p
      v-if="point"
      class="m-0 text-sm font-medium tabular-nums text-ink-muted"
    >
      {{ routePoint ? context.point + ' ' + routePoint.order : context.location }} ({{ coordinates }})
    </p>
    <p
      role="status"
      :class="status ? 'm-0 rounded-xl border border-border bg-surface px-4 py-3 text-sm text-ink' : 'visually-hidden'"
    >
      {{ status }}
    </p>
    <form
      v-if="selected"
      class="grid grid-cols-1 items-end gap-4 sm:grid-cols-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]"
      :action="path"
      :aria-labelledby="id + '-title'"
      role="search"
      method="get"
    >
      <div class="field m-0">
        <label
          :for="id + '-station'"
          class="text-sm font-semibold text-ink"
        >{{ text.station }}</label>
        <select
          :id="id + '-station'"
          v-model="stationId"
          :aria-describedby="id + '-separation'"
          name="station"
          required
          class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-base text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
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
          class="m-0 text-xs tabular-nums text-ink-muted"
        >
          {{ context.distance }} {{ number.format(selected.distanceKm) }} km ·
          {{ context.altitudeDifference }} {{ number.format(selected.differenceMeters) }} m
        </p>
      </div>
      <div class="field m-0 self-start">
        <label
          :for="id + '-date'"
          class="text-sm font-semibold text-ink"
        >{{ text.date }}</label>
        <input
          :id="id + '-date'"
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
        class="w-full self-start sm:col-span-2 lg:col-span-1 lg:mt-6 lg:w-auto"
      >
        <SearchIcon
          class="size-4 shrink-0"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <span>{{ text.submit }}</span>
      </UiButton>
    </form>
    <p class="m-0">
      <a
        class="standalone-link font-medium"
        :href="path"
      >{{ context.direct }}</a>
    </p>
  </section>
</template>
