<script setup lang="ts">
/**
 * Manual theme toggle cycling system, light and dark modes while preserving
 * system preference until the visitor explicitly chooses an override.
 */
import { computed, onMounted, ref } from 'vue'
import { Monitor, Moon, Sun } from 'lucide-vue-next'

import type { Locale } from '../i18n/messages'
import { uiMessages } from './messages'
import { applyThemePreference, cycleThemePreference, readThemePreference, type ThemePreference } from './theme'

const props = defineProps<{
  locale: Locale
}>()

const preference = ref<ThemePreference>('system')

onMounted(() => {
  preference.value = readThemePreference()
})

const labels = computed(() => uiMessages[props.locale].theme)
const ariaLabel = computed(() => `${labels.value.current[preference.value]}. ${labels.value.next[preference.value]}`)

function toggleTheme(): void {
  const next = cycleThemePreference(preference.value)
  preference.value = next
  applyThemePreference(next)
}
</script>

<template>
  <button
    type="button"
    class="inline-flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-full border border-border bg-surface px-3 text-sm font-medium text-ink transition-colors duration-150 hover:border-border-strong hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
    :aria-label="ariaLabel"
    :title="ariaLabel"
    :data-theme-preference="preference"
    @click="toggleTheme"
  >
    <Sun
      v-if="preference === 'light'"
      class="size-4 shrink-0"
      :stroke-width="1.75"
      aria-hidden="true"
    />
    <Moon
      v-else-if="preference === 'dark'"
      class="size-4 shrink-0"
      :stroke-width="1.75"
      aria-hidden="true"
    />
    <Monitor
      v-else
      class="size-4 shrink-0"
      :stroke-width="1.75"
      aria-hidden="true"
    />
    <span class="sr-only">{{ labels.current[preference] }}</span>
  </button>
</template>
