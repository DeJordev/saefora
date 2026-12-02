<script setup lang="ts">
import { messages } from '../../i18n/messages'

defineOptions({ name: 'SpanishEntryPage' })

const catalogue = '/es/rutas/'

useHead({
  title: messages.es.brand,
  htmlAttrs: { lang: 'es' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/es/rutas/' },
    { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/rutas/' },
  ],
})

// Static hosts cannot redirect, so the entry moves to the catalogue after
// hydration and keeps an ordinary link for visitors without scripting.
onMounted(() => {
  void navigateTo(catalogue, { replace: true })
})
</script>

<template>
  <header>{{ messages.es.brand }}</header>
  <main id="main-content">
    <p>{{ messages.es.presentation }}</p>
    <p>
      <a :href="catalogue">{{ messages.es.entry.catalogueLink }}</a>
    </p>
  </main>
  <footer />
</template>
