<script setup lang="ts">
/**
 * A window or indicator category shown as icon, text and shape together, so
 * no category depends on colour alone: a filled circle for Favorable, a
 * half-filled diamond for Mixta, a crossed square for Desfavorable and a
 * dashed outline for an incomplete evaluation. The drawing is decorative;
 * the supplied label is the only accessible text and is shown unchanged.
 */
import type { WindowCategory } from '../../generated/types.gen'

defineProps<{
  category: WindowCategory
  /** The category's existing localized label. */
  label: string
}>()

const TONE_CLASSES: Record<WindowCategory, string> = {
  favorable: 'border-eval-favorable-border bg-eval-favorable-bg text-eval-favorable-fg',
  mixed: 'border-eval-mixed-border bg-eval-mixed-bg text-eval-mixed-fg',
  unfavorable: 'border-eval-unfavorable-border bg-eval-unfavorable-bg text-eval-unfavorable-fg',
  incomplete: 'border-dashed border-eval-incomplete-border bg-eval-incomplete-bg text-eval-incomplete-fg',
}
</script>

<template>
  <span
    class="category-mark inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-sm font-semibold leading-tight"
    :class="TONE_CLASSES[category]"
    :data-category="category"
  ><svg
    viewBox="0 0 16 16"
    class="size-3.5 shrink-0"
    aria-hidden="true"
    focusable="false"
    :data-shape="{ favorable: 'circle', mixed: 'diamond', unfavorable: 'crossed-square', incomplete: 'dashed-outline' }[category]"
  ><circle
    v-if="category === 'favorable'"
    cx="8"
    cy="8"
    r="6.5"
    fill="currentColor"
  /><template v-else-if="category === 'mixed'"><path
    d="M8 1.5 14.5 8 8 14.5Z"
    fill="currentColor"
  /><path
    d="M8 1.5 14.5 8 8 14.5 1.5 8Z"
    fill="none"
    stroke="currentColor"
    stroke-width="1.5"
    stroke-linejoin="round"
  /></template><template v-else-if="category === 'unfavorable'"><rect
    x="2"
    y="2"
    width="12"
    height="12"
    fill="none"
    stroke="currentColor"
    stroke-width="1.5"
  /><path
    d="M4.5 4.5 11.5 11.5M11.5 4.5 4.5 11.5"
    stroke="currentColor"
    stroke-width="1.75"
    stroke-linecap="round"
  /></template><circle
    v-else
    cx="8"
    cy="8"
    r="6"
    fill="none"
    stroke="currentColor"
    stroke-width="1.5"
    stroke-dasharray="3 2.2"
  /></svg><strong class="font-semibold">{{ label }}</strong></span>
</template>
