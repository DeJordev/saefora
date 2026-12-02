<script setup lang="ts">
import { methodologyPolicy } from '../hikingevaluation/methodology-policy'
import type { Locale } from '../i18n/messages'
import { siteHead } from '../sitechrome/site-head'
import { observationPaths } from '../observationhistory/messages'
import { methodologyMessages, methodologyPaths } from './messages'

/** Static editorial explanation for a fixed, localized page entry. */
const { locale } = defineProps<{ locale: Locale }>()

const text = methodologyMessages[locale]
const version = methodologyPolicy(undefined).version

useHead(siteHead({ locale, title: text.title, description: text.description, paths: methodologyPaths }))
</script>

<template>
  <main
    id="main-content"
    class="editorial"
  >
    <h1>{{ text.title }}</h1>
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

