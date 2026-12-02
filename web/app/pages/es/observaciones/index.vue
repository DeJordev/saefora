<script setup lang="ts">
import ObservationExplorer from '../../../observationhistory/ObservationExplorer.vue'
import { observationMessages, observationPaths } from '../../../observationhistory/messages'
import { siteHead } from '../../../sitechrome/site-head'

defineOptions({ name: 'SpanishObservationArchivePage' })

const text = observationMessages.es
const path = observationPaths.es

useHead(siteHead({ locale: 'es', title: text.title, description: text.description, paths: observationPaths }))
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
