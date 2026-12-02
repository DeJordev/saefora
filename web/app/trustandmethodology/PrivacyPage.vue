<script setup lang="ts">
import { messages, type Locale } from '../i18n/messages'
import { privacyMessages, privacyPaths } from './privacy-messages'
import { sourceMessages, sourcePaths } from './source-messages'

/** Renders the privacy and service limits in the language of the static entry. */
const { locale } = defineProps<{ locale: Locale }>()

const text = privacyMessages[locale]
const alternate = locale === 'gl' ? 'es' : 'gl'

useHead({
  title: `${text.title} · ${messages[locale].brand}`,
  htmlAttrs: { lang: locale },
  link: [
    { rel: 'canonical', href: `https://saefora.com${privacyPaths[locale]}` },
    { rel: 'alternate', hreflang: alternate, href: `https://saefora.com${privacyPaths[alternate]}` },
  ],
})
</script>

<template>
  <main id="main-content">
    <h1>{{ text.title }}</h1>
    <p>
      <a
        :href="privacyPaths[alternate]"
        :hreflang="alternate"
        :lang="alternate"
      >{{ privacyMessages[alternate].language }}</a>
    </p>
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
