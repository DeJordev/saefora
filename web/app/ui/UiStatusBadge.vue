<script setup lang="ts">
/**
 * Semantic badge pairing colour, geometric shape and text label for hiking
 * evaluation categories (`favorable`, `mixed`, `unfavorable`, `incomplete`) or
 * neutral/informational metadata chips.
 */
import { computed } from 'vue'

import type { WindowCategory } from '../../generated/types.gen'

export type BadgeTone = WindowCategory | 'neutral' | 'info' | 'warning'

const props = withDefaults(defineProps<{
  tone?: BadgeTone
  label: string
}>(), {
  tone: 'neutral',
})

const isEvaluation = computed(() =>
  props.tone === 'favorable'
  || props.tone === 'mixed'
  || props.tone === 'unfavorable'
  || props.tone === 'incomplete',
)

const toneClasses: Record<BadgeTone, string> = {
  favorable: 'border-eval-favorable-border bg-eval-favorable-bg text-eval-favorable-fg',
  mixed: 'border-eval-mixed-border bg-eval-mixed-bg text-eval-mixed-fg',
  unfavorable: 'border-eval-unfavorable-border bg-eval-unfavorable-bg text-eval-unfavorable-fg',
  incomplete: 'border-dashed border-eval-incomplete-border bg-eval-incomplete-bg text-eval-incomplete-fg',
  neutral: 'border-border bg-surface-subtle text-ink-muted',
  info: 'border-border bg-surface-subtle text-secondary',
  warning: 'border-eval-mixed-border bg-eval-mixed-bg text-eval-mixed-fg',
}

const shapeOf: Partial<Record<BadgeTone, string>> = {
  favorable: 'circle',
  mixed: 'diamond',
  unfavorable: 'crossed-square',
  incomplete: 'dashed-outline',
}
</script>

<template>
  <span
    class="inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-sm font-semibold leading-tight"
    :class="toneClasses[tone]"
    :data-tone="tone"
  >
    <svg
      v-if="isEvaluation"
      viewBox="0 0 16 16"
      class="size-3.5 shrink-0"
      aria-hidden="true"
      focusable="false"
      :data-shape="shapeOf[tone]"
    >
      <circle
        v-if="tone === 'favorable'"
        cx="8"
        cy="8"
        r="6.5"
        fill="currentColor"
      />
      <template v-else-if="tone === 'mixed'">
        <path
          d="M8 1.5 14.5 8 8 14.5Z"
          fill="currentColor"
        />
        <path
          d="M8 1.5 14.5 8 8 14.5 1.5 8Z"
          fill="none"
          stroke="currentColor"
          stroke-width="1.5"
          stroke-linejoin="round"
        />
      </template>
      <template v-else-if="tone === 'unfavorable'">
        <rect
          x="2"
          y="2"
          width="12"
          height="12"
          fill="none"
          stroke="currentColor"
          stroke-width="1.5"
        />
        <path
          d="M4.5 4.5 11.5 11.5M11.5 4.5 4.5 11.5"
          stroke="currentColor"
          stroke-width="1.75"
          stroke-linecap="round"
        />
      </template>
      <circle
        v-else
        cx="8"
        cy="8"
        r="6"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-dasharray="3 2.2"
      />
    </svg>
    <span>{{ label }}</span>
  </span>
</template>
