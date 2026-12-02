<script setup lang="ts">
import type { Locale } from '../i18n/messages'
import { siteHead } from '../sitechrome/site-head'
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
    class="editorial"
  >
    <h1>{{ text.title }}</h1>
    <section
      v-for="{ heading, paragraphs } in text.sections"
      :key="heading"
    >
      <h2>{{ heading }}</h2>
      <p
        v-for="paragraph in paragraphs"
        :key="paragraph"
      >
        {{ paragraph }}
      </p>
    </section>
    <p>
      <a :href="sourcePaths[locale]">{{ sourceMessages[locale].title }}</a>
    </p>
  </main>
</template>

