<script setup lang="ts">
/**
 * Which consultation and forecast run produced the shown evaluation, and the
 * control that consults again. The consultation instant is always shown;
 * model, grid, reference time and run age only when the outcome evaluated a
 * run. Ages are the server's values at consultation and never tick; a
 * stale-run warning appears only when the server supplied one, with its own
 * age. Provider strings are rendered as text.
 *
 * The owner performs consultations and passes the refresh state. The control
 * stays mounted, focusable and in place across every state: while updating it
 * is aria-disabled and does not emit, and after a failed update the same
 * control offers retry. Progress and outcome are announced on one polite
 * status line; focus never moves here. `controlHasFocus` lets the owner
 * decide focus after a settlement.
 */
import { computed, ref } from 'vue'
import { RefreshCw } from 'lucide-vue-next'

import { messages, type Locale } from '../i18n/messages'
import { contextInstant, runAge, type ForecastContext } from './forecast-context'
import { numberLocales } from './route-facts'

/**
 * Whether a refresh is offered and how the latest one ended: `withheld` shows
 * no control (another retry already covers the outcome).
 */
export type RefreshState = 'withheld' | 'idle' | 'updating' | 'updated' | 'failed'

const props = defineProps<{
  locale: Locale
  context: ForecastContext
  refresh: RefreshState
}>()

const emit = defineEmits<{ refresh: [] }>()

const control = ref<HTMLButtonElement>()

const text = computed(() => messages[props.locale].forecastContext)
const consulted = computed(() => contextInstant(props.context.consultedAt, props.locale))
const run = computed(() => props.context.run)
const reference = computed(() => run.value && contextInstant(run.value.referenceTime, props.locale))
// Truncation keeps 59.9996 s below the next minute instead of rounding it up.
const seconds = computed(() => new Intl.NumberFormat(numberLocales[props.locale], {
  maximumFractionDigits: 3, roundingMode: 'trunc',
}))
const updating = computed(() => props.refresh === 'updating')
const statusMessage = computed(() => {
  switch (props.refresh) {
    case 'updating':
    case 'updated':
    case 'failed':
      return text.value[props.refresh]
    default:
      return ''
  }
})

function age(ageSeconds: number): string {
  const parts = runAge(ageSeconds)
  return text.value.age
    .replace('{hours}', String(parts.hours))
    .replace('{minutes}', String(parts.minutes))
    .replace('{seconds}', seconds.value.format(parts.seconds))
}

function onRefresh(): void {
  if (!updating.value) {
    emit('refresh')
  }
}

defineExpose({
  /** Reports whether the refresh control currently owns focus. */
  controlHasFocus: () => control.value !== undefined && document.activeElement === control.value,
})
</script>

<template>
  <section
    aria-labelledby="route-forecast-context-title"
    class="flex flex-col gap-3 rounded-2xl border border-border bg-surface-subtle p-4 sm:p-5"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2
        id="route-forecast-context-title"
        class="m-0 font-heading text-base font-semibold text-ink"
      >
        {{ text.title }}
      </h2>
      <button
        v-if="refresh !== 'withheld'"
        ref="control"
        type="button"
        :aria-disabled="updating ? 'true' : undefined"
        class="inline-flex min-h-11 shrink-0 cursor-pointer items-center justify-center gap-2 rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-secondary transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
        @click="onRefresh"
      >
        <RefreshCw
          class="size-4 shrink-0"
          :class="updating ? 'animate-spin' : undefined"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <span>{{ refresh === 'failed' ? text.retry : text.refresh }}</span>
      </button>
    </div>
    <dl class="fact-list m-0 text-sm tabular-nums">
      <dt>{{ text.consultedAt }}</dt>
      <dd>
        <time :datetime="consulted.datetime">{{ consulted.label }}</time>
      </dd>
      <template v-if="run && reference">
        <dt>{{ text.model }}</dt>
        <dd>{{ run.model }}</dd>
        <dt>{{ text.grid }}</dt>
        <dd>{{ run.grid }}</dd>
        <dt>{{ text.referenceTime }}</dt>
        <dd>
          <time :datetime="reference.datetime">{{ reference.label }}</time>
        </dd>
        <dt>{{ text.runAge }}</dt>
        <dd>{{ age(run.ageSeconds) }}</dd>
      </template>
    </dl>
    <p
      v-if="!run"
      class="m-0 text-sm text-ink-muted"
    >
      {{ text.noRun }}
    </p>
    <template v-else>
      <p
        v-for="(staleAge, index) in run.staleAges"
        :key="index"
        data-run-warning
        class="m-0 rounded-xl border border-eval-mixed-border bg-eval-mixed-bg px-4 py-2.5 text-sm font-medium text-eval-mixed-fg tabular-nums"
      >
        {{ text.staleRun.replace('{age}', age(staleAge)) }}
      </p>
    </template>
    <p
      role="status"
      aria-live="polite"
      :class="statusMessage ? 'm-0 text-sm text-ink-muted' : 'visually-hidden'"
    >
      {{ statusMessage }}
    </p>
  </section>
</template>
