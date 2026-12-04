<script setup lang="ts">
import type { Locale } from '../i18n/messages'
import { siteHead } from '../sitechrome/site-head'
import UiCard from '../ui/UiCard.vue'
import { privacyMessages, privacyPaths } from './privacy-messages'
import { sourceMessages, sourcePaths } from './source-messages'

/** Renders the privacy and service limits in the language of the static entry. */
const { locale } = defineProps<{ locale: Locale }>()

const text = privacyMessages[locale]

useHead(siteHead({ locale, title: text.title, description: text.description, paths: privacyPaths }))
</script>

<template>
  <main
    id="main-content"
    class="editorial space-y-6"
  >
    <h1>{{ text.title }}</h1>

    <div class="grid gap-5">
      <UiCard
        v-for="{ heading, paragraphs } in text.sections"
        :key="heading"
        as="section"
        variant="default"
        class="space-y-3"
      >
        <h2 class="mt-0">
          {{ heading }}
        </h2>
        <p
          v-for="paragraph in paragraphs"
          :key="paragraph"
          class="last:mb-0"
        >
          {{ paragraph }}
        </p>
      </UiCard>
    </div>

    <p class="mb-0">
      <a :href="sourcePaths[locale]">{{ sourceMessages[locale].title }}</a>
    </p>
  </main>
</template>
