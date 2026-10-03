<script setup lang="ts">
import { messages } from '../../i18n/messages'
import RouteCatalogue from '../../routeexperience/RouteCatalogue.vue'

defineOptions({ name: 'GalicianRouteCataloguePage' })

useHead({
  title: `${messages.gl.catalogue.title} · ${messages.gl.brand}`,
  htmlAttrs: { lang: 'gl' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/rutas/' },
    { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/rutas/' },
  ],
})
</script>

<template>
  <header>{{ messages.gl.brand }}</header>
  <main>
    <RouteCatalogue locale="gl" />
  </main>
  <footer />
</template>
