<script setup lang="ts">
/**
 * Header of the confirmed point: the geographic name it was confirmed from,
 * when there was one, and its coordinates rounded to four localized decimals.
 * The rounding is presentation only; provenance, links and requests keep the
 * full coordinate.
 */
import { computed } from 'vue'
import { MapPin } from 'lucide-vue-next'

import type { Coordinate } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { numberLocales } from '../i18n/numeric-format'
import { fill } from './consultation-status'
import { locationMessages } from './messages'

const props = withDefaults(defineProps<{ locale?: Locale, coordinate: Coordinate, name?: string }>(), {
  locale: 'gl', name: undefined,
})

const text = computed(() => {
  // `negative` keeps a value that rounds to zero from reading as "-0,0000".
  const axis = new Intl.NumberFormat(numberLocales[props.locale], {
    minimumFractionDigits: 4, maximumFractionDigits: 4, signDisplay: 'negative',
  })
  return fill(locationMessages[props.locale].consultation.confirmedPoint, {
    latitude: axis.format(props.coordinate.latitude),
    longitude: axis.format(props.coordinate.longitude),
  })
})
</script>

<template>
  <div class="flex items-start gap-3 rounded-2xl border border-border bg-surface p-4">
    <MapPin
      aria-hidden="true"
      class="mt-0.5 size-5 shrink-0 text-primary"
    />
    <div class="flex min-w-0 flex-col gap-1">
      <p
        v-if="name !== undefined"
        data-confirmed-name
        class="m-0 font-heading text-xl font-bold break-words text-ink"
      >
        {{ name }}
      </p>
      <p
        data-confirmed-point
        class="m-0 font-semibold text-ink tabular-nums"
      >
        {{ text }}
      </p>
    </div>
  </div>
</template>
