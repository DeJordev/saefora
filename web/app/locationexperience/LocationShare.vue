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
import { Link2 } from 'lucide-vue-next'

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
const copyLink = ref('')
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
  copyLink.value = ''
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
  copyLink.value = url.href
  phase.value = 'copying'
  const settle = (outcome: 'copied' | 'manual'): void => {
    if (current !== attempt) {
      return
    }
    current = undefined
    clearDeadline()
    phase.value = outcome
  }
  deadline = setTimeout(() => settle('manual'), 3000)
  try {
    await navigator.clipboard.writeText(copyLink.value)
    settle('copied')
  } catch {
    settle('manual')
  }
}
</script>

<template>
  <div
    data-share
    :class="selection !== undefined || phase !== 'idle' ? 'flex flex-col gap-3 rounded-2xl border border-border bg-surface-subtle p-4 sm:p-5' : ''"
  >
    <template v-if="selection !== undefined">
      <p
        id="location-share-notice"
        data-share-notice
        class="m-0 text-xs text-ink-muted"
      >
        {{ text.notice }}
      </p>
      <button
        type="button"
        aria-describedby="location-share-notice"
        :aria-disabled="phase === 'copying' ? 'true' : undefined"
        class="inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-ink transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
        @click="copy"
      >
        <Link2
          class="size-4 shrink-0"
          :stroke-width="1.75"
          aria-hidden="true"
        />{{ text.button }}
      </button>
    </template>
    <p
      role="status"
      data-share-status
      class="m-0 text-sm text-ink-muted"
    >
      {{ phase === 'idle' ? '' : text[phase] }}
    </p>
    <template v-if="phase === 'manual'">
      <label
        for="location-share-url"
        class="block text-sm font-semibold text-ink"
      >{{ text.manualLabel }}</label>
      <input
        id="location-share-url"
        :value="copyLink"
        type="url"
        readonly
        class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-sm text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
      >
    </template>
  </div>
</template>
