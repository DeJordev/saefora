<script setup lang="ts">
/**
 * Hairline-bordered surface container following the «Atlántico y Monte» card
 * elevation rules: flat by default with subtle elevation on interactive cards.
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

const variantClasses: Record<CardVariant, string> = {
  default: 'border-border bg-surface shadow-[var(--shadow-card)]',
  subtle: 'border-border bg-surface-subtle',
  interactive: 'border-border bg-surface shadow-[var(--shadow-card)] transition-colors duration-150 hover:border-border-strong',
  dashed: 'border-dashed border-eval-incomplete-border bg-surface',
}

const classes = computed(() => [
  'rounded-2xl border p-5 sm:p-6',
  variantClasses[props.variant],
])
</script>

<template>
  <component
    :is="as"
    :class="classes"
  >
    <slot />
  </component>
</template>
