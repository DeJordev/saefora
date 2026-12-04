<script setup lang="ts">
/**
 * Cohesive button and link-button primitive meeting the 44x44 px minimum
 * interactive target across primary, secondary, ghost and icon variants.
 */
import { computed } from 'vue'

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'icon'
export type ButtonSize = 'md' | 'sm'

const props = withDefaults(defineProps<{
  variant?: ButtonVariant
  size?: ButtonSize
  href?: string
  type?: 'button' | 'submit' | 'reset'
  disabled?: boolean
}>(), {
  variant: 'primary',
  size: 'md',
  href: undefined,
  type: 'button',
  disabled: false,
})

const variantClasses: Record<ButtonVariant, string> = {
  primary: 'border-primary bg-primary text-on-primary hover:opacity-95',
  secondary: 'border-border-strong bg-surface text-ink hover:bg-surface-subtle',
  ghost: 'border-transparent bg-transparent text-secondary hover:bg-surface-subtle',
  icon: 'border-border bg-surface text-ink hover:border-border-strong hover:bg-surface-subtle',
}

const sizeClasses = computed(() => {
  if (props.variant === 'icon') {
    return props.size === 'sm' ? 'min-h-11 min-w-11 p-2 rounded-full' : 'min-h-11 min-w-11 p-2.5 rounded-full'
  }
  return props.size === 'sm'
    ? 'min-h-11 px-3.5 py-2 text-sm rounded-full'
    : 'min-h-11 px-5 py-2.5 text-base rounded-full'
})

const classes = computed(() => [
  'inline-flex items-center justify-center gap-2 border font-semibold no-underline transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus',
  props.disabled ? 'cursor-not-allowed border-dashed opacity-70' : 'cursor-pointer',
  variantClasses[props.variant],
  sizeClasses.value,
])
</script>

<template>
  <a
    v-if="href"
    :href="disabled ? undefined : href"
    :aria-disabled="disabled ? 'true' : undefined"
    :class="classes"
  >
    <slot />
  </a>
  <button
    v-else
    :type="type"
    :disabled="disabled"
    :aria-disabled="disabled ? 'true' : undefined"
    :class="classes"
  >
    <slot />
  </button>
</template>
