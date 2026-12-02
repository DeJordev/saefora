<script setup lang="ts">
import { observationMessages, observationPaths } from '../../../observationhistory/messages'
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
  <main id="main-content">
    <RouteCatalogue
      locale="es"
      :location="location"
      :style-url="mapStyleUrl"
    />
    <p><a :href="observationPaths.es">{{ observationMessages.es.title }}</a></p>
  </main>
  <footer />
</template>
