<script setup lang="ts">
import ObservationExplorer from '../../observationhistory/ObservationExplorer.vue'
import { observationMessages, observationPaths } from '../../observationhistory/messages'

defineOptions({ name: 'GalicianObservationArchivePage' })

const text = observationMessages.gl
const path = observationPaths.gl

useHead({
  title: text.title,
  htmlAttrs: { lang: 'gl' },
  link: [
    { rel: 'canonical', href: `https://saefora.com${path}` },
    { rel: 'alternate', hreflang: 'es', href: `https://saefora.com${observationPaths.es}` },
  ],
})
</script>

<template>
  <main id="main-content">
    <h1>{{ text.title }}</h1>
    <noscript>{{ text.noScript }}</noscript>
    <ObservationExplorer
      locale="gl"
      :path="path"
    />
  </main>
</template>
