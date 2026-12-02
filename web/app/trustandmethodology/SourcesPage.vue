<script setup lang="ts">
import { messages, type Locale } from '../i18n/messages'
import { sourceMessages, sourcePaths, sourceReferences } from './source-messages'

/** Renders the source inventory in the language selected by a static page entry. */
const { locale } = defineProps<{ locale: Locale }>()

const text = sourceMessages[locale]
const alternate = locale === 'gl' ? 'es' : 'gl'

useHead({
  title: `${text.title} · ${messages[locale].brand}`,
  htmlAttrs: { lang: locale },
  link: [
    { rel: 'canonical', href: `https://saefora.com${sourcePaths[locale]}` },
    { rel: 'alternate', hreflang: alternate, href: `https://saefora.com${sourcePaths[alternate]}` },
  ],
})
</script>

<template>
  <main id="main-content">
    <h1>{{ text.title }}</h1>
    <p>
      <a
        :href="sourcePaths[alternate]"
        :hreflang="alternate"
        :lang="alternate"
      >{{ sourceMessages[alternate].language }}</a>
    </p>
    <section
      v-for="section in text.sections"
      :key="section.heading"
    >
      <h2>{{ section.heading }}</h2>
      <template
        v-for="entry in section.entries"
        :key="entry.description"
      >
        <p>{{ entry.description }}</p>
        <ul v-if="entry.links">
          <li
            v-for="{ reference, label } in entry.links"
            :key="reference"
          >
            <a
              :href="sourceReferences[reference]"
              rel="noreferrer"
            >{{ label }}</a>
          </li>
        </ul>
      </template>
    </section>
  </main>
</template>

<style scoped>
main {
  box-sizing: border-box;
  margin-inline: auto;
  max-inline-size: 70ch;
  padding-inline: 1rem;
  line-height: 1.5;
}

a {
  display: inline-block;
  min-block-size: 1.5rem;
}
</style>
