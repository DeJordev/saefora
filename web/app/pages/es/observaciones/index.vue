<script setup lang="ts">
import ObservationExplorer from '../../../observationhistory/ObservationExplorer.vue'
import { observationMessages, observationPaths } from '../../../observationhistory/messages'

defineOptions({ name: 'SpanishObservationArchivePage' })

const text = observationMessages.es
const path = observationPaths.es

useHead({
  title: text.title,
  htmlAttrs: { lang: 'es' },
  link: [
    { rel: 'canonical', href: `https://saefora.com${path}` },
    { rel: 'alternate', hreflang: 'gl', href: `https://saefora.com${observationPaths.gl}` },
  ],
})
</script>

<template>
  <main id="main-content">
    <h1>{{ text.title }}</h1>
    <noscript>{{ text.noScript }}</noscript>
    <ObservationExplorer
      locale="es"
      :path="path"
    />
  </main>
</template>
