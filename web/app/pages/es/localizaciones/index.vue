<script setup lang="ts">
import LocationConsultation from '../../../locationexperience/LocationConsultation.vue'
import { locationMessages } from '../../../locationexperience/messages'
import { siteHead } from '../../../sitechrome/site-head'
import { sectionPaths } from '../../../sitechrome/site-pages'

defineOptions({ name: 'SpanishLocationEntryPage' })

const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
const text = locationMessages.es

// This generic entry must hydrate at the browser's query/fragment. A rendered
// payload.path makes Nuxt temporarily replace them before ClientOnly mounts.
if (import.meta.server) {
  useNuxtApp().payload.path = undefined
}

const head = siteHead({ locale: 'es', title: text.title, description: text.description, paths: sectionPaths.locations })
// Later consultations carry coordinates; no path reaches other origins.
useHead({ ...head, meta: [...head.meta, { name: 'referrer', content: 'same-origin' }] })
</script>

<template>
  <main id="main-content">
    <h1>{{ text.heading }}</h1>
    <p>{{ text.explanation }}</p>
    <p>{{ text.uncertainty }}</p>
    <p>{{ text.snow }}</p>
    <noscript>{{ text.noScript }}</noscript>
    <ClientOnly>
      <LocationConsultation
        locale="es"
        :style-url="mapStyleUrl"
      />
      <template #fallback>
        <div class="consultation-placeholder" />
      </template>
    </ClientOnly>
    <section aria-labelledby="methodology-heading">
      <h2 id="methodology-heading">
        {{ text.methodology.heading }}
      </h2>
      <p>{{ text.methodology.indicators }}</p>
      <p>{{ text.methodology.precedence }}</p>
    </section>
  </main>
</template>
