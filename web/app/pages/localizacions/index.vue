<script setup lang="ts">
import { messages } from '../../i18n/messages'
import LocationConsultation from '../../locationexperience/LocationConsultation.vue'
import { locationMessages } from '../../locationexperience/messages'

defineOptions({ name: 'GalicianLocationEntryPage' })

const text = locationMessages.gl

useHead({
  title: `${text.title} · ${messages.gl.brand}`,
  htmlAttrs: { lang: 'gl' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/localizacions/' },
    { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/localizaciones/' },
  ],
  // Later consultations carry coordinates; no path reaches other origins.
  meta: [{ name: 'referrer', content: 'same-origin' }],
})
</script>

<template>
  <header>
    {{ messages.gl.brand }}
    <nav :aria-label="text.navigation.label">
      <ul>
        <li><a href="/rutas/">{{ text.navigation.routes }}</a></li>
        <li>
          <a
            href="/localizacions/"
            aria-current="page"
          >{{ text.navigation.locations }}</a>
        </li>
      </ul>
    </nav>
  </header>
  <main>
    <h1>{{ text.heading }}</h1>
    <p>{{ text.explanation }}</p>
    <p>{{ text.uncertainty }}</p>
    <p>{{ text.snow }}</p>
    <noscript>{{ text.noScript }}</noscript>
    <ClientOnly>
      <LocationConsultation />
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
