<script setup lang="ts">
import { messages } from '../i18n/messages'

defineOptions({ name: 'GalicianEntryPage' })

const catalogue = '/rutas/'

useHead({
  title: messages.gl.brand,
  htmlAttrs: { lang: 'gl' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/rutas/' },
    { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/rutas/' },
  ],
})

// Static hosts cannot redirect, so the entry moves to the catalogue after
// hydration and keeps an ordinary link for visitors without scripting.
onMounted(() => {
  void navigateTo(catalogue, { replace: true })
})
</script>

<template>
  <header>{{ messages.gl.brand }}</header>
  <main id="main-content">
    <p>{{ messages.gl.presentation }}</p>
    <p>
      <a :href="catalogue">{{ messages.gl.entry.catalogueLink }}</a>
    </p>
  </main>
  <footer />
</template>
