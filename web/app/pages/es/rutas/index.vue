<script setup lang="ts">
import { observationMessages, observationPaths } from '../../../observationhistory/messages'
import { messages } from '../../../i18n/messages'
import RouteCatalogue from '../../../routeexperience/RouteCatalogue.vue'
import { siteHead } from '../../../sitechrome/site-head'
import { sectionPaths } from '../../../sitechrome/site-pages'
import { useRouterCatalogueLocation } from '../../../routeexperience/useCatalogueNavigation'

defineOptions({ name: 'SpanishRouteCataloguePage' })

useHead(siteHead({
  locale: 'es',
  title: messages.es.catalogue.title,
  description: messages.es.catalogue.description,
  paths: sectionPaths.routes,
}))

const location = useRouterCatalogueLocation()
const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
</script>

<template>
  <main id="main-content">
    <RouteCatalogue
      locale="es"
      :location="location"
      :style-url="mapStyleUrl"
    />
    <p>
      <a
        class="standalone-link"
        :href="observationPaths.es"
      >{{ observationMessages.es.title }}</a>
    </p>
  </main>
</template>
