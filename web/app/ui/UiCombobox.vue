<script setup lang="ts">
/**
 * Searchable single-choice field built on Reka UI `Combobox`: typing filters
 * the options in real time, arrow keys move the highlight, `Enter` confirms
 * and `Escape` closes without changing the value. The input shows the label
 * of the selected option; pair it with a `<label for>` matching `id`.
 */
import { computed } from 'vue'
import { ChevronDown } from 'lucide-vue-next'
import {
  ComboboxAnchor,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxRoot,
  ComboboxTrigger,
  ComboboxViewport,
} from 'reka-ui'

import type { Locale } from '../i18n/messages'
import { uiMessages } from './messages'

export interface UiComboboxOption {
  value: string
  label: string
}

const props = withDefaults(defineProps<{
  options: readonly UiComboboxOption[]
  locale: Locale
  modelValue?: string
  id?: string
  placeholder?: string
}>(), {
  modelValue: undefined,
  id: undefined,
  placeholder: undefined,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const text = computed(() => uiMessages[props.locale].combobox)
const labelByValue = computed(() => new Map(props.options.map(option => [option.value, option.label])))

function displayValue(value: unknown): string {
  return typeof value === 'string' ? labelByValue.value.get(value) ?? '' : ''
}

function onValueChange(value: unknown): void {
  if (typeof value === 'string') emit('update:modelValue', value)
}
</script>

<template>
  <ComboboxRoot
    :model-value="modelValue"
    class="relative w-full"
    @update:model-value="onValueChange"
  >
    <ComboboxAnchor class="flex w-full items-stretch rounded-xl border border-border-strong bg-surface transition-colors duration-150 focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-focus">
      <ComboboxInput
        :id="id"
        :placeholder="placeholder"
        :display-value="displayValue"
        autocomplete="off"
        class="min-h-11 w-full min-w-0 rounded-xl border-0 bg-transparent px-3.5 py-2 text-base text-ink outline-none placeholder:text-ink-muted"
      />
      <ComboboxTrigger
        :aria-label="text.toggle"
        class="inline-flex min-h-11 min-w-11 shrink-0 cursor-pointer items-center justify-center rounded-xl border-0 bg-transparent p-0 text-ink-muted hover:text-ink"
      >
        <ChevronDown
          aria-hidden="true"
          class="size-5"
        />
      </ComboboxTrigger>
    </ComboboxAnchor>

    <ComboboxContent class="animate-reveal absolute inset-x-0 top-full z-20 mt-1.5 overflow-hidden rounded-xl border border-border bg-surface shadow-[var(--shadow-card)]">
      <ComboboxViewport class="max-h-72 overflow-y-auto p-1.5">
        <ComboboxEmpty class="px-3 py-2.5 text-sm text-ink-muted">
          {{ text.empty }}
        </ComboboxEmpty>
        <ComboboxItem
          v-for="option in options"
          :key="option.value"
          :value="option.value"
          :text-value="option.label"
          class="flex min-h-11 cursor-pointer items-center rounded-lg px-3 py-2 text-base text-ink data-[highlighted]:bg-surface-subtle data-[state=checked]:font-semibold"
        >
          {{ option.label }}
        </ComboboxItem>
      </ComboboxViewport>
    </ComboboxContent>
  </ComboboxRoot>
</template>
