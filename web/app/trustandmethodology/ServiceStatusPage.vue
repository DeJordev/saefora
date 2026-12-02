<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'

import { getForecastStatus, getReadiness, type PromotedForecastRun } from '../../generated'
import { messages, type Locale } from '../i18n/messages'
import { serviceStatusMessages, serviceStatusPaths } from './status-messages'

/** Renders the archive explanation statically and checks both readings after hydration. */
const { locale } = defineProps<{ locale: Locale }>()

const text = serviceStatusMessages[locale]
const alternate = locale === 'gl' ? 'es' : 'gl'
const readiness = ref<'awaiting' | 'ready' | 'notReady' | 'readinessUnknown'>('awaiting')
const forecast = ref<'awaiting' | 'noRun' | 'forecastUnknown' | NonNullable<PromotedForecastRun>>('awaiting')
const modelTime = new Intl.DateTimeFormat(locale, {
  dateStyle: 'medium',
  timeStyle: 'long',
  timeZone: 'Europe/Madrid',
})
const controller = new AbortController()

useHead({
  title: `${text.title} · ${messages[locale].brand}`,
  htmlAttrs: { lang: locale },
  link: [
    { rel: 'canonical', href: `https://saefora.com${serviceStatusPaths[locale]}` },
    { rel: 'alternate', hreflang: alternate, href: `https://saefora.com${serviceStatusPaths[alternate]}` },
  ],
})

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
  <main id="main-content">
    <h1>{{ text.title }}</h1>
    <p>
      <a
        :href="serviceStatusPaths[alternate]"
        :hreflang="alternate"
        :lang="alternate"
      >{{ serviceStatusMessages[alternate].language }}</a>
    </p>
    <p>{{ text.intro }}</p>
    <section>
      <h2 id="api-heading">
        {{ text.apiHeading }}
      </h2>
      <p
        id="api-status"
        role="status"
        aria-labelledby="api-heading"
      >
        {{ text[readiness] }}
      </p>
    </section>
    <section>
      <h2 id="forecast-heading">
        {{ text.forecastHeading }}
      </h2>
      <p>{{ text.forecastExplanation }}</p>
      <p
        id="forecast-status"
        role="status"
        aria-labelledby="forecast-heading"
      >
        <template v-if="typeof forecast === 'string'">
          {{ text[forecast] }}
        </template>
        <template v-else>
          {{ text.referenceTime }}:
          <time :datetime="forecast.referenceTime">{{ modelTime.format(Date.parse(forecast.referenceTime)) }}</time>.
          <span v-if="forecast.stale">{{ text.stale }}</span>
        </template>
      </p>
    </section>
  </main>
</template>

<style scoped>
main {
  box-sizing: border-box;
  margin-inline: auto;
  max-inline-size: 70ch;
  padding-inline: 1rem;
  line-height: 1.5;
}

a {
  display: inline-block;
  min-block-size: 1.5rem;
}
</style>
