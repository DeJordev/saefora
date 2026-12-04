<script setup lang="ts">
/**
 * Accessible text, search or numeric coordinate field adhering to the 44 px
 * minimum target height and optional tabular numeral alignment.
 */
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  modelValue?: string
  id?: string
  type?: string
  placeholder?: string
  tabular?: boolean
  invalid?: boolean
  autocomplete?: string
  inputmode?: 'none' | 'text' | 'tel' | 'url' | 'email' | 'numeric' | 'decimal' | 'search'
}>(), {
  modelValue: '',
  id: undefined,
  type: 'text',
  placeholder: undefined,
  tabular: false,
  invalid: false,
  autocomplete: undefined,
  inputmode: undefined,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const classes = computed(() => [
  'min-h-11 w-full rounded-xl border bg-surface px-3.5 py-2 text-base text-ink placeholder:text-ink-muted transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus',
  props.invalid ? 'border-eval-unfavorable-border' : 'border-border-strong',
  props.tabular ? 'tabular-nums' : '',
])

function onInput(event: Event): void {
  const target = event.target as HTMLInputElement
  emit('update:modelValue', target.value)
}
</script>

<template>
  <input
    :id="id"
    :type="type"
    :value="modelValue"
    :placeholder="placeholder"
    :autocomplete="autocomplete"
    :inputmode="inputmode"
    :aria-invalid="invalid ? 'true' : undefined"
    :class="classes"
    @input="onInput"
  >
</template>
