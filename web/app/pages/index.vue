<script setup lang="ts">
import ServiceState from '../components/ServiceState.vue'
import { messages } from '../i18n/messages'

defineOptions({ name: 'GalicianHomePage' })

useHead({
  title: messages.gl.brand,
  htmlAttrs: { lang: 'gl' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/' },
    { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/' },
  ],
})
</script>

<template>
  <header>{{ messages.gl.brand }}</header>
  <main>
    <p>{{ messages.gl.presentation }}</p>
    <ServiceState locale="gl" />
  </main>
  <footer />
</template>
