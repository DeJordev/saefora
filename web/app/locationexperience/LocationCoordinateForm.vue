<script setup lang="ts">
/**
 * Presentational coordinate and window-duration form for point consultation.
 * Draft values, validation errors, input refs and submission authority stay
 * with the owning consultation state.
 */
import { computed } from 'vue'

import type { LocationDurationHours } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { fill } from './consultation-status'
import type { CoordinateAxis, CoordinateFieldError } from './coordinate-input'
import { locationMessages } from './messages'
import { COORDINATE_AXES } from './useLocationCoordinateEntry'

const props = defineProps<{
  locale: Locale
  drafts: Readonly<Record<CoordinateAxis, string>>
  fieldErrors: Readonly<Partial<Record<CoordinateAxis, CoordinateFieldError>>>
  durationHours: LocationDurationHours
  durations: readonly LocationDurationHours[]
  bindInput: (axis: CoordinateAxis) => (element: unknown) => void
  describedBy: (axis: CoordinateAxis) => string
}>()

const emit = defineEmits<{
  submit: []
  updateDraft: [axis: CoordinateAxis, value: string]
  changeDuration: [event: Event]
}>()

const text = computed(() => locationMessages[props.locale].consultation)

function onDraftInput(axis: CoordinateAxis, event: Event): void {
  emit('updateDraft', axis, (event.target as HTMLInputElement).value)
}
</script>

<template>
  <form
    novalidate
    data-coordinate-form
    class="space-y-5 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
    @submit.prevent="emit('submit')"
  >
    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      <div
        v-for="axis in COORDINATE_AXES"
        :key="axis"
        class="field m-0 gap-1.5"
      >
        <label
          :for="`location-${axis}`"
          class="text-sm font-semibold text-ink"
        >{{ text[axis].label }}</label>
        <input
          :id="`location-${axis}`"
          :ref="bindInput(axis)"
          :value="drafts[axis]"
          type="text"
          inputmode="decimal"
          autocomplete="off"
          spellcheck="false"
          class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-base text-ink tabular-nums placeholder:text-ink-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-[invalid=true]:border-danger"
          :aria-invalid="fieldErrors[axis] === undefined ? undefined : 'true'"
          :aria-describedby="describedBy(axis)"
          @input="onDraftInput(axis, $event)"
        >
        <p
          :id="`location-${axis}-hint`"
          class="m-0 text-xs text-ink-muted"
        >
          {{ text[axis].hint }}
        </p>
        <p
          v-if="fieldErrors[axis] !== undefined"
          :id="`location-${axis}-error`"
          class="m-0 text-xs font-semibold text-danger"
        >
          {{ text.fieldErrors[axis][fieldErrors[axis]!] }}
        </p>
      </div>
      <div class="field m-0 gap-1.5">
        <label
          for="location-duration"
          class="text-sm font-semibold text-ink"
        >{{ text.duration.label }}</label>
        <select
          id="location-duration"
          :value="durationHours"
          class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-sm font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          @change="emit('changeDuration', $event)"
        >
          <option
            v-for="offered in durations"
            :key="offered"
            :value="offered"
          >
            {{ fill(text.duration.option, { hours: String(offered) }) }}
          </option>
        </select>
      </div>
    </div>
    <button
      type="submit"
      class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
    >
      {{ text.confirm }}
    </button>
  </form>
</template>
