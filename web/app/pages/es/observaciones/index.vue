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
  <main
    id="main-content"
    class="flex flex-col gap-6"
  >
    <div class="flex flex-col gap-2">
      <h1 class="m-0 font-heading text-3xl font-bold tracking-tight text-ink sm:text-4xl">
        {{ text.title }}
      </h1>
      <p class="m-0 text-base leading-relaxed text-ink-muted">
        {{ text.description }}
      </p>
    </div>
    <noscript>{{ text.noScript }}</noscript>
    <ObservationExplorer
      locale="es"
      :path="path"
    />
  </main>
</template>
