<script setup lang="ts">
/**
 * Explicitly copies the confirmed selection and only its displayed day. The
 * clean link uses the current origin and locale, never editable drafts or
 * unrelated address fields. No browser API is read until activation.
 *
 * Each attempt captures one link and owns a three-second deadline. Selection,
 * day or locale replacement and unmount revoke its UI authority and timer;
 * the clipboard write itself cannot be cancelled. Late settlements do nothing.
 * Failure exposes a readonly manual-copy field without moving focus, logging
 * the exception, starting a request or changing history.
 */
import { computed, onBeforeUnmount, ref, watch } from 'vue'

import type { Locale } from '../i18n/messages'
import { locationMessages } from './messages'
import { sharedLocationHash, type SharedSelection } from './navigation-query'

const props = withDefaults(defineProps<{
  locale: Locale
  /** Current confirmed point and duration, including when loading or failed. */
  selection: Omit<SharedSelection, 'date'> | undefined
  /** Only the day actually displayed; absent while no candidate day is shown. */
  date?: string
}>(), { date: undefined })

const text = computed(() => locationMessages[props.locale].consultation.share)
const phase = ref<'idle' | 'copying' | 'copied' | 'manual'>('idle')
const manualLink = ref('')
let current: symbol | undefined
let deadline: ReturnType<typeof setTimeout> | undefined

function clearDeadline(): void {
  clearTimeout(deadline)
  deadline = undefined
}

function revoke(): void {
  current = undefined
  clearDeadline()
  phase.value = 'idle'
  manualLink.value = ''
}

watch([() => props.selection, () => props.date, () => props.locale], revoke, { flush: 'sync' })
onBeforeUnmount(revoke)

async function copy(): Promise<void> {
  if (props.selection === undefined || phase.value === 'copying') {
    return
  }
  revoke()
  const attempt = Symbol()
  current = attempt
  const path = props.locale === 'gl' ? '/localizacions/' : '/es/localizaciones/'
  const url = new URL(path, location.origin)
  url.hash = sharedLocationHash({ ...props.selection, date: props.date })
  const link = url.href
  phase.value = 'copying'
  const settle = (outcome: 'copied' | 'manual'): void => {
    if (current !== attempt) {
      return
    }
    current = undefined
    clearDeadline()
    manualLink.value = outcome === 'manual' ? link : ''
    phase.value = outcome
  }
  deadline = setTimeout(() => settle('manual'), 3000)
  try {
    await navigator.clipboard.writeText(link)
    settle('copied')
  } catch {
    settle('manual')
  }
}
</script>

<template>
  <div data-share>
    <template v-if="selection !== undefined">
      <p
        id="location-share-notice"
        data-share-notice
      >
        {{ text.notice }}
      </p>
      <button
        type="button"
        aria-describedby="location-share-notice"
        :aria-disabled="phase === 'copying' ? 'true' : undefined"
        @click="copy"
      >
        {{ text.button }}
      </button>
    </template>
    <p
      role="status"
      data-share-status
    >
      {{ phase === 'idle' ? '' : text[phase] }}
    </p>
    <template v-if="phase === 'manual'">
      <label for="location-share-url">{{ text.manualLabel }}</label>
      <input
        id="location-share-url"
        :value="manualLink"
        type="url"
        readonly
      >
    </template>
  </div>
</template>
