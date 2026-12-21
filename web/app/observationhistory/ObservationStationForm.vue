<script setup lang="ts">
/**
 * Station and date query for the archive. The searchable station field posts
 * its id through a hidden `station` input, and the date field stays within the
 * selected station's archived range. «Nearest station» asks the browser for the
 * position only after a click; the coordinate never leaves this component's
 * callback: it is neither stored nor sent, only used to pick a station id.
 */
import { LocateFixed, Search as SearchIcon } from 'lucide-vue-next'
import { computed, ref } from 'vue'

import type { ObservationStationInventoryItem } from '../../generated'
import type { Locale } from '../i18n/messages'
import UiButton from '../ui/UiButton.vue'
import UiCard from '../ui/UiCard.vue'
import UiCombobox from '../ui/UiCombobox.vue'
import { observationMessages } from './messages'
import { archivedDateFor, hasArchive, nearestArchivedStation, type ArchivedStation } from './station-selection'

const props = defineProps<{
  stations: readonly ObservationStationInventoryItem[]
  locale: Locale
  path: string
}>()
const emit = defineEmits<{
  nearest: [station: ArchivedStation]
  positionUnavailable: []
}>()
const station = defineModel<string>('station', { required: true })
const date = defineModel<string>('date', { required: true })

const text = computed(() => observationMessages[props.locale])
const locating = ref(false)
const options = computed(() => props.stations.map(item => ({ value: String(item.id), label: item.name })))
const selected = computed(() => props.stations.find(item => String(item.id) === station.value))
const withoutArchive = computed(() => selected.value !== undefined && !hasArchive(selected.value))
const hasAnyArchive = computed(() => props.stations.some(hasArchive))

function selectStation(value: string) {
  station.value = value
  const next = props.stations.find(item => String(item.id) === value)
  if (next) date.value = archivedDateFor(next, date.value)
}

function locate() {
  if (!hasAnyArchive.value || !navigator.geolocation) {
    emit('positionUnavailable')
    return
  }
  locating.value = true
  navigator.geolocation.getCurrentPosition(
    ({ coords }) => {
      locating.value = false
      const nearest = nearestArchivedStation({ latitude: coords.latitude, longitude: coords.longitude }, props.stations)
      if (nearest) emit('nearest', nearest)
      else emit('positionUnavailable')
    },
    () => {
      locating.value = false
      emit('positionUnavailable')
    },
    { enableHighAccuracy: false, maximumAge: 600_000, timeout: 15_000 },
  )
}
</script>

<template>
  <UiCard>
    <search>
      <form
        class="grid grid-cols-1 items-end gap-4 sm:grid-cols-2 lg:grid-cols-1"
        :action="path"
        method="get"
      >
        <div class="field m-0 sm:col-span-2 lg:col-span-1">
          <label
            for="observation-station"
            class="text-sm font-semibold text-ink"
          >{{ text.station }}</label>
          <UiCombobox
            id="observation-station"
            :model-value="station"
            :options="options"
            :locale="locale"
            :placeholder="text.select"
            @update:model-value="selectStation"
          />
          <input
            type="hidden"
            name="station"
            :value="station"
          >
          <p
            v-if="withoutArchive"
            class="m-0 text-sm font-medium text-ink"
          >
            {{ text.noArchive }}
          </p>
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
            :min="selected?.firstDate"
            :max="selected?.lastDate"
            :disabled="withoutArchive"
            class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-base tabular-nums text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus disabled:opacity-60"
          >
        </div>
        <UiButton
          type="submit"
          variant="primary"
          class="w-full"
          :disabled="!station || withoutArchive"
        >
          <SearchIcon
            class="size-4 shrink-0"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <span>{{ text.submit }}</span>
        </UiButton>
      </form>
      <div class="mt-4 flex flex-col gap-2 border-t border-border pt-4">
        <UiButton
          type="button"
          variant="secondary"
          class="w-full"
          :disabled="locating || !hasAnyArchive"
          @click="locate"
        >
          <LocateFixed
            class="size-4 shrink-0"
            :stroke-width="1.75"
            aria-hidden="true"
          />
          <span>{{ text.nearest }}</span>
        </UiButton>
        <p class="m-0 text-xs text-ink-muted">
          {{ text.nearestNote }}
        </p>
      </div>
    </search>
  </UiCard>
</template>
