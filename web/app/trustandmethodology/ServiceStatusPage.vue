<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

import { getForecastStatus, getReadiness, type PromotedForecastRun } from '../../generated'
import type { Locale } from '../i18n/messages'
import { siteHead } from '../sitechrome/site-head'
import UiCard from '../ui/UiCard.vue'
import UiStatusBadge, { type BadgeTone } from '../ui/UiStatusBadge.vue'
import { serviceStatusMessages, serviceStatusPaths } from './status-messages'

/** Renders the archive explanation statically and checks both readings after hydration. */
const { locale } = defineProps<{ locale: Locale }>()

const text = serviceStatusMessages[locale]
const readiness = ref<'awaiting' | 'ready' | 'notReady' | 'readinessUnknown'>('awaiting')
const forecast = ref<'awaiting' | 'noRun' | 'forecastUnknown' | NonNullable<PromotedForecastRun>>('awaiting')
const modelTime = new Intl.DateTimeFormat(locale, {
  dateStyle: 'medium',
  timeStyle: 'long',
  timeZone: 'Europe/Madrid',
})
const controller = new AbortController()

const readinessBadge = computed<{ tone: BadgeTone, label: string }>(() => {
  switch (readiness.value) {
    case 'ready':
      return { tone: 'favorable', label: text.badges.ready }
    case 'notReady':
      return { tone: 'unfavorable', label: text.badges.notReady }
    case 'readinessUnknown':
      return { tone: 'incomplete', label: text.badges.unknown }
    default:
      return { tone: 'neutral', label: text.badges.awaiting }
  }
})

const forecastBadge = computed<{ tone: BadgeTone, label: string }>(() => {
  const current = forecast.value
  if (current === 'awaiting') return { tone: 'neutral', label: text.badges.awaiting }
  if (current === 'noRun') return { tone: 'neutral', label: text.badges.noRun }
  if (current === 'forecastUnknown') return { tone: 'incomplete', label: text.badges.unknown }
  return current.stale
    ? { tone: 'warning', label: text.badges.stale }
    : { tone: 'favorable', label: text.badges.current }
})

useHead(siteHead({ locale, title: text.title, description: text.description, paths: serviceStatusPaths }))

onBeforeUnmount(() => controller.abort())
onMounted(() => {
  const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(12_000)])
  void readReadiness(signal)
  void readForecast(signal)
})

async function readReadiness(signal: AbortSignal) {
  try {
    const { data, response } = await getReadiness({ signal })
    if (data?.status === 'ready') {
      readiness.value = 'ready'
      return
    }
    readiness.value = response?.status === 503 ? 'notReady' : 'readinessUnknown'
  } catch {
    readiness.value = 'readinessUnknown'
  }
}

async function readForecast(signal: AbortSignal) {
  try {
    const { data } = await getForecastStatus({ signal })
    const run = data?.promotedRun
    if (run === null) {
      forecast.value = 'noRun'
      return
    }
    if (run && typeof run.stale === 'boolean' && typeof run.referenceTime === 'string' && Number.isFinite(Date.parse(run.referenceTime))) {
      forecast.value = run
      return
    }
  } catch {
    // A failed read and an invalid response both leave the run unverified.
  }
  forecast.value = 'forecastUnknown'
}
</script>

<template>
  <main
    id="main-content"
    class="editorial flex flex-col gap-6"
  >
    <div class="flex flex-col gap-3">
      <h1>{{ text.title }}</h1>
      <p class="m-0 text-lg text-ink-muted">
        {{ text.intro }}
      </p>
    </div>

    <div class="grid gap-5 md:grid-cols-2">
      <UiCard
        as="section"
        variant="default"
        class="flex flex-col justify-between gap-4"
      >
        <div class="flex flex-col gap-3">
          <div class="flex flex-col items-start gap-2">
            <h2
              id="api-heading"
              class="mt-0 mb-0"
            >
              {{ text.apiHeading }}
            </h2>
            <UiStatusBadge
              :tone="readinessBadge.tone"
              :label="readinessBadge.label"
            />
          </div>
          <p
            id="api-status"
            role="status"
            aria-labelledby="api-heading"
            class="mb-0 text-base font-medium text-ink"
          >
            {{ text[readiness] }}
          </p>
        </div>
      </UiCard>

      <UiCard
        as="section"
        variant="default"
        class="flex flex-col justify-between gap-4"
      >
        <div class="flex flex-col gap-3">
          <div class="flex flex-col items-start gap-2">
            <h2
              id="forecast-heading"
              class="mt-0 mb-0"
            >
              {{ text.forecastHeading }}
            </h2>
            <UiStatusBadge
              :tone="forecastBadge.tone"
              :label="forecastBadge.label"
            />
          </div>
          <p
            id="forecast-status"
            role="status"
            aria-labelledby="forecast-heading"
            class="mb-0 text-base font-medium text-ink"
          >
            <template v-if="typeof forecast === 'string'">
              {{ text[forecast] }}
            </template>
            <template v-else>
              {{ text.referenceTime }}:
              <time
                :datetime="forecast.referenceTime"
                class="font-semibold tabular-nums"
              >{{ modelTime.format(Date.parse(forecast.referenceTime)) }}</time>.
              <span v-if="forecast.stale">{{ text.stale }}</span>
            </template>
          </p>
        </div>
        <UiCard
          as="div"
          variant="subtle"
          class="p-4 text-sm text-ink-muted"
        >
          <p class="mb-0">
            {{ text.forecastExplanation }}
          </p>
        </UiCard>
      </UiCard>
    </div>
  </main>
</template>
