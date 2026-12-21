<script setup lang="ts">
/**
 * Accessible horizontal tab list built on Reka UI (`TabsRoot`), supporting
 * arrow-key navigation, controlled `v-model` and optional named panel slots.
 * Keep panels mounted when their contents must load or retain state while hidden.
 */
import { computed, useSlots } from 'vue'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'

export interface UiTabItem {
  value: string
  label: string
  badge?: string
  disabled?: boolean
}

const props = withDefaults(defineProps<{
  items: readonly UiTabItem[]
  modelValue?: string
  defaultValue?: string
  ariaLabel?: string
  keepPanelsMounted?: boolean
}>(), {
  modelValue: undefined,
  defaultValue: undefined,
  ariaLabel: undefined,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const slots = useSlots()

const resolvedDefault = computed(() => props.defaultValue ?? props.items[0]?.value)

function onValueChange(value: string | number): void {
  emit('update:modelValue', String(value))
}
</script>

<template>
  <TabsRoot
    :model-value="modelValue"
    :unmount-on-hide="!keepPanelsMounted"
    :default-value="modelValue === undefined ? resolvedDefault : undefined"
    class="w-full"
    @update:model-value="onValueChange"
  >
    <TabsList
      :aria-label="ariaLabel"
      class="flex w-full gap-1.5 overflow-x-auto rounded-2xl border border-border bg-surface-subtle p-1.5"
    >
      <TabsTrigger
        v-for="item in items"
        :key="item.value"
        :value="item.value"
        :disabled="item.disabled"
        class="inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-2 rounded-xl border border-transparent bg-transparent px-3.5 py-2 text-sm font-semibold text-ink-muted transition-colors duration-150 hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus disabled:cursor-not-allowed disabled:opacity-50 data-[state=active]:border-border data-[state=active]:bg-surface data-[state=active]:text-ink data-[state=active]:shadow-[var(--shadow-card)]"
      >
        <span>{{ item.label }}</span>
        <span
          v-if="item.badge"
          class="rounded-full bg-surface-subtle px-2 py-0.5 text-xs font-medium tabular-nums text-ink-muted"
        >{{ item.badge }}</span>
      </TabsTrigger>
    </TabsList>

    <template
      v-for="item in items"
      :key="item.value"
    >
      <TabsContent
        v-if="Boolean(slots[item.value])"
        :value="item.value"
        class="animate-reveal pt-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
      >
        <slot :name="item.value" />
      </TabsContent>
    </template>
    <slot />
  </TabsRoot>
</template>
