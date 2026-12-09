<script setup lang="ts">
/**
 * Surface container following the «Atlántico y Monte» card rules: a layered
 * surface with an optional header row (title, section icon and an aligned
 * action or badge) ruled off from the body. Interactive cards rise on hover
 * or keyboard focus; the motion is dropped under `prefers-reduced-motion`.
 * Card prose always fills the card: the editorial reading measure stops at
 * the `ui-card` boundary.
 */
import { computed } from 'vue'

export type CardVariant = 'default' | 'subtle' | 'interactive' | 'dashed'
export type CardTag = 'div' | 'article' | 'section' | 'aside'

const props = withDefaults(defineProps<{
  variant?: CardVariant
  as?: CardTag
}>(), {
  variant: 'default',
  as: 'div',
})

defineSlots<{
  header?: () => unknown
  default?: () => unknown
}>()

const variantClasses: Record<CardVariant, string> = {
  default: 'border-border bg-surface shadow-[var(--shadow-card)]',
  subtle: 'border-border bg-surface-subtle',
  interactive: 'border-border bg-surface shadow-[var(--shadow-card)] transition-[border-color,box-shadow,translate] duration-200 ease-out hover:-translate-y-0.5 hover:border-border-strong hover:shadow-[var(--shadow-card-raised)] focus-within:border-border-strong focus-within:shadow-[var(--shadow-card-raised)] motion-reduce:hover:translate-y-0',
  dashed: 'border-dashed border-eval-incomplete-border bg-surface',
}

const classes = computed(() => [
  'ui-card rounded-2xl border p-5 sm:p-6',
  variantClasses[props.variant],
])
</script>

<template>
  <component
    :is="as"
    :class="classes"
  >
    <div
      v-if="$slots.header"
      data-card-header
      class="mb-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-border pb-4"
    >
      <slot name="header" />
    </div>
    <slot />
  </component>
</template>
