<script setup lang="ts">
import { observationMessages, observationPaths } from '../../observationhistory/messages'
import { messages } from '../../i18n/messages'
import RouteCatalogue from '../../routeexperience/RouteCatalogue.vue'
import { useRouterCatalogueLocation } from '../../routeexperience/useCatalogueNavigation'

defineOptions({ name: 'GalicianRouteCataloguePage' })

useHead({
  title: `${messages.gl.catalogue.title} · ${messages.gl.brand}`,
  htmlAttrs: { lang: 'gl' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/rutas/' },
    { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/rutas/' },
  ],
})

const location = useRouterCatalogueLocation()
const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
</script>

<template>
  <header>{{ messages.gl.brand }}</header>
  <main id="main-content">
    <RouteCatalogue
      locale="gl"
      :location="location"
      :style-url="mapStyleUrl"
    />
    <p><a :href="observationPaths.gl">{{ observationMessages.gl.title }}</a></p>
  </main>
  <footer />
</template>
