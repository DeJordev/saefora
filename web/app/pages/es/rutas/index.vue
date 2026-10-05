<script setup lang="ts">
import { messages } from '../../../i18n/messages'
import RouteCatalogue from '../../../routeexperience/RouteCatalogue.vue'
import { useRouterCatalogueLocation } from '../../../routeexperience/useCatalogueNavigation'

defineOptions({ name: 'SpanishRouteCataloguePage' })

useHead({
  title: `${messages.es.catalogue.title} · ${messages.es.brand}`,
  htmlAttrs: { lang: 'es' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/es/rutas/' },
    { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/rutas/' },
  ],
})

const location = useRouterCatalogueLocation()
const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
</script>

<template>
  <header>{{ messages.es.brand }}</header>
  <main>
    <RouteCatalogue
      locale="es"
      :location="location"
      :style-url="mapStyleUrl"
    />
  </main>
  <footer />
</template>
