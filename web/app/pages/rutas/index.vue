<script setup lang="ts">
import { observationMessages, observationPaths } from '../../observationhistory/messages'
import { messages } from '../../i18n/messages'
import RouteCatalogue from '../../routeexperience/RouteCatalogue.vue'
import { siteHead } from '../../sitechrome/site-head'
import { sectionPaths } from '../../sitechrome/site-pages'
import { useRouterCatalogueLocation } from '../../routeexperience/useCatalogueNavigation'

defineOptions({ name: 'GalicianRouteCataloguePage' })

useHead(siteHead({
  locale: 'gl',
  title: messages.gl.catalogue.title,
  description: messages.gl.catalogue.description,
  paths: sectionPaths.routes,
}))

const location = useRouterCatalogueLocation()
const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
</script>

<template>
  <main id="main-content">
    <RouteCatalogue
      locale="gl"
      :location="location"
      :style-url="mapStyleUrl"
    />
    <p>
      <a
        class="standalone-link"
        :href="observationPaths.gl"
      >{{ observationMessages.gl.title }}</a>
    </p>
  </main>
</template>
