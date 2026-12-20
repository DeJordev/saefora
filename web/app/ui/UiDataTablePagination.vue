<script setup lang="ts">
/**
 * Accessible pagination bar for `UiDataTable.vue`: announces the visible range,
 * lets the user pick the page size and navigates previous/next pages with
 * 44×44 px icon controls.
 */
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { useId } from 'vue'

import UiButton from './UiButton.vue'

defineProps<{
  page: number
  totalPages: number
  pageSize: number
  pageSizeOptions: readonly number[]
  showingText: string
  pageStatusText: string
  labels: {
    rowsPerPage: string
    previousPage: string
    nextPage: string
  }
}>()

const emit = defineEmits<{
  'update:pageSize': [value: number]
  'update:page': [value: number]
}>()

const pageSizeId = useId()

function onPageSizeChange(event: Event): void {
  const nextSize = Number((event.target as HTMLSelectElement).value)
  if (!Number.isFinite(nextSize) || nextSize < 1) return
  emit('update:pageSize', nextSize)
}
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <p
      role="status"
      aria-live="polite"
      class="m-0 text-sm text-ink-muted tabular-nums"
    >
      {{ showingText }}
    </p>
    <div class="flex flex-wrap items-center gap-3">
      <div class="flex items-center gap-2">
        <label
          :for="pageSizeId"
          class="text-sm text-ink-muted"
        >
          {{ labels.rowsPerPage }}
        </label>
        <select
          :id="pageSizeId"
          :value="pageSize"
          class="min-h-11 rounded-xl border border-border-strong bg-surface px-3 py-2 text-sm text-ink tabular-nums focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          @change="onPageSizeChange"
        >
          <option
            v-for="option in pageSizeOptions"
            :key="option"
            :value="option"
          >
            {{ option }}
          </option>
        </select>
      </div>
      <div class="flex items-center gap-2">
        <UiButton
          variant="icon"
          size="sm"
          :disabled="page <= 1"
          :aria-label="labels.previousPage"
          @click="emit('update:page', page - 1)"
        >
          <ChevronLeft
            aria-hidden="true"
            class="h-4 w-4"
          />
        </UiButton>
        <span class="text-sm text-ink-muted tabular-nums">{{ pageStatusText }}</span>
        <UiButton
          variant="icon"
          size="sm"
          :disabled="page >= totalPages"
          :aria-label="labels.nextPage"
          @click="emit('update:page', page + 1)"
        >
          <ChevronRight
            aria-hidden="true"
            class="h-4 w-4"
          />
        </UiButton>
      </div>
    </div>
  </div>
</template>
