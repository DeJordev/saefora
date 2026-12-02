<script setup lang="ts">
import { messages } from '../../../i18n/messages'
import LocationConsultation from '../../../locationexperience/LocationConsultation.vue'
import { locationMessages } from '../../../locationexperience/messages'

defineOptions({ name: 'SpanishLocationEntryPage' })

const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
const text = locationMessages.es

// This generic entry must hydrate at the browser's query/fragment. A rendered
// payload.path makes Nuxt temporarily replace them before ClientOnly mounts.
if (import.meta.server) {
  useNuxtApp().payload.path = undefined
}

useHead({
  title: `${text.title} · ${messages.es.brand}`,
  htmlAttrs: { lang: 'es' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/es/localizaciones/' },
    { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/localizacions/' },
  ],
  // Later consultations carry coordinates; no path reaches other origins.
  meta: [{ name: 'referrer', content: 'same-origin' }],
})
</script>

<template>
  <header>{{ messages.es.brand }}</header>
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
    </ClientOnly>
    <section aria-labelledby="methodology-heading">
      <h2 id="methodology-heading">
        {{ text.methodology.heading }}
      </h2>
      <p>{{ text.methodology.indicators }}</p>
      <p>{{ text.methodology.precedence }}</p>
    </section>
  </main>
  <footer />
</template>
