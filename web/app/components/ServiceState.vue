<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import { getReadiness } from '../../generated'
import { messages, type Locale } from '../i18n/messages'

const props = defineProps<{
  locale: Locale
}>()

type State = 'available' | 'loading' | 'unavailable'

const state = ref<State>('loading')
const message = computed(() => messages[props.locale].service[state.value])

onMounted(async () => {
  try {
    const result = await getReadiness()
    state.value = result.data?.status === 'ready' ? 'available' : 'unavailable'
  } catch {
    state.value = 'unavailable'
  }
})
</script>

<template>
  <p v-if="state === 'available'">
    {{ message }}
  </p>
  <p
    v-else
    role="status"
    aria-live="polite"
  >
    {{ message }}
  </p>
</template>
