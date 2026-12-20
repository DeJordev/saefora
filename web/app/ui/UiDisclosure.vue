<script setup lang="ts">
/**
 * Progressive-enhancement disclosure panel backed by native `<details>` and
 * `<summary>`, keeping content reachable without JavaScript.
 */
import { ChevronDown } from 'lucide-vue-next'

defineProps<{
  summary: string
  open?: boolean
}>()
</script>

<template>
  <details
    :open="open"
    class="group rounded-xl border border-border bg-surface"
  >
    <summary class="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 px-4 py-2.5 text-sm font-semibold text-secondary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus [&::-webkit-details-marker]:hidden">
      <span>{{ summary }}</span>
      <ChevronDown
        class="size-4 shrink-0 transition-transform duration-150 group-open:rotate-180"
        :stroke-width="1.75"
        aria-hidden="true"
      />
    </summary>
    <div class="flex flex-col gap-3 border-t border-border px-4 py-3 text-base text-ink">
      <slot />
    </div>
  </details>
</template>
