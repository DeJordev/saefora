<!-- The location entry of one locale; each localized route renders it. -->
<script setup lang="ts">
import type { Locale } from '../i18n/locales'
import { siteHead } from '../sitechrome/site-head'
import { sectionPaths } from '../sitechrome/site-pages'
import LocationConsultation from './LocationConsultation.vue'
import { locationMessages } from './messages'

const { locale } = defineProps<{ locale: Locale }>()

const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
const text = locationMessages[locale]

// This generic entry must hydrate at the browser's query/fragment. A rendered
// payload.path makes Nuxt temporarily replace them before ClientOnly mounts.
if (import.meta.server) {
  useNuxtApp().payload.path = undefined
}

const head = siteHead({ locale, title: text.title, description: text.description, paths: sectionPaths.locations })
// Later consultations carry coordinates; no path reaches other origins.
useHead({ ...head, meta: [...head.meta, { name: 'referrer', content: 'same-origin' }] })
</script>

<template>
  <main id="main-content">
    <div class="mb-6 flex flex-col gap-3">
      <h1 class="m-0 font-heading text-3xl font-bold tracking-tight text-ink sm:text-4xl">
        {{ text.heading }}
      </h1>
      <p class="m-0 text-lg leading-relaxed text-ink">
        {{ text.explanation }}
      </p>
      <p class="m-0 text-base leading-relaxed text-ink-muted">
        {{ text.uncertainty }}
      </p>
      <p class="m-0 text-base leading-relaxed text-ink-muted">
        {{ text.snow }}
      </p>
    </div>
    <noscript>{{ text.noScript }}</noscript>
    <ClientOnly>
      <LocationConsultation
        :locale="locale"
        :style-url="mapStyleUrl"
      />
      <template #fallback>
        <div class="consultation-placeholder" />
      </template>
    </ClientOnly>
    <div class="mt-8 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6">
      <section aria-labelledby="methodology-heading">
        <div class="flex flex-col gap-3">
          <h2
            id="methodology-heading"
            class="m-0 font-heading text-xl font-semibold text-ink"
          >
            {{ text.methodology.heading }}
          </h2>
          <p class="m-0 text-sm leading-relaxed text-ink-muted">
            {{ text.methodology.indicators }}
          </p>
          <p class="m-0 text-sm leading-relaxed text-ink-muted">
            {{ text.methodology.precedence }}
          </p>
        </div>
      </section>
    </div>
  </main>
</template>
