<script setup lang="ts">
import { methodologyPolicy } from '../hikingevaluation/methodology-policy'
import { messages, type Locale } from '../i18n/messages'
import { observationPaths } from '../observationhistory/messages'
import { methodologyMessages, methodologyPaths } from './messages'

/** Static editorial explanation for a fixed, localized page entry. */
const { locale } = defineProps<{ locale: Locale }>()

const text = methodologyMessages[locale]
const alternate = locale === 'gl' ? 'es' : 'gl'
const version = methodologyPolicy(undefined).version

useHead({
  title: `${text.title} · ${messages[locale].brand}`,
  htmlAttrs: { lang: locale },
  link: [
    { rel: 'canonical', href: `https://saefora.com${methodologyPaths[locale]}` },
    { rel: 'alternate', hreflang: alternate, href: `https://saefora.com${methodologyPaths[alternate]}` },
  ],
})
</script>

<template>
  <main id="main-content">
    <h1>{{ text.title }}</h1>
    <p>
      <a
        :href="methodologyPaths[alternate]"
        :hreflang="alternate"
        :lang="alternate"
      >{{ methodologyMessages[alternate].language }}</a>
    </p>
    <p>{{ text.introduction }}</p>
    <section>
      <h2>{{ text.evaluation }}</h2>
      <p>{{ text.policy }} <code>{{ version }}</code></p>
      <p>{{ text.indicators }}</p>
      <h3>{{ text.limitingHeading }}</h3>
      <p>{{ text.limitingExample }}</p>
      <h3>{{ text.missingHeading }}</h3>
      <p>{{ text.missingExample }}</p>
      <p>{{ text.notices }}</p>
    </section>
    <section>
      <h2>{{ text.observations }}</h2>
      <p>{{ text.source }}</p>
      <p>{{ text.coverage }}</p>
      <p><a :href="observationPaths[locale]">{{ text.archive }}</a></p>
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
