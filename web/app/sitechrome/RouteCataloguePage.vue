<!--
  The route catalogue entry of one locale. It lives with the site chrome
  because it joins the catalogue with a link to the observation archive.
-->
<script setup lang="ts">
import { messages } from '../i18n/messages'
import type { Locale } from '../i18n/locales'
import { observationMessages, observationPaths } from '../observationhistory/messages'
import RouteCatalogue from '../routeexperience/RouteCatalogue.vue'
import { useRouterCatalogueLocation } from '../routeexperience/useCatalogueNavigation'
import { siteHead } from './site-head'
import { sectionPaths } from './site-pages'

const { locale } = defineProps<{ locale: Locale }>()

useHead(siteHead({
  locale,
  title: messages[locale].catalogue.title,
  description: messages[locale].catalogue.description,
  paths: sectionPaths.routes,
}))

const location = useRouterCatalogueLocation()
const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl
</script>

<template>
  <main id="main-content">
    <RouteCatalogue
      :locale="locale"
      :location="location"
      :style-url="mapStyleUrl"
    />
    <p>
      <a
        class="standalone-link"
        :href="observationPaths[locale]"
      >{{ observationMessages[locale].title }}</a>
    </p>
  </main>
</template>
