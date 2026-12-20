<script setup lang="ts">
/**
 * Presentation of the page's geographic-name resolution, whose state and
 * request authority belong solely to useLocationNameResolution. It announces
 * loading and each settled outcome in one scoped status, and shows a resolved
 * point's name, supplied municipality and coordinates as text with what the
 * point stands for. It never requests, confirms or consults anything, and no
 * settlement moves focus: a retry is only asked of the owner through
 * `retry`, and an activated retry stays mounted until another selection
 * replaces it, so keyboard focus survives its settlement.
 */
import { computed, ref, watch } from 'vue'

import type { Locale } from '../i18n/messages'
import type { NameSelection } from './name-resolution-request'
import { plainDecimal } from './navigation-query'
import { resolutionMessages } from './resolution-messages'
import type { NameResolutionView } from './useLocationNameResolution'

const props = withDefaults(defineProps<{
  locale?: Locale
  /** The selection the view belongs to; a different one ends an activated retry. */
  selection?: Readonly<NameSelection>
  view: NameResolutionView
  /** Whether the owner admits retrying the current outcome. */
  retryable?: boolean
}>(), { locale: 'gl', selection: undefined, retryable: false })
const emit = defineEmits<{
  /** Asks the owner to resolve the same selection again. */
  retry: []
}>()
const text = computed(() => resolutionMessages[props.locale])

const retryStarted = ref(false)
watch(() => props.selection, () => {
  retryStarted.value = false
})

const loading = computed(() => props.view.kind === 'loading')
const resolved = computed(() => (
  props.view.kind === 'settled' && props.view.outcome.kind === 'resolved' ? props.view.outcome.name : undefined
))

const statusMessage = computed(() => {
  const view = props.view
  switch (view.kind) {
    case 'idle':
      return ''
    case 'loading':
      return text.value.status.loading
  }
  const outcome = view.outcome
  switch (outcome.kind) {
    case 'resolved':
      return text.value.status.resolved
    case 'refused':
      return text.value.status[outcome.code]
    default:
      return text.value.status[outcome.cause]
  }
})

function retry() {
  if (props.retryable && !loading.value) {
    retryStarted.value = true
    emit('retry')
  }
}
</script>

<template>
  <div
    data-name-selection
    class="flex flex-col gap-3"
  >
    <p
      role="status"
      data-resolution-status
      class="m-0 text-sm text-ink-muted"
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="retryable || retryStarted"
      type="button"
      data-resolution-retry
      :aria-disabled="loading || !retryable ? 'true' : undefined"
      class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
      @click="retry"
    >
      {{ text.retry }}
    </button>
    <div
      v-if="resolved"
      data-resolution-review
      class="flex flex-col gap-3 rounded-2xl border border-border bg-surface-subtle p-4 sm:p-5"
    >
      <dl class="fact-list m-0 max-w-none text-sm tabular-nums">
        <dt>{{ text.name }}</dt>
        <dd>{{ resolved.name }}</dd>
        <template v-if="resolved.municipality !== undefined">
          <dt>{{ text.municipality }}</dt>
          <dd>{{ resolved.municipality }}</dd>
        </template>
        <dt>{{ text.latitude }}</dt>
        <dd>{{ plainDecimal(resolved.coordinate.latitude) }}</dd>
        <dt>{{ text.longitude }}</dt>
        <dd>{{ plainDecimal(resolved.coordinate.longitude) }}</dd>
      </dl>
      <p class="m-0 text-xs text-ink-muted">
        {{ text.representative }}
      </p>
      <p class="m-0 text-xs font-medium text-ink">
        {{ text.confirmation }}
      </p>
    </div>
  </div>
</template>

