<script setup lang="ts">
import { messages } from '../../../i18n/messages'
import RouteCatalogue from '../../../routeexperience/RouteCatalogue.vue'

defineOptions({ name: 'SpanishRouteCataloguePage' })

useHead({
  title: `${messages.es.catalogue.title} · ${messages.es.brand}`,
  htmlAttrs: { lang: 'es' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/es/rutas/' },
    { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/rutas/' },
  ],
})
</script>

<template>
  <header>{{ messages.es.brand }}</header>
  <main>
    <RouteCatalogue locale="es" />
  </main>
  <footer />
</template>
