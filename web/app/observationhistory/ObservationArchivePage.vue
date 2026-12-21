<!-- The observation archive entry of one locale; each localized route renders it. -->
<script setup lang="ts">
import type { Locale } from '../i18n/locales'
import { siteHead } from '../sitechrome/site-head'
import ObservationExplorer from './ObservationExplorer.vue'
import { observationMessages, observationPaths } from './messages'

const { locale } = defineProps<{ locale: Locale }>()

const text = observationMessages[locale]
const path = observationPaths[locale]

useHead(siteHead({ locale, title: text.title, description: text.description, paths: observationPaths }))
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
      :locale="locale"
      :path="path"
    />
  </main>
</template>
