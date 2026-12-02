<script setup lang="ts">
import ObservationExplorer from '../../observationhistory/ObservationExplorer.vue'
import { observationMessages, observationPaths } from '../../observationhistory/messages'
import { siteHead } from '../../sitechrome/site-head'

defineOptions({ name: 'GalicianObservationArchivePage' })

const text = observationMessages.gl
const path = observationPaths.gl

useHead(siteHead({ locale: 'gl', title: text.title, description: text.description, paths: observationPaths }))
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
